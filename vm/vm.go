package vm

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/theawakener0/Zod/code"
	"github.com/theawakener0/Zod/compiler"
	"github.com/theawakener0/Zod/lexer"
	obj "github.com/theawakener0/Zod/object"
	"github.com/theawakener0/Zod/parser"
	zstdlib "github.com/theawakener0/Zod/stdlib"
	tk "github.com/theawakener0/Zod/token"
)

// errUnwound signals that execution was redirected to a try() guard; Run
// must refresh its cached frame/instruction state and continue.
var errUnwound = errors.New("vm: unwound to try guard")

// MaxFrames bounds the call depth. The depth error is an ordinary,
// try()-catchable Error value.
const StackSize = 8192
const GlobalsSize = 65536
const MaxFrames = 10000

var True = &obj.Boolean{Value: true}
var False = &obj.Boolean{Value: false}
var Null = &obj.Null{}

var vmModuleCache = map[string]*obj.Module{}
var vmLoading = map[string]bool{}

type VM struct {
	constant []obj.Object

	stack []obj.Object
	sp    int

	globals []obj.Object

	frames     []*Frame
	frameIndex int

	lastPopped obj.Object

	// tryGuards tracks active try() expressions. A guard records the frame,
	// stack depth and the ip of the matching OpTry so error values can be
	// routed to the innermost try.
	tryGuards []tryGuard
}

type tryGuard struct {
	frameIdx int
	sp       int
	tryIp    int
}

func New(bytecode *compiler.Bytecode) *VM {
	globals := make([]obj.Object, GlobalsSize)
	mainFn := &obj.CompiledFunction{Instructions: bytecode.Instructions, Positions: bytecode.Positions}
	mainClosure := &obj.Closure{Fn: mainFn, Globals: globals, Constants: bytecode.Constant}
	mainFrame := NewFrame(mainClosure, 0, globals)

	frames := make([]*Frame, MaxFrames)
	frames[0] = mainFrame

	return &VM{
		constant: bytecode.Constant,

		stack: make([]obj.Object, StackSize),
		sp:    0,

		globals: globals,

		frames:     frames,
		frameIndex: 1,
	}
}

func (vm *VM) StackTop() obj.Object {
	if vm.sp == 0 {
		return nil
	}
	return vm.stack[vm.sp-1]
}

func (vm *VM) LastPoppedStackElem() obj.Object {
	return vm.lastPopped
}

func (vm *VM) Run() error {
	frame := vm.currentFrame()
	ins := frame.Instructions()
	globals := vm.globals
	constants := vm.constant

	// handleAbort applies boundary error semantics: fatal when no try() is
	// active, otherwise execution is redirected (see boundaryError).
	handleAbort := func(v obj.Object) (bool, error) {
		err := vm.boundaryError(v)
		if err == nil {
			return false, nil
		}
		if err == errUnwound {
			frame = vm.currentFrame()
			ins = frame.Instructions()
			globals = vm.globals
			constants = vm.constant
			return true, nil
		}
		return false, err
	}

	for frame.ip < len(ins)-1 {
		frame.ip++

		ip := frame.ip
		frame.curPos = frame.posAt(ip)
		op := code.Opcode(ins[ip])

		switch op {
		case code.OpConstant:
			constIndex := int(ins[ip+1])<<8 | int(ins[ip+2])
			frame.ip += 2

			err := vm.push(constants[constIndex])
			if err != nil {
				return err
			}
		case code.OpAdd, code.OpSub, code.OpMul, code.OpDiv, code.OpMod:
			right := vm.pop()
			left := vm.pop()

			result := executeBinaryOperation(op, left, right)

			err := vm.push(result)
			if err != nil {
				return err
			}
		case code.OpPop:
			popped := vm.pop()
			if handled, err := handleAbort(popped); err != nil {
				return err
			} else if handled {
				break
			}
		case code.OpTrue:
			err := vm.push(True)
			if err != nil {
				return err
			}
		case code.OpFalse:
			err := vm.push(False)
			if err != nil {
				return err
			}
		case code.OpEqual, code.OpNotEqual, code.OpGreaterThan, code.OpGreaterThanEqual:
			err := vm.executeComparison(op)
			if err != nil {
				return err
			}
		case code.OpBang:
			err := vm.executeBangOperator()
			if err != nil {
				return err
			}
		case code.OpMinus:
			err := vm.executeMinusOperator()
			if err != nil {
				return err
			}
		case code.OpJump:
			pos := int(ins[ip+1])<<8 | int(ins[ip+2])
			frame.ip = pos - 1
		case code.OpJumpNotTruthy:
			pos := int(ins[ip+1])<<8 | int(ins[ip+2])
			frame.ip += 2

			condition := vm.pop()
			if handled, err := handleAbort(condition); err != nil {
				return err
			} else if handled {
				break
			}
			if !isTruthy(condition) {
				frame.ip = pos - 1
			}
		case code.OpNull:
			err := vm.push(Null)
			if err != nil {
				return err
			}
		case code.OpSetGlobal:
			globalIndex := int(ins[ip+1])<<8 | int(ins[ip+2])
			frame.ip += 2

			stored := vm.pop()
			if handled, err := handleAbort(stored); err != nil {
				return err
			} else if handled {
				break
			}
			globals[globalIndex] = stored
		case code.OpSetLocal:
			localIndex := int(ins[ip+1])
			frame.ip += 1

			v := vm.pop()
			if handled, err := handleAbort(v); err != nil {
				return err
			} else if handled {
				break
			}
			if cell, ok := vm.stack[frame.basePointer+localIndex].(*obj.Cell); ok && cell != nil {
				cell.Value = v
			} else {
				vm.stack[frame.basePointer+localIndex] = v
			}
		case code.OpDefineLocal:
			localIndex := int(ins[ip+1])
			frame.ip += 1

			v := vm.pop()
			if handled, err := handleAbort(v); err != nil {
				return err
			} else if handled {
				break
			}
			if v == nil {
				v = Null
			}
			vm.stack[frame.basePointer+int(localIndex)] = obj.NewCell(v)
		case code.OpSetFree:
			freeIndex := ins[ip+1]
			frame.ip += 1

			currentClosure := frame.cl
			if int(freeIndex) < 0 || int(freeIndex) >= len(currentClosure.Free) {
				return vm.currentError("free variable index out of range: %d", freeIndex)
			}
			v := vm.pop()
			if handled, err := handleAbort(v); err != nil {
				return err
			} else if handled {
				break
			}
			if cell, ok := currentClosure.Free[freeIndex].(*obj.Cell); ok && cell != nil {
				cell.Value = v
			} else {
				currentClosure.Free[freeIndex] = v
			}
		case code.OpSetIndex:
			kind := int(ins[ip+1])
			frame.ip += 1

			err := vm.executeSingleIndexAssign(kind)
			if err != nil {
				return err
			}
			if handled, err := handleAbort(vm.lastPopped); err != nil {
				return err
			} else if handled {
				break
			}
		case code.OpSetIndexDeep:
			kind := int(ins[ip+1])
			depth := int(ins[ip+2])
			frame.ip += 2

			if err := vm.executeDeepIndexAssign(kind, depth); err != nil {
				return err
			}
			if handled, err := handleAbort(vm.lastPopped); err != nil {
				return err
			} else if handled {
				break
			}
		case code.OpTryEnter:
			resumeIp := int(ins[ip+1])<<8 | int(ins[ip+2])
			frame.ip += 2
			vm.tryGuards = append(vm.tryGuards, tryGuard{frameIdx: vm.frameIndex - 1, sp: vm.sp, tryIp: resumeIp})
		case code.OpTry:
			err := vm.executeTry()
			if err != nil {
				return err
			}
		case code.OpGetGlobal:
			globalIndex := int(ins[ip+1])<<8 | int(ins[ip+2])
			frame.ip += 2

			val := globals[globalIndex]
			if val == nil {
				val = Null
			}
			err := vm.push(val)
			if err != nil {
				return err
			}
		case code.OpGetLocal:
			localIndex := int(ins[ip+1])
			frame.ip += 1

			err := vm.push(obj.Deref(vm.stack[frame.basePointer+int(localIndex)]))
			if err != nil {
				return err
			}
		case code.OpGetLocalCell:
			localIndex := int(ins[ip+1])
			frame.ip += 1

			slot := vm.stack[frame.basePointer+int(localIndex)]
			if cell, ok := slot.(*obj.Cell); ok && cell != nil {
				err := vm.push(cell)
				if err != nil {
					return err
				}
			} else if slot == nil {
				cell := obj.NewCell(Null)
				vm.stack[frame.basePointer+int(localIndex)] = cell
				err := vm.push(cell)
				if err != nil {
					return err
				}
			} else {
				cell := obj.NewCell(slot)
				vm.stack[frame.basePointer+int(localIndex)] = cell
				err := vm.push(cell)
				if err != nil {
					return err
				}
			}
		case code.OpArray:
			numElements := int(ins[ip+1])<<8 | int(ins[ip+2])
			frame.ip += 2

			// Any error element propagates as the error itself
			// instead of an array containing it. First error in
			// evaluation order wins.
			var firstErr obj.Object
			for i := vm.sp - numElements; i < vm.sp; i++ {
				if errObj, ok := vm.stack[i].(*obj.Error); ok && errObj != nil && !errObj.Inert {
					firstErr = errObj
					break
				}
			}
			if firstErr != nil {
				vm.sp -= numElements
				pushErr := vm.push(firstErr)
				if pushErr != nil {
					return pushErr
				}
				break
			}
			array := vm.buildArray(vm.sp-numElements, vm.sp)
			vm.sp -= numElements

			err := vm.push(array)
			if err != nil {
				return err
			}
		case code.OpHash:
			numElements := int(ins[ip+1])<<8 | int(ins[ip+2])
			frame.ip += 2

			hash, errObj := vm.buildHash(vm.sp-numElements, vm.sp)
			vm.sp -= numElements

			if errObj != nil {
				err := vm.push(errObj)
				if err != nil {
					return err
				}
			} else {
				err := vm.push(hash)
				if err != nil {
					return err
				}
			}
		case code.OpIndex:
			index := vm.pop()
			left := vm.pop()

			err := vm.executeIndexExpression(left, index)
			if err != nil {
				return err
			}
		case code.OpMatrixCell:
			colIdx := vm.pop()
			rowIdx := vm.pop()
			matObj := vm.pop()

			err := vm.executeMatrixCell(matObj, rowIdx, colIdx)
			if err != nil {
				return err
			}
		case code.OpCall:
			numArgs := ins[ip+1]
			frame.ip += 1

			err := vm.executeCall(int(numArgs))
			if err != nil {
				return err
			}
			frame = vm.currentFrame()
			ins = frame.Instructions()
			globals = vm.globals
			constants = vm.constant
		case code.OpReturnValue:
			returnValue := vm.pop()
			popped := vm.popFrame()
			vm.pruneTryGuards()
			vm.sp = popped.basePointer - 1

			if vm.frameIndex == 0 {
				return vm.push(returnValue)
			}

			vm.globals = vm.currentFrame().globals
			if vm.currentFrame().cl != nil && vm.currentFrame().cl.Constants != nil {
				vm.constant = vm.currentFrame().cl.Constants
			}
			frame = vm.currentFrame()
			ins = frame.Instructions()
			globals = vm.globals
			constants = vm.constant

			err := vm.push(returnValue)
			if err != nil {
				return err
			}
		case code.OpReturn:
			popped := vm.popFrame()
			vm.pruneTryGuards()
			vm.sp = popped.basePointer - 1

			if vm.frameIndex == 0 {
				return vm.push(Null)
			}

			vm.globals = vm.currentFrame().globals
			if vm.currentFrame().cl != nil && vm.currentFrame().cl.Constants != nil {
				vm.constant = vm.currentFrame().cl.Constants
			}
			frame = vm.currentFrame()
			ins = frame.Instructions()
			globals = vm.globals
			constants = vm.constant

			err := vm.push(Null)
			if err != nil {
				return err
			}
		case code.OpGetBuiltin:
			builtinIndex := ins[ip+1]
			frame.ip += 1

			definition := obj.Builtins[builtinIndex]

			err := vm.push(definition.Builtin)
			if err != nil {
				return err
			}
		case code.OpClosure:
			constIndex := int(ins[ip+1])<<8 | int(ins[ip+2])
			numFree := ins[ip+3]
			frame.ip += 3

			err := vm.pushClosure(int(constIndex), int(numFree))
			if err != nil {
				return err
			}
		case code.OpGetFree:
			freeIndex := ins[ip+1]
			frame.ip += 1

			currentClosure := frame.cl

			err := vm.push(obj.Deref(currentClosure.Free[freeIndex]))
			if err != nil {
				return err
			}
		case code.OpGetFreeCell:
			freeIndex := ins[ip+1]
			frame.ip += 1

			currentClosure := frame.cl
			if int(freeIndex) < 0 || int(freeIndex) >= len(currentClosure.Free) {
				return vm.currentError("free variable index out of range: %d", freeIndex)
			}

			slot := currentClosure.Free[freeIndex]
			if cell, ok := slot.(*obj.Cell); ok && cell != nil {
				err := vm.push(cell)
				if err != nil {
					return err
				}
			} else if slot == nil {
				cell := obj.NewCell(Null)
				currentClosure.Free[freeIndex] = cell
				err := vm.push(cell)
				if err != nil {
					return err
				}
			} else {
				cell := obj.NewCell(slot)
				currentClosure.Free[freeIndex] = cell
				err := vm.push(cell)
				if err != nil {
					return err
				}
			}
		case code.OpCurrentClosure:
			currentClosure := frame.cl

			err := vm.push(currentClosure)
			if err != nil {
				return err
			}
		case code.OpDup:
			if vm.sp == 0 {
				return vm.currentError("stack underflow on OpDup")
			}

			err := vm.push(vm.stack[vm.sp-1])
			if err != nil {
				return err
			}
		case code.OpImport:
			constIndex := int(ins[ip+1])<<8 | int(ins[ip+2])
			frame.ip += 2
			spec, ok := constants[constIndex].(*obj.ImportSpec)
			if !ok {
				return vm.currentError("not an import spec: %+v", constants[constIndex])
			}
			res := vm.executeImport(spec)
			if errObj, ok := res.(*obj.Error); ok && !errObj.Inert {
				if err := vm.push(errObj); err != nil {
					return err
				}
				return fmt.Errorf("%s", formatError(errObj))
			}
			if err := vm.push(res); err != nil {
				return err
			}
		case code.OpGetProp:
			constIndex := int(ins[ip+1])<<8 | int(ins[ip+2])
			frame.ip += 2
			propObj := constants[constIndex]
			propStr, ok := propObj.(*obj.String)
			if !ok {
				if err := vm.push(&obj.Error{Message: fmt.Sprintf("invalid property name: %s", propObj.Type())}); err != nil {
					return err
				}
				break
			}
			modObj := vm.pop()
			res := vm.executeGetProp(modObj, propStr.Value)
			if err := vm.push(res); err != nil {
				return err
			}
		}

	}

	return nil
}

// collectTrace snapshots the current call stack, innermost frame first,
// as source positions. Frames without position info are skipped.
func (vm *VM) collectTrace() []tk.Pos {
	var trace []tk.Pos
	for i := vm.frameIndex - 1; i >= 0; i-- {
		if vm.frames[i] == nil {
			continue
		}
		if p := vm.frames[i].curPos; p.Valid() {
			trace = append(trace, p)
		}
	}
	return trace
}

// formatWithTrace renders msg with an origin position and an optional
// "called from" trace (trace[0] is the origin itself and is not repeated).
func formatWithTrace(msg string, pos tk.Pos, trace []tk.Pos) string {
	if !pos.Valid() && len(trace) > 0 {
		pos = trace[0]
	}
	if !pos.Valid() {
		return msg
	}
	var sb strings.Builder
	sb.WriteString(pos.String())
	sb.WriteString(": ")
	sb.WriteString(msg)
	for i, p := range trace {
		if i == 0 && p == pos {
			continue
		}
		sb.WriteString("\n  called from ")
		sb.WriteString(p.String())
	}
	return sb.String()
}

// formatError renders an obj.Error with its stamped position and trace.
func formatError(errObj *obj.Error) string {
	return errObj.Format()
}

// currentError formats a Go error at the current instruction position.
func (vm *VM) currentError(format string, args ...any) error {
	msg := fmt.Sprintf(format, args...)
	var pos tk.Pos
	if vm.frameIndex > 0 {
		pos = vm.currentFrame().curPos
	}
	return fmt.Errorf("%s", formatWithTrace(msg, pos, vm.collectTrace()))
}

// stampError records origin position and call trace on an error the
// first time it surfaces, exactly once. Re-pushes during try() unwinding
// keep the original stamp.
func (vm *VM) stampError(o obj.Object) {
	errObj, ok := o.(*obj.Error)
	if !ok || errObj == nil || errObj.Pos.Valid() || len(errObj.Trace) > 0 {
		return
	}
	if vm.frameIndex > 0 {
		errObj.Pos = vm.currentFrame().curPos
		errObj.Trace = vm.collectTrace()
	}
}

// placeStack writes o to the top stack slot (the slot vacated by the
// operands just popped) and records it as lastPopped, stamping errors.
func (vm *VM) placeStack(o obj.Object) {
	vm.stampError(o)
	vm.stack[vm.sp] = o
	vm.lastPopped = o
}

func (vm *VM) push(o obj.Object) error {
	vm.stampError(o)
	if vm.sp >= len(vm.stack) {
		vm.growStack(vm.sp + 1)
	}

	vm.stack[vm.sp] = o
	vm.sp++

	return nil
}

// growStack doubles the operand stack until it can hold at least need slots.
func (vm *VM) growStack(need int) {
	size := len(vm.stack)
	if size == 0 {
		size = StackSize
	}
	for size < need {
		size *= 2
	}
	grown := make([]obj.Object, size)
	copy(grown, vm.stack)
	vm.stack = grown
}

func (vm *VM) pop() obj.Object {
	vm.sp--
	o := vm.stack[vm.sp]
	vm.stack[vm.sp] = nil
	vm.lastPopped = o
	return o
}

func numericValue(o obj.Object) (float64, bool) {
	switch v := o.(type) {
	case *obj.Integer:
		return float64(v.Value), true
	case *obj.Float:
		return v.Value, true
	}

	return 0, false
}

func resultValue(v float64, isInt bool) obj.Object {
	if isInt && v == math.Trunc(v) {
		return &obj.Integer{Value: int64(v)}
	}
	return &obj.Float{Value: v}
}

func matrixIsAllInteger(m *obj.Matrix) bool {
	for i := 0; i < m.Rows; i++ {
		if len(m.Data[i]) != m.Cols {
			return false
		}
		for j := 0; j < m.Cols; j++ {
			if _, ok := m.Data[i][j].(*obj.Integer); !ok {
				return false
			}
		}
	}
	return true
}

func scalarIsInteger(o obj.Object) bool {
	_, ok := o.(*obj.Integer)
	return ok
}

func opToString(op code.Opcode) string {
	switch op {
	case code.OpAdd:
		return "+"
	case code.OpSub:
		return "-"
	case code.OpMul:
		return "*"
	case code.OpDiv:
		return "/"
	case code.OpMod:
		return "%"
	default:
		return "?"
	}
}

func executeBinaryOperation(op code.Opcode, left, right obj.Object) obj.Object {
	if left == nil {
		left = Null
	}
	if right == nil {
		right = Null
	}
	if errObj, ok := left.(*obj.Error); ok && !errObj.Inert {
		return errObj
	}
	if errObj, ok := right.(*obj.Error); ok && !errObj.Inert {
		return errObj
	}
	if left.Type() == obj.MATRIX_OBJ || right.Type() == obj.MATRIX_OBJ {
		return evalMatrixInfix(opToString(op), left, right)
	}
	if left.Type() == obj.INTEGER_OBJ && right.Type() == obj.INTEGER_OBJ {
		leftVal := left.(*obj.Integer).Value
		rightVal := right.(*obj.Integer).Value

		switch op {
		case code.OpAdd:
			return &obj.Integer{Value: leftVal + rightVal}
		case code.OpSub:
			return &obj.Integer{Value: leftVal - rightVal}
		case code.OpMul:
			return &obj.Integer{Value: leftVal * rightVal}
		case code.OpDiv:
			if rightVal == 0 {
				return &obj.Error{Message: "division by zero"}
			}
			return &obj.Integer{Value: leftVal / rightVal}
		case code.OpMod:
			if rightVal == 0 {
				return &obj.Error{Message: "modulo by zero"}
			}
			return &obj.Integer{Value: leftVal % rightVal}
		}
	}
	if left.Type() == obj.STRING_OBJ && right.Type() == obj.STRING_OBJ {
		leftVal := left.(*obj.String).Value
		rightVal := right.(*obj.String).Value

		if op == code.OpAdd {
			return &obj.String{Value: leftVal + rightVal}
		}
		return &obj.Error{Message: fmt.Sprintf("unknown infix operator: %s %s %s", left.Type(), opToString(op), right.Type())}
	}

	leftVal, leftOk := numericValue(left)
	rightVal, rightOk := numericValue(right)
	if !leftOk || !rightOk {
		return &obj.Error{Message: fmt.Sprintf("unknown infix operator: %s %s %s", left.Type(), opToString(op), right.Type())}
	}

	switch op {
	case code.OpAdd:
		return &obj.Float{Value: leftVal + rightVal}
	case code.OpSub:
		return &obj.Float{Value: leftVal - rightVal}
	case code.OpMul:
		return &obj.Float{Value: leftVal * rightVal}
	case code.OpDiv:
		if rightVal == 0 {
			return &obj.Error{Message: "division by zero"}
		}
		return &obj.Float{Value: leftVal / rightVal}
	case code.OpMod:
		if rightVal == 0 {
			return &obj.Error{Message: "modulo by zero"}
		}
		return &obj.Float{Value: math.Mod(leftVal, rightVal)}
	}

	return &obj.Error{Message: fmt.Sprintf("unknown operation: %d", op)}
}

func evalMatrixInfix(operator string, left, right obj.Object) obj.Object {
	leftM, leftIsM := left.(*obj.Matrix)
	rightM, rightIsM := right.(*obj.Matrix)

	switch operator {
	case "+", "-", "*", "/", "%":
		if leftIsM && rightIsM {
			return evalMatrixMatrixInfix(operator, leftM, rightM)
		}
		if leftIsM {
			return evalMatrixScalarInfix(operator, leftM, right)
		}
		return evalScalarMatrixInfix(operator, left, rightM)
	case "==", "!=":
		if leftIsM && rightIsM {
			eq := leftM.Rows == rightM.Rows && leftM.Cols == rightM.Cols
			if eq {
				for i := 0; i < leftM.Rows; i++ {
					for j := 0; j < leftM.Cols; j++ {
						av, _ := numericValue(leftM.Data[i][j])
						bv, _ := numericValue(rightM.Data[i][j])
						if av != bv {
							eq = false
							break
						}
					}
					if !eq {
						break
					}
				}
			}
			if operator == "==" {
				return nativeBoolToBooleanObj(eq)
			}
			return nativeBoolToBooleanObj(!eq)
		}
		if operator == "==" {
			return False
		}
		return True
	default:
		return &obj.Error{Message: fmt.Sprintf("unknown infix operator: %s %s %s", left.Type(), operator, right.Type())}
	}
}

func evalMatrixMatrixInfix(operator string, a, b *obj.Matrix) obj.Object {
	switch operator {
	case "+", "-":
		if a.Rows != b.Rows || a.Cols != b.Cols {
			return &obj.Error{Message: fmt.Sprintf("matrix dimension mismatch for %s: %dx%d vs %dx%d", operator, a.Rows, a.Cols, b.Rows, b.Cols)}
		}
		allInt := matrixIsAllInteger(a) && matrixIsAllInteger(b)
		data := make([][]obj.Object, a.Rows)
		for i := 0; i < a.Rows; i++ {
			row := make([]obj.Object, a.Cols)
			for j := 0; j < a.Cols; j++ {
				av, ok := numericValue(a.Data[i][j])
				if !ok {
					return &obj.Error{Message: fmt.Sprintf("matrix element not numeric, got %s", a.Data[i][j].Type())}
				}
				bv, ok := numericValue(b.Data[i][j])
				if !ok {
					return &obj.Error{Message: fmt.Sprintf("matrix element not numeric, got %s", b.Data[i][j].Type())}
				}
				var v float64
				if operator == "+" {
					v = av + bv
				} else {
					v = av - bv
				}
				row[j] = resultValue(v, allInt)
			}
			data[i] = row
		}
		return &obj.Matrix{Rows: a.Rows, Cols: a.Cols, Data: data}
	case "*":
		if a.Cols != b.Rows {
			return &obj.Error{Message: fmt.Sprintf("matrix dimension mismatch for multiplication: %dx%d vs %dx%d", a.Rows, a.Cols, b.Rows, b.Cols)}
		}
		allInt := matrixIsAllInteger(a) && matrixIsAllInteger(b)
		data := make([][]obj.Object, a.Rows)
		for i := 0; i < a.Rows; i++ {
			row := make([]obj.Object, b.Cols)
			for j := 0; j < b.Cols; j++ {
				var sum float64
				for k := 0; k < a.Cols; k++ {
					av, ok := numericValue(a.Data[i][k])
					if !ok {
						return &obj.Error{Message: fmt.Sprintf("matrix element not numeric, got %s", a.Data[i][k].Type())}
					}
					bv, ok := numericValue(b.Data[k][j])
					if !ok {
						return &obj.Error{Message: fmt.Sprintf("matrix element not numeric, got %s", b.Data[k][j].Type())}
					}
					sum += av * bv
				}
				row[j] = resultValue(sum, allInt)
			}
			data[i] = row
		}
		return &obj.Matrix{Rows: a.Rows, Cols: b.Cols, Data: data}
	case "/":
		return &obj.Error{Message: "matrix division not supported: use scalar division"}
	case "%":
		if a.Rows != b.Rows || a.Cols != b.Cols {
			return &obj.Error{Message: fmt.Sprintf("matrix dimension mismatch for %s: %dx%d vs %dx%d", operator, a.Rows, a.Cols, b.Rows, b.Cols)}
		}
		if !matrixIsAllInteger(a) || !matrixIsAllInteger(b) {
			return &obj.Error{Message: "modulo requires integers"}
		}
		data := make([][]obj.Object, a.Rows)
		for i := 0; i < a.Rows; i++ {
			row := make([]obj.Object, a.Cols)
			for j := 0; j < a.Cols; j++ {
				av, ok := numericValue(a.Data[i][j])
				if !ok {
					return &obj.Error{Message: fmt.Sprintf("matrix element not numeric, got %s", a.Data[i][j].Type())}
				}
				bv, ok := numericValue(b.Data[i][j])
				if !ok {
					return &obj.Error{Message: fmt.Sprintf("matrix element not numeric, got %s", b.Data[i][j].Type())}
				}
				if bv == 0 {
					return &obj.Error{Message: "modulo by zero"}
				}
				v := float64(int64(av) % int64(bv))
				row[j] = resultValue(v, true)
			}
			data[i] = row
		}
		return &obj.Matrix{Rows: a.Rows, Cols: a.Cols, Data: data}
	default:
		return &obj.Error{Message: fmt.Sprintf("unknown infix operator: %s %s %s", a.Type(), operator, b.Type())}
	}
}

func evalMatrixScalarInfix(operator string, m *obj.Matrix, scalar obj.Object) obj.Object {
	if _, ok := numericValue(scalar); !ok {
		return &obj.Error{Message: fmt.Sprintf("matrix arithmetic requires numeric operand, got %s", scalar.Type())}
	}
	allInt := matrixIsAllInteger(m) && scalarIsInteger(scalar)
	data := make([][]obj.Object, m.Rows)
	for i := 0; i < m.Rows; i++ {
		row := make([]obj.Object, m.Cols)
		for j := 0; j < m.Cols; j++ {
			mv, ok := numericValue(m.Data[i][j])
			if !ok {
				return &obj.Error{Message: fmt.Sprintf("matrix element not numeric, got %s", m.Data[i][j].Type())}
			}
			sv, _ := numericValue(scalar)
			var v float64
			switch operator {
			case "+":
				v = mv + sv
			case "-":
				v = mv - sv
			case "*":
				v = mv * sv
			case "/":
				if sv == 0 {
					return &obj.Error{Message: "division by zero"}
				}
				v = mv / sv
			case "%":
				if !matrixIsAllInteger(m) || !scalarIsInteger(scalar) {
					return &obj.Error{Message: "modulo requires integers"}
				}
				if sv == 0 {
					return &obj.Error{Message: "modulo by zero"}
				}
				v = float64(int64(mv) % int64(sv))
			}
			row[j] = resultValue(v, allInt)
		}
		data[i] = row
	}
	return &obj.Matrix{Rows: m.Rows, Cols: m.Cols, Data: data}
}

func evalScalarMatrixInfix(operator string, scalar obj.Object, m *obj.Matrix) obj.Object {
	if _, ok := numericValue(scalar); !ok {
		return &obj.Error{Message: fmt.Sprintf("matrix arithmetic requires numeric operand, got %s", scalar.Type())}
	}
	allInt := scalarIsInteger(scalar) && matrixIsAllInteger(m)
	data := make([][]obj.Object, m.Rows)
	for i := 0; i < m.Rows; i++ {
		row := make([]obj.Object, m.Cols)
		for j := 0; j < m.Cols; j++ {
			mv, ok := numericValue(m.Data[i][j])
			if !ok {
				return &obj.Error{Message: fmt.Sprintf("matrix element not numeric, got %s", m.Data[i][j].Type())}
			}
			sv, _ := numericValue(scalar)
			var v float64
			switch operator {
			case "+":
				v = sv + mv
			case "-":
				v = sv - mv
			case "*":
				v = sv * mv
			case "/":
				if mv == 0 {
					return &obj.Error{Message: "division by zero"}
				}
				v = sv / mv
			case "%":
				if !scalarIsInteger(scalar) || !matrixIsAllInteger(m) {
					return &obj.Error{Message: "modulo requires integers"}
				}
				if mv == 0 {
					return &obj.Error{Message: "modulo by zero"}
				}
				v = float64(int64(sv) % int64(mv))
			}
			row[j] = resultValue(v, allInt)
		}
		data[i] = row
	}
	return &obj.Matrix{Rows: m.Rows, Cols: m.Cols, Data: data}
}

func nativeBoolToBooleanObj(input bool) *obj.Boolean {
	if input {
		return True
	}
	return False
}

func (vm *VM) executeBinaryComparison(op code.Opcode, left, right obj.Object) error {
	if left == nil {
		left = Null
	}
	if right == nil {
		right = Null
	}
	if errObj, ok := left.(*obj.Error); ok && !errObj.Inert {
		return vm.push(errObj)
	}
	if errObj, ok := right.(*obj.Error); ok && !errObj.Inert {
		return vm.push(errObj)
	}
	if left.Type() == obj.INTEGER_OBJ && right.Type() == obj.INTEGER_OBJ {
		leftVal := left.(*obj.Integer).Value
		rightVal := right.(*obj.Integer).Value

		switch op {
		case code.OpEqual:
			return vm.push(nativeBoolToBooleanObj(rightVal == leftVal))
		case code.OpNotEqual:
			return vm.push(nativeBoolToBooleanObj(rightVal != leftVal))
		case code.OpGreaterThan:
			return vm.push(nativeBoolToBooleanObj(leftVal > rightVal))
		case code.OpGreaterThanEqual:
			return vm.push(nativeBoolToBooleanObj(leftVal >= rightVal))
		}
	}
	if left.Type() == obj.STRING_OBJ && right.Type() == obj.STRING_OBJ {
		leftVal := left.(*obj.String).Value
		rightVal := right.(*obj.String).Value
		switch op {
		case code.OpEqual:
			return vm.push(nativeBoolToBooleanObj(leftVal == rightVal))
		case code.OpNotEqual:
			return vm.push(nativeBoolToBooleanObj(leftVal != rightVal))
		default:
			return vm.push(&obj.Error{Message: fmt.Sprintf("unknown operator: %d (%s %s)", op, left.Type(), right.Type())})
		}
	}
	if left.Type() == obj.MATRIX_OBJ || right.Type() == obj.MATRIX_OBJ {
		opStr := "=="
		switch op {
		case code.OpEqual:
			opStr = "=="
		case code.OpNotEqual:
			opStr = "!="
		default:
			return vm.push(&obj.Error{Message: fmt.Sprintf("unknown operator: %d (%s %s)", op, left.Type(), right.Type())})
		}
		return vm.push(evalMatrixInfix(opStr, left, right))
	}

	leftVal, leftOk := numericValue(left)
	rightVal, rightOk := numericValue(right)
	if !leftOk || !rightOk {
		if op == code.OpEqual || op == code.OpNotEqual {
			eq := left == right
			if left.Type() == obj.BOOLEAN_OBJ && right.Type() == obj.BOOLEAN_OBJ {
				eq = left.(*obj.Boolean).Value == right.(*obj.Boolean).Value
			} else if left.Type() == obj.NULL_OBJ && right.Type() == obj.NULL_OBJ {
				eq = true
			}
			if op == code.OpEqual {
				return vm.push(nativeBoolToBooleanObj(eq))
			}
			return vm.push(nativeBoolToBooleanObj(!eq))
		}
		return vm.push(&obj.Error{Message: fmt.Sprintf("unknown operator: %d (%s %s)", op, left.Type(), right.Type())})
	}

	switch op {
	case code.OpEqual:
		return vm.push(nativeBoolToBooleanObj(rightVal == leftVal))
	case code.OpNotEqual:
		return vm.push(nativeBoolToBooleanObj(rightVal != leftVal))
	case code.OpGreaterThan:
		return vm.push(nativeBoolToBooleanObj(leftVal > rightVal))
	case code.OpGreaterThanEqual:
		return vm.push(nativeBoolToBooleanObj(leftVal >= rightVal))
	}

	return vm.push(&obj.Error{Message: fmt.Sprintf("unknown operation: %d", op)})
}

func (vm *VM) executeComparison(op code.Opcode) error {
	right := vm.pop()
	left := vm.pop()

	if left == nil {
		left = Null
	}
	if right == nil {
		right = Null
	}
	if errObj, ok := left.(*obj.Error); ok && !errObj.Inert {
		return vm.push(errObj)
	}
	if errObj, ok := right.(*obj.Error); ok && !errObj.Inert {
		return vm.push(errObj)
	}

	if (left.Type() == obj.INTEGER_OBJ || left.Type() == obj.FLOAT_OBJ) && (right.Type() == obj.INTEGER_OBJ || right.Type() == obj.FLOAT_OBJ) {
		return vm.executeBinaryComparison(op, left, right)
	}
	if left.Type() == obj.STRING_OBJ && right.Type() == obj.STRING_OBJ {
		return vm.executeBinaryComparison(op, left, right)
	}
	if left.Type() == obj.MATRIX_OBJ || right.Type() == obj.MATRIX_OBJ {
		return vm.executeBinaryComparison(op, left, right)
	}

	switch op {
	case code.OpEqual:
		if left.Type() == obj.BOOLEAN_OBJ && right.Type() == obj.BOOLEAN_OBJ {
			return vm.push(nativeBoolToBooleanObj(left.(*obj.Boolean).Value == right.(*obj.Boolean).Value))
		}
		if left.Type() == obj.NULL_OBJ && right.Type() == obj.NULL_OBJ {
			return vm.push(nativeBoolToBooleanObj(true))
		}
		return vm.push(nativeBoolToBooleanObj(false))
	case code.OpNotEqual:
		if left.Type() == obj.BOOLEAN_OBJ && right.Type() == obj.BOOLEAN_OBJ {
			return vm.push(nativeBoolToBooleanObj(left.(*obj.Boolean).Value != right.(*obj.Boolean).Value))
		}
		if left.Type() == obj.NULL_OBJ && right.Type() == obj.NULL_OBJ {
			return vm.push(nativeBoolToBooleanObj(false))
		}
		if (left.Type() == obj.NULL_OBJ) != (right.Type() == obj.NULL_OBJ) {
			return vm.push(nativeBoolToBooleanObj(true))
		}
		return vm.push(nativeBoolToBooleanObj(left != right))
	default:
		return vm.push(&obj.Error{Message: fmt.Sprintf("unknown operator: %d (%s %s)", op, left.Type(), right.Type())})
	}
}

func (vm *VM) executeBangOperator() error {
	operand := vm.pop()
	if operand == nil {
		operand = Null
	}
	if errObj, ok := operand.(*obj.Error); ok && !errObj.Inert {
		return vm.push(errObj)
	}

	switch operand {
	case True:
		return vm.push(False)
	case False:
		return vm.push(True)
	case Null:
		return vm.push(True)
	default:
		if b, ok := operand.(*obj.Boolean); ok {
			if b.Value {
				return vm.push(False)
			}
			return vm.push(True)
		}
		if _, ok := operand.(*obj.Null); ok {
			return vm.push(True)
		}
		return vm.push(False)
	}
}

func (vm *VM) executeMinusOperator() error {
	operand := vm.pop()
	if operand == nil {
		operand = Null
	}
	if errObj, ok := operand.(*obj.Error); ok && !errObj.Inert {
		return vm.push(errObj)
	}

	switch operand := operand.(type) {
	case *obj.Integer:
		return vm.push(&obj.Integer{Value: -operand.Value})
	case *obj.Float:
		return vm.push(&obj.Float{Value: -operand.Value})
	}

	return vm.push(&obj.Error{Message: fmt.Sprintf("unknown prefix operator: -%s", operand.Type())})
}

func (vm *VM) buildArray(startIndex, endIndex int) obj.Object {
	elements := make([]obj.Object, endIndex-startIndex)

	for i := startIndex; i < endIndex; i++ {
		elements[i-startIndex] = vm.stack[i]
		if elements[i-startIndex] == nil {
			elements[i-startIndex] = Null
		}
	}

	return &obj.Array{Elements: elements}
}

func (vm *VM) buildHash(startIndex, endIndex int) (obj.Object, obj.Object) {
	hashedPairs := make(map[obj.HashKey]obj.HashPair)
	order := make([]obj.HashKey, 0, (endIndex-startIndex)/2)

	for i := startIndex; i < endIndex; i += 2 {
		key := vm.stack[i]
		value := vm.stack[i+1]
		if key == nil {
			key = Null
		}
		if value == nil {
			value = Null
		}
		if errObj, ok := key.(*obj.Error); ok && !errObj.Inert {
			return nil, errObj
		}
		if errObj, ok := value.(*obj.Error); ok && !errObj.Inert {
			return nil, errObj
		}

		pair := obj.HashPair{Key: key, Value: value}

		hashKey, ok := key.(obj.Hashable)
		if !ok {
			return nil, &obj.Error{Message: fmt.Sprintf("unusable as hash key: %s", key.Type())}
		}

		hashed := hashKey.HashKey()
		if _, exists := hashedPairs[hashed]; !exists {
			order = append(order, hashed)
		}
		hashedPairs[hashed] = pair
	}

	return &obj.Hash{Pairs: hashedPairs, Order: order}, nil
}

func (vm *VM) executeArrayIndex(array, index obj.Object) error {
	if array == nil {
		array = Null
	}
	if index == nil {
		index = Null
	}
	if errObj, ok := array.(*obj.Error); ok && !errObj.Inert {
		return vm.push(errObj)
	}
	if errObj, ok := index.(*obj.Error); ok && !errObj.Inert {
		return vm.push(errObj)
	}
	arrayObj := array.(*obj.Array)
	i, ok := index.(*obj.Integer)
	if !ok {
		return vm.push(&obj.Error{Message: fmt.Sprintf("index operator requires integer index, got %s", index.Type())})
	}
	max0 := int64(len(arrayObj.Elements) - 1)

	if i.Value < 0 || i.Value > max0 {
		return vm.push(Null)
	}

	return vm.push(arrayObj.Elements[i.Value])
}

func (vm *VM) executeMatrixIndex(matrix, index obj.Object) error {
	if errObj, ok := matrix.(*obj.Error); ok && !errObj.Inert {
		return vm.push(errObj)
	}
	if errObj, ok := index.(*obj.Error); ok && !errObj.Inert {
		return vm.push(errObj)
	}
	matrixObj := matrix.(*obj.Matrix)
	i, ok := index.(*obj.Integer)
	if !ok {
		return vm.push(&obj.Error{Message: fmt.Sprintf("index operator requires integer index, got %s", index.Type())})
	}
	if i.Value < 0 || i.Value >= int64(matrixObj.Rows) {
		return vm.push(Null)
	}
	row := matrixObj.Data[i.Value]
	copied := make([]obj.Object, len(row))
	copy(copied, row)
	return vm.push(&obj.Array{Elements: copied})
}

func (vm *VM) executeHashIndex(hash, index obj.Object) error {
	if errObj, ok := hash.(*obj.Error); ok && !errObj.Inert {
		return vm.push(errObj)
	}
	if errObj, ok := index.(*obj.Error); ok && !errObj.Inert {
		return vm.push(errObj)
	}
	hashObj := hash.(*obj.Hash)

	key, ok := index.(obj.Hashable)
	if !ok {
		return vm.push(&obj.Error{Message: fmt.Sprintf("unusable as hash key: %s", index.Type())})
	}

	pair, ok := hashObj.Pairs[key.HashKey()]
	if !ok {
		return vm.push(Null)
	}

	return vm.push(pair.Value)

}

func (vm *VM) executeIndexExpression(left, index obj.Object) error {
	if left == nil {
		left = Null
	}
	if index == nil {
		index = Null
	}
	if errObj, ok := left.(*obj.Error); ok && !errObj.Inert {
		return vm.push(errObj)
	}
	if errObj, ok := index.(*obj.Error); ok && !errObj.Inert {
		return vm.push(errObj)
	}
	switch {
	case left.Type() == obj.ARRAY_OBJ && index.Type() == obj.INTEGER_OBJ:
		return vm.executeArrayIndex(left, index)
	case left.Type() == obj.MATRIX_OBJ && index.Type() == obj.INTEGER_OBJ:
		return vm.executeMatrixIndex(left, index)
	case left.Type() == obj.ARRAY_OBJ:
		return vm.push(&obj.Error{Message: fmt.Sprintf("index operator requires integer index, got %s", index.Type())})
	case left.Type() == obj.MATRIX_OBJ:
		return vm.push(&obj.Error{Message: fmt.Sprintf("index operator requires integer index, got %s", index.Type())})
	case left.Type() == obj.HASH_OBJ:
		return vm.executeHashIndex(left, index)
	default:
		return vm.push(&obj.Error{Message: fmt.Sprintf("index operator not supported: %s", left.Type())})
	}
}

func (vm *VM) executeMatrixCell(matObj, rowIdxObj, colIdxObj obj.Object) error {
	if matObj == nil {
		matObj = Null
	}
	if rowIdxObj == nil {
		rowIdxObj = Null
	}
	if colIdxObj == nil {
		colIdxObj = Null
	}
	if errObj, ok := matObj.(*obj.Error); ok && !errObj.Inert {
		return vm.push(errObj)
	}
	if errObj, ok := rowIdxObj.(*obj.Error); ok && !errObj.Inert {
		return vm.push(errObj)
	}
	if errObj, ok := colIdxObj.(*obj.Error); ok && !errObj.Inert {
		return vm.push(errObj)
	}
	if mat, ok := matObj.(*obj.Matrix); ok {
		rowIdx, ok := rowIdxObj.(*obj.Integer)
		if !ok {
			return vm.push(&obj.Error{Message: fmt.Sprintf("index operator requires integer index, got %s", rowIdxObj.Type())})
		}
		colIdx, ok := colIdxObj.(*obj.Integer)
		if !ok {
			return vm.push(&obj.Error{Message: fmt.Sprintf("index operator requires integer index, got %s", colIdxObj.Type())})
		}
		if rowIdx.Value < 0 || rowIdx.Value >= int64(mat.Rows) || rowIdx.Value >= int64(len(mat.Data)) {
			return vm.push(Null)
		}
		row := mat.Data[rowIdx.Value]
		if colIdx.Value < 0 || colIdx.Value >= int64(mat.Cols) || colIdx.Value >= int64(len(row)) {
			return vm.push(Null)
		}
		return vm.push(row[colIdx.Value])
	}
	if err := vm.executeIndexExpression(matObj, rowIdxObj); err != nil {
		return err
	}
	tmp := vm.pop()
	return vm.executeIndexExpression(tmp, colIdxObj)
}

func (vm *VM) executeSingleIndexAssign(kind int) error {
	val := vm.pop()
	index := vm.pop()
	left := vm.pop()
	if left == nil {
		left = Null
	}
	if index == nil {
		index = Null
	}
	if val == nil {
		val = Null
	}
	if errObj, ok := left.(*obj.Error); ok && !errObj.Inert {
		vm.placeStack(errObj)
		return nil
	}
	if errObj, ok := index.(*obj.Error); ok && !errObj.Inert {
		vm.placeStack(errObj)
		return nil
	}
	if errObj, ok := val.(*obj.Error); ok && !errObj.Inert {
		vm.placeStack(errObj)
		return nil
	}

	result := vm.singleIndexAssign(left, index, val, kind)
	vm.placeStack(result)
	return nil
}

func (vm *VM) singleIndexAssign(left, index, val obj.Object, kind int) obj.Object {
	opStr := ""
	switch kind {
	case 1:
		opStr = "+"
	case 2:
		opStr = "-"
	case 3:
		opStr = "*"
	case 4:
		opStr = "/"
	case 5:
		opStr = "%"
	}
	if hash, ok := left.(*obj.Hash); ok {
		key, ok := index.(obj.Hashable)
		if !ok {
			return &obj.Error{Message: fmt.Sprintf("unusable as hash key: %s", index.Type())}
		}
		hashKey := key.HashKey()
		if kind == 0 {
			if _, exists := hash.Pairs[hashKey]; !exists {
				hash.Order = append(hash.Order, hashKey)
			}
			hash.Pairs[hashKey] = obj.HashPair{Key: index, Value: val}
			return Null
		}
		pair, ok := hash.Pairs[hashKey]
		if !ok {
			return &obj.Error{Message: fmt.Sprintf("key not found: %s", index.Inspect())}
		}
		res := executeBinaryOperation(kindToOpcode(kind), pair.Value, val)
		if errObj, ok := res.(*obj.Error); ok && !errObj.Inert {
			_ = opStr
			return res
		}
		hash.Pairs[hashKey] = obj.HashPair{Key: index, Value: res}
		return Null
	}
	if mat, ok := left.(*obj.Matrix); ok {
		i, ok := index.(*obj.Integer)
		if !ok {
			return &obj.Error{Message: fmt.Sprintf("index assignment requires integer index, got %s", index.Type())}
		}
		if i.Value < 0 || i.Value >= int64(mat.Rows) {
			return &obj.Error{Message: fmt.Sprintf("index out of range: %d", i.Value)}
		}
		if kind != 0 {
			return &obj.Error{Message: fmt.Sprintf("matrix row assignment only supports =, got %s", kindToOpString(kind))}
		}
		arr, ok := val.(*obj.Array)
		if !ok {
			return &obj.Error{Message: fmt.Sprintf("matrix row assignment requires array, got %s", val.Type())}
		}
		if len(arr.Elements) != mat.Cols {
			return &obj.Error{Message: fmt.Sprintf("matrix row assignment dimension mismatch: got %d, want %d", len(arr.Elements), mat.Cols)}
		}
		for _, e := range arr.Elements {
			if _, ok := e.(*obj.Integer); !ok {
				if _, ok := e.(*obj.Float); !ok {
					return &obj.Error{Message: fmt.Sprintf("matrix row elements must be numeric, got %s", e.Type())}
				}
			}
		}
		newRow := make([]obj.Object, mat.Cols)
		copy(newRow, arr.Elements)
		mat.Data[i.Value] = newRow
		return Null
	}
	array, ok := left.(*obj.Array)
	if !ok {
		return &obj.Error{Message: fmt.Sprintf("index assignment requires array or hash, got %s", left.Type())}
	}
	i, ok := index.(*obj.Integer)
	if !ok {
		return &obj.Error{Message: fmt.Sprintf("index assignment requires integer index, got %s", index.Type())}
	}
	if i.Value < 0 || i.Value >= int64(len(array.Elements)) {
		return &obj.Error{Message: fmt.Sprintf("index out of range: %d", i.Value)}
	}
	if kind == 0 {
		array.Elements[i.Value] = val
		return Null
	}
	res := executeBinaryOperation(kindToOpcode(kind), array.Elements[i.Value], val)
	if errObj, ok := res.(*obj.Error); ok && !errObj.Inert {
		return res
	}
	array.Elements[i.Value] = res
	return Null
}

// executeDeepIndexAssign performs a[]...[] = v for any nesting depth,
// supporting hash/array/matrix containers at every level.
func (vm *VM) executeDeepIndexAssign(kind, depth int) error {
	val := vm.pop()
	keys := make([]obj.Object, depth)
	for i := depth - 1; i >= 0; i-- {
		keys[i] = vm.pop()
	}
	root := vm.pop()
	if root == nil {
		root = Null
	}
	if val == nil {
		val = Null
	}
	for i := range keys {
		if keys[i] == nil {
			keys[i] = Null
		}
	}
	for _, o := range append([]obj.Object{root, val}, keys...) {
		if errObj, ok := o.(*obj.Error); ok && errObj != nil && !errObj.Inert {
			vm.placeStack(errObj)
			return nil
		}
	}

	cur := root
	// Matrices copy their rows on read (executeMatrixIndex), so m[i][j] = v
	// must write directly into mat.Data. Matrix elements are numeric, so a
	// matrix can only ever be the second-to-last container.
	if mat, ok := cur.(*obj.Matrix); ok && depth == 2 {
		result := vm.matrixCellAssign(mat, keys[0], keys[1], val, kind)
		vm.placeStack(result)
		return nil
	}
	for i := 0; i < depth-1; i++ {
		if err := vm.executeIndexExpression(cur, keys[i]); err != nil {
			return err
		}
		cur = vm.pop()
		if errObj, ok := cur.(*obj.Error); ok && errObj != nil && !errObj.Inert {
			vm.placeStack(errObj)
			return nil
		}
	}

	result := vm.singleIndexAssign(cur, keys[depth-1], val, kind)
	vm.placeStack(result)
	return nil
}

func kindToOpcode(kind int) code.Opcode {
	switch kind {
	case 1:
		return code.OpAdd
	case 2:
		return code.OpSub
	case 3:
		return code.OpMul
	case 4:
		return code.OpDiv
	case 5:
		return code.OpMod
	default:
		return code.OpAdd
	}
}

// matrixCellAssign writes m[row][col] directly into the matrix data,
// supporting = and the compound assignment operators.
func (vm *VM) matrixCellAssign(mat *obj.Matrix, rowIdxObj, colIdxObj, val obj.Object, kind int) obj.Object {
	rowIdx, ok := rowIdxObj.(*obj.Integer)
	if !ok {
		return &obj.Error{Message: fmt.Sprintf("index operator requires integer index, got %s", rowIdxObj.Type())}
	}
	colIdx, ok := colIdxObj.(*obj.Integer)
	if !ok {
		return &obj.Error{Message: fmt.Sprintf("index operator requires integer index, got %s", colIdxObj.Type())}
	}
	if rowIdx.Value < 0 || rowIdx.Value >= int64(mat.Rows) {
		return &obj.Error{Message: fmt.Sprintf("index out of range: %d", rowIdx.Value)}
	}
	if colIdx.Value < 0 || colIdx.Value >= int64(mat.Cols) {
		return &obj.Error{Message: fmt.Sprintf("index out of range: %d", colIdx.Value)}
	}
	if kind == 0 {
		if !isNumeric(val) {
			return &obj.Error{Message: fmt.Sprintf("matrix element must be numeric, got %s", val.Type())}
		}
		mat.Data[rowIdx.Value][colIdx.Value] = val
		return Null
	}
	curr := mat.Data[rowIdx.Value][colIdx.Value]
	res := executeBinaryOperation(kindToOpcode(kind), curr, val)
	if errObj, ok := res.(*obj.Error); ok && !errObj.Inert {
		return res
	}
	if !isNumeric(res) {
		return &obj.Error{Message: fmt.Sprintf("matrix element must be numeric, got %s", res.Type())}
	}
	mat.Data[rowIdx.Value][colIdx.Value] = res
	return Null
}

func isNumeric(o obj.Object) bool {
	if _, ok := o.(*obj.Integer); ok {
		return true
	}
	if _, ok := o.(*obj.Float); ok {
		return true
	}
	return false
}

func kindToOpString(kind int) string {
	switch kind {
	case 1:
		return "+="
	case 2:
		return "-="
	case 3:
		return "*="
	case 4:
		return "/="
	case 5:
		return "%="
	default:
		return "="
	}
}

func (vm *VM) executeTry() error {
	if n := len(vm.tryGuards); n > 0 {
		vm.tryGuards = vm.tryGuards[:n-1]
	}
	val := vm.pop()
	if val == nil {
		val = Null
	}
	// try() captures any error value, inert or fatal: wrapping an
	// inert error in try() explicitly asks for the [false, msg] form.
	if errObj, ok := val.(*obj.Error); ok {
		arr := &obj.Array{Elements: []obj.Object{False, &obj.String{Value: errObj.Message}}}
		return vm.push(arr)
	}
	arr := &obj.Array{Elements: []obj.Object{True, val}}
	return vm.push(arr)
}

func (vm *VM) currentFrame() *Frame {
	return vm.frames[vm.frameIndex-1]
}

func (vm *VM) pushFrame(f *Frame) error {
	if vm.frameIndex >= MaxFrames {
		return vm.currentError("maximum call depth exceeded")
	}
	vm.frames[vm.frameIndex] = f
	vm.frameIndex++
	return nil
}

func (vm *VM) popFrame() *Frame {
	vm.frameIndex--
	return vm.frames[vm.frameIndex]
}

func (vm *VM) callFunction(cl *obj.Closure, numArgs int) error {
	if numArgs != cl.Fn.NumParams {
		msg := fmt.Sprintf("wrong number of arguments. got=%d, want=%d", numArgs, cl.Fn.NumParams)
		vm.sp -= numArgs + 1
		if vm.sp < 0 {
			vm.sp = 0
		}
		return vm.push(&obj.Error{Message: msg})
	}

	// Call depth overflow is an ordinary Error value so try() can catch it;
	// an uncaught overflow aborts at the next statement boundary.
	if vm.frameIndex >= MaxFrames {
		vm.sp -= numArgs + 1
		if vm.sp < 0 {
			vm.sp = 0
		}
		return vm.push(&obj.Error{Message: "maximum call depth exceeded"})
	}

	home := cl.Globals
	if home == nil {
		home = vm.globals
	}
	homeConst := cl.Constants
	if homeConst == nil {
		homeConst = vm.constant
	}
	frame := NewFrame(cl, vm.sp-numArgs, home)
	err := vm.pushFrame(frame)
	if err != nil {
		return err
	}

	vm.globals = home
	vm.constant = homeConst
	need := frame.basePointer + cl.Fn.NumLocals
	if need > len(vm.stack) {
		vm.growStack(need)
	}
	vm.sp = need
	for i := numArgs; i < cl.Fn.NumLocals; i++ {
		vm.stack[frame.basePointer+i] = nil
	}

	return nil
}

func (vm *VM) callBuiltin(builtin *obj.Builtin, numArgs int) error {
	args := vm.stack[vm.sp-numArgs : vm.sp]

	result := builtin.Fn(args...)
	vm.sp = vm.sp - numArgs - 1

	if result != nil {
		return vm.push(result)
	}
	return vm.push(Null)
}

// vmErrorTolerantBuiltins lists builtins that meaningfully accept error
// values, so an error argument must be delivered to them instead of
// short-circuiting the call.
var vmErrorTolerantBuiltins = []string{"string", "type", "is_error", "__print", "__eprint", "__panic"}

func vmBuiltinAcceptsError(fn obj.Object) bool {
	bi, ok := fn.(*obj.Builtin)
	if !ok {
		return false
	}
	for _, name := range vmErrorTolerantBuiltins {
		if b := obj.GetBuiltinByName(name); b != nil && bi == b {
			return true
		}
	}
	return false
}

// boundaryError applies abort-on-error semantics at statement boundaries
// (OpPop, stores, index assignment, jump conditions). Without an
// active try() the error aborts the run. With an active try() guard the
// error is routed to the innermost guard: same-frame guards abandon the
// try expression and resume at its OpTry (so try(if <error> {...}) and
// errors inside branches/stores are catchable), while guards in an outer
// frame make the current frame return the error as a value.
func (vm *VM) boundaryError(v obj.Object) error {
	errObj, ok := v.(*obj.Error)
	if !ok || errObj == nil {
		return nil
	}
	if errObj.Inert {
		// User-created error values are ordinary values: binding,
		// storing, printing, or returning them never aborts execution
		// and is never intercepted by try() guards.
		return nil
	}
	if len(vm.tryGuards) == 0 {
		return fmt.Errorf("%s", formatError(errObj))
	}
	g := vm.tryGuards[len(vm.tryGuards)-1]
	if g.frameIdx == vm.frameIndex-1 {
		vm.sp = g.sp
		if err := vm.push(errObj); err != nil {
			return err
		}
		vm.currentFrame().ip = g.tryIp - 1
		return errUnwound
	}
	// The error surfaced in a deeper frame: return it as that frame's value
	// and let the caller's boundary handling pick it up again.
	returnValue := errObj
	popped := vm.popFrame()
	vm.pruneTryGuards()
	vm.sp = popped.basePointer - 1
	vm.globals = vm.currentFrame().globals
	if cl := vm.currentFrame().cl; cl != nil && cl.Constants != nil {
		vm.constant = cl.Constants
	}
	if err := vm.push(returnValue); err != nil {
		return err
	}
	return errUnwound
}

// pruneTryGuards drops guards belonging to frames that no longer exist.
func (vm *VM) pruneTryGuards() {
	for len(vm.tryGuards) > 0 && vm.tryGuards[len(vm.tryGuards)-1].frameIdx >= vm.frameIndex {
		vm.tryGuards = vm.tryGuards[:len(vm.tryGuards)-1]
	}
}

func (vm *VM) executeCall(numArgs int) error {
	callee := vm.stack[vm.sp-1-numArgs]
	if callee == nil {
		callee = Null
	}
	if errObj, ok := callee.(*obj.Error); ok && !errObj.Inert {
		vm.sp -= numArgs + 1
		if vm.sp < 0 {
			vm.sp = 0
		}
		return vm.push(errObj)
	}
	// Any error argument short-circuits the call (the callee never
	// executes) unless it is a builtin that accepts errors. First error
	// in order wins.
	if numArgs >= 1 && !vmBuiltinAcceptsError(callee) {
		for i := vm.sp - numArgs; i < vm.sp; i++ {
			if errObj, ok := vm.stack[i].(*obj.Error); ok && errObj != nil && !errObj.Inert {
				vm.sp -= numArgs + 1
				if vm.sp < 0 {
					vm.sp = 0
				}
				return vm.push(errObj)
			}
		}
	}

	switch callee := callee.(type) {
	case *obj.Closure:
		return vm.callFunction(callee, numArgs)
	case *obj.Builtin:
		return vm.callBuiltin(callee, numArgs)
	default:
		msg := fmt.Sprintf("not a function: %s", callee.Type())
		vm.sp -= numArgs + 1
		if vm.sp < 0 {
			vm.sp = 0
		}
		return vm.push(&obj.Error{Message: msg})
	}
}

func (vm *VM) pushClosure(constIndex, numFree int) error {
	constant := vm.constant[constIndex]
	function, ok := constant.(*obj.CompiledFunction)
	if !ok {
		return vm.currentError("not a function: %+v", constant)
	}

	free := make([]obj.Object, numFree)
	for i := range numFree {
		entry := vm.stack[vm.sp-numFree+i]
		if cell, ok := entry.(*obj.Cell); ok && cell != nil {
			free[i] = cell
		} else {
			free[i] = entry
		}
	}
	vm.sp -= numFree

	closure := &obj.Closure{Fn: function, Free: free, Globals: vm.globals, Constants: vm.constant}
	return vm.push(closure)
}

func isTruthy(o obj.Object) bool {
	if o == nil {
		return false
	}
	if errObj, ok := o.(*obj.Error); ok && errObj != nil && !errObj.Inert {
		return true
	}
	switch o := o.(type) {
	case *obj.Boolean:
		return o.Value
	case *obj.Null:
		return false
	default:
		return true
	}
}

func NewWithGlobalsStore(bytecode *compiler.Bytecode, s []obj.Object) *VM {
	vm := New(bytecode)
	vm.globals = s
	if vm.frameIndex > 0 && len(vm.frames) > 0 && vm.frames[0] != nil {
		vm.frames[0].globals = s
		if vm.frames[0].cl != nil {
			vm.frames[0].cl.Globals = s
		}
	}

	return vm
}

func (vm *VM) executeImport(spec *obj.ImportSpec) obj.Object {
	mod, loadErr := vm.loadModule(spec.Path)
	if loadErr != nil {
		return loadErr
	}
	switch spec.Kind {
	case obj.ImportStar, obj.ImportNamed:
		for i, name := range spec.Names {
			if i >= len(spec.Targets) {
				return &obj.Error{Message: fmt.Sprintf("import target mismatch for %s", name)}
			}
			childIdx, ok := mod.Exports[name]
			if !ok {
				if mod.AllSymbols != nil {
					if _, inAll := mod.AllSymbols[name]; inAll {
						return &obj.Error{Message: fmt.Sprintf("module %s has no public export named %s (%s is private)", spec.Path, name, name)}
					}
				}
				if mod.Env != nil {
					if _, ok := mod.Env.Get(name); ok {
						if !mod.Env.IsPublic(name) {
							return &obj.Error{Message: fmt.Sprintf("module %s has no public export named %s (%s is private)", spec.Path, name, name)}
						}
					}
				}
				return &obj.Error{Message: fmt.Sprintf("module %s has no export named %s", spec.Path, name)}
			}
			var val obj.Object
			if childIdx >= 0 && childIdx < len(mod.Globals) {
				val = mod.Globals[childIdx]
			}
			if val == nil {
				val = Null
			}
			if spec.Targets[i] >= 0 && spec.Targets[i] < len(vm.globals) {
				vm.globals[spec.Targets[i]] = val
			}
		}
		return Null
	case obj.ImportModule:
		alias := spec.Alias
		if alias == "" {
			base := filepath.Base(spec.Path)
			alias = strings.TrimSuffix(base, ".zd")
			if alias == "" || alias == "." {
				alias = spec.Path
			}
		}
		newMod := &obj.Module{Name: alias, Globals: mod.Globals, Exports: mod.Exports, AllSymbols: mod.AllSymbols, Publics: mod.Publics}
		if spec.AliasIndex >= 0 && spec.AliasIndex < len(vm.globals) {
			vm.globals[spec.AliasIndex] = newMod
		}
		return Null
	default:
		return &obj.Error{Message: fmt.Sprintf("unknown import kind %d", spec.Kind)}
	}
}

func (vm *VM) loadModule(path string) (*obj.Module, *obj.Error) {
	if cached, ok := vmModuleCache[path]; ok {
		return cached, nil
	}
	if vmLoading[path] {
		return nil, &obj.Error{Message: fmt.Sprintf("circular import detected: %s", path)}
	}
	data, err := zstdlib.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, &obj.Error{Message: fmt.Sprintf("module not found: %s", path)}
		}
		return nil, &obj.Error{Message: fmt.Sprintf("could not read module %s: %s", path, err)}
	}
	l := lexer.New(string(data))
	p := parser.New(l)
	prog := p.ParseProgram()
	if len(p.Errors()) > 0 {
		return nil, &obj.Error{Message: fmt.Sprintf("parse errors in module %s: %v", path, p.Errors())}
	}
	comp := compiler.New()
	comp.BaseDir = filepath.Dir(path)
	if err := comp.Compile(prog); err != nil {
		return nil, &obj.Error{Message: err.Error()}
	}
	bc := comp.Bytecode()
	childGlobals := make([]obj.Object, GlobalsSize)
	vmLoading[path] = true
	defer delete(vmLoading, path)
	childVM := NewWithGlobalsStore(bc, childGlobals)
	if err := childVM.Run(); err != nil {
		return nil, &obj.Error{Message: err.Error()}
	}
	pubs := map[string]bool{}
	for k := range bc.Exports {
		pubs[k] = true
	}
	modName := strings.TrimSuffix(filepath.Base(path), ".zd")
	mod := &obj.Module{Name: modName, Globals: childGlobals, Exports: bc.Exports, AllSymbols: bc.AllSymbols, Publics: pubs}
	vmModuleCache[path] = mod
	return mod, nil
}

func (vm *VM) executeGetProp(modObj obj.Object, prop string) obj.Object {
	if modObj == nil {
		modObj = Null
	}
	if errObj, ok := modObj.(*obj.Error); ok && !errObj.Inert {
		return errObj
	}
	if mod, ok := modObj.(*obj.Module); ok {
		if mod.Exports != nil && mod.Globals != nil {
			if idx, ok := mod.Exports[prop]; ok {
				var v obj.Object
				if idx >= 0 && idx < len(mod.Globals) {
					v = mod.Globals[idx]
				}
				if v == nil {
					v = Null
				}
				return v
			}
			if mod.AllSymbols != nil {
				if _, inAll := mod.AllSymbols[prop]; inAll {
					return &obj.Error{Message: fmt.Sprintf("undefined property %s on module %s (%s is private)", prop, mod.Name, prop)}
				}
			}
			if mod.Env != nil {
				if val, ok := mod.Env.Get(prop); ok {
					if !mod.Env.IsPublic(prop) {
						return &obj.Error{Message: fmt.Sprintf("undefined property %s on module %s (%s is private)", prop, mod.Name, prop)}
					}
					return val
				}
				return &obj.Error{Message: fmt.Sprintf("undefined property %s on module %s", prop, mod.Name)}
			}
			return &obj.Error{Message: fmt.Sprintf("undefined property %s on module %s", prop, mod.Name)}
		}
		if mod.Env != nil {
			val, ok := mod.Env.Get(prop)
			if !ok {
				return &obj.Error{Message: fmt.Sprintf("undefined property %s on module %s", prop, mod.Name)}
			}
			if !mod.Env.IsPublic(prop) {
				return &obj.Error{Message: fmt.Sprintf("undefined property %s on module %s (%s is private)", prop, mod.Name, prop)}
			}
			return val
		}
		return &obj.Error{Message: fmt.Sprintf("undefined property %s on module %s", prop, mod.Name)}
	}
	return &obj.Error{Message: fmt.Sprintf("property access not supported on type %s", modObj.Type())}
}

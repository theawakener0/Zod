package object

import (
	"bytes"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/theawakener0/Zod/ast"
	"github.com/theawakener0/Zod/code"
	tk "github.com/theawakener0/Zod/token"
)

type ObjectType string

const (
	INTEGER_OBJ = "INTEGER"
	FLOAT_OBJ = "FLOAT"
	BOOLEAN_OBJ = "BOOLEAN"
	NULL_OBJ = "NULL"
	RETURN_VALUE_OBJ = "RETURN_VALUE"
	ERROR_OBJ = "ERROR"
	BREAK_OBJ = "BREAK"
	CONTINUE_OBJ = "CONTINUE"
	FUNCTION_OBJ = "FUNCTION"
	STRING_OBJ = "STRING"
	BYTES_OBJ = "BYTES"
	BUILTIN_OBJ = "BUILTIN"
	ARRAY_OBJ = "ARRAY"
	HASH_OBJ = "HASH"
	MATRIX_OBJ = "MATRIX"
	COMPILED_FUNCTION_OBJ = "COMPILED_FUNCTION_OBJ"
	CLOSURE_OBJ = "CLOSURE"
	CELL_OBJ = "CELL"
	MODULE_OBJ = "MODULE"
	IMPORT_SPEC_OBJ = "IMPORT_SPEC"
	FILE_OBJ = "FILE"
)

const (
	ImportStar   = 0
	ImportNamed  = 1
	ImportModule = 2
)

type Object interface {
	Type() ObjectType
	Inspect() string
}

type HashKey struct {
	Type ObjectType
	Value uint64
}

type Hashable interface {
	HashKey() HashKey
}

type Integer struct {
	Value int64
}

func (i *Integer) Type() ObjectType {
	return INTEGER_OBJ
}
func (i *Integer) Inspect() string {
	return strconv.FormatInt(i.Value, 10)
}
func (i *Integer) HashKey() HashKey {
	return HashKey{Type: i.Type(), Value: uint64(i.Value)}
}

type Float struct {
	Value float64
}

func (f *Float) Type() ObjectType {
	return FLOAT_OBJ
}
func (f *Float) Inspect() string {
	s := strconv.FormatFloat(f.Value, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}
func (f *Float) HashKey() HashKey {
	if f.Value == math.Trunc(f.Value) {
		iv := int64(f.Value)
		if float64(iv) == f.Value {
			return HashKey{Type: INTEGER_OBJ, Value: uint64(iv)}
		}
	}
	return HashKey{Type: f.Type(), Value: math.Float64bits(f.Value)}
}

type Boolean struct {
	Value bool
}

func (b *Boolean) Type() ObjectType {
	return BOOLEAN_OBJ
}
func (b *Boolean) Inspect() string {
	return strconv.FormatBool(b.Value)
}
func (b *Boolean) HashKey() HashKey {
	var value uint64

	if b.Value {
		value = 1
	} else {
		value = 0
	}

	return HashKey{Type: b.Type(), Value: value}
}

type Null struct {}

func (n *Null) Type() ObjectType {
	return NULL_OBJ
}
func (n *Null) Inspect() string {
	return "null"
}

type ReturnValue struct {
	Value Object
}

func (rv *ReturnValue) Type() ObjectType {
	return RETURN_VALUE_OBJ
}
func (rv *ReturnValue) Inspect() string {
	return rv.Value.Inspect()
}

type Error struct {
	Message string
	// Pos is where the error originated (zero if unknown). Trace holds
	// call-site positions, innermost first, starting with the origin.
	// These are structured metadata: Message stays raw so try() results
	// are unaffected; formatting happens at the uncaught boundary.
	Pos   tk.Pos
	Trace []tk.Pos
	// Inert marks user-created error values (from the error() builtin).
	// Inert errors are ordinary values: they can be bound, stored, and
	// printed without aborting execution. Non-inert errors represent
	// runtime/builtin failures and abort at statement boundaries unless
	// caught by try().
	Inert bool
}

// Format renders the error with its origin position and call trace,
// e.g. "1:18: division by zero\n  called from 2:17". With no position
// it returns the raw message.
func (e *Error) Format() string {
	pos := e.Pos
	if !pos.Valid() && len(e.Trace) > 0 {
		pos = e.Trace[0]
	}
	if !pos.Valid() {
		return e.Message
	}
	var sb strings.Builder
	sb.WriteString(pos.String())
	sb.WriteString(": ")
	sb.WriteString(e.Message)
	for i, p := range e.Trace {
		if i == 0 && p == pos {
			continue
		}
		sb.WriteString("\n  called from ")
		sb.WriteString(p.String())
	}
	return sb.String()
}

func (e *Error) Type() ObjectType {
	return ERROR_OBJ
}

func (e *Error) Inspect() string {
	return "Error: " + e.Message
}

type Break struct{}

func (b *Break) Type() ObjectType {
	return BREAK_OBJ
}
func (b *Break) Inspect() string {
	return "break"
}

type Continue struct{}

func (c *Continue) Type() ObjectType {
	return CONTINUE_OBJ
}
func (c *Continue) Inspect() string {
	return "continue"
}

type Function struct {
	Parameters 	[]*ast.Identifier
	Body 		*ast.BlockStatement
	Env 		*Enviroment
}

func (f *Function) Type() ObjectType {
	return FUNCTION_OBJ
}

func (f *Function) Inspect() string {
	var out bytes.Buffer
	
	params := make([]string, 0, len(f.Parameters))
	for _, param := range f.Parameters {
		params = append(params, param.String())
	}

	out.WriteString("fn")
	out.WriteString("(")
	out.WriteString(strings.Join(params, ", "))
	out.WriteString(") {\n")
	out.WriteString(f.Body.String())
	out.WriteString("\n}")

	return out.String()
}

type String struct {
	Value string
}

func (s *String) Type() ObjectType {
	return STRING_OBJ
}
func (s *String) Inspect() string {
	return s.Value
}
func (s *String) HashKey() HashKey {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	h := uint64(offset64)
	for i := 0; i < len(s.Value); i++ {
		h ^= uint64(s.Value[i])
		h *= prime64
	}
	return HashKey{Type: s.Type(), Value: h}
}

type Bytes struct {
	Value []byte
}

func (b *Bytes) Type() ObjectType { return BYTES_OBJ }
func (b *Bytes) Inspect() string { return string(b.Value) }
func (b *Bytes) HashKey() HashKey {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	h := uint64(offset64)
	for i := 0; i < len(b.Value); i++ {
		h ^= uint64(b.Value[i])
		h *= prime64
	}
	return HashKey{Type: b.Type(), Value: h}
}

type BuiltinFn func(args ...Object) Object

type File struct {
	F    *os.File
	Path string
	Mode string
}

func (f *File) Type() ObjectType { return FILE_OBJ }
func (f *File) Inspect() string { return "FILE(" + f.Path + ")" }

type Builtin struct {
	Fn BuiltinFn
}

func (b *Builtin) Type() ObjectType {
	return BUILTIN_OBJ
}
func (b *Builtin) Inspect() string {
	return "builtin function"
}

type Array struct {
	Elements []Object
}

func (a *Array) Type() ObjectType {
	return ARRAY_OBJ
}
func (a *Array) Inspect() string {
	var out bytes.Buffer

	elements := make([]string, 0, len(a.Elements))
	for _, element := range a.Elements {
		elements = append(elements, element.Inspect())
	}

	out.WriteString("[")
	out.WriteString(strings.Join(elements, ", "))
	out.WriteString("]")

	return out.String()
}

type Matrix struct {
	Rows int
	Cols int
	Data [][]Object
}

func (m *Matrix) Type() ObjectType {
	return MATRIX_OBJ
}
func (m *Matrix) Inspect() string {
	var out bytes.Buffer

	rows := make([]string, 0, m.Rows)
	for _, row := range m.Data {
		elements := make([]string, 0, m.Cols)
		for _, element := range row {
			elements = append(elements, element.Inspect())
		}
		rows = append(rows, "["+strings.Join(elements, ", ")+"]")
	}

	out.WriteString("[")
	out.WriteString(strings.Join(rows, ", "))
	out.WriteString("]")

	return out.String()
}

type HashPair struct {
	Key		Object
	Value	Object
}

type Hash struct {
	Pairs	map[HashKey]HashPair
	Order	[]HashKey
}

func (h *Hash) Type() ObjectType {
	return HASH_OBJ
}
func (h *Hash) Inspect() string {
	var out bytes.Buffer

	pairs := make([]string, 0, len(h.Pairs))
	if len(h.Order) == 0 && len(h.Pairs) > 0 {
		// Fallback for hashes built without Order 
		rendered := make([]string, 0, len(h.Pairs))
		byRendered := make(map[string]HashPair, len(h.Pairs))
		for _, pair := range h.Pairs {
			r := pair.Key.Inspect()
			if _, exists := byRendered[r]; !exists {
				rendered = append(rendered, r)
				byRendered[r] = pair
			}
		}
		sort.Strings(rendered)
		for _, r := range rendered {
			pair := byRendered[r]
			pairs = append(pairs, pair.Key.Inspect()+": "+pair.Value.Inspect())
		}
	} else {
		for _, key := range h.Order {
			pair := h.Pairs[key]
			pairs = append(pairs, pair.Key.Inspect()+": "+pair.Value.Inspect())
		}
	}

	out.WriteString("{")
	out.WriteString(strings.Join(pairs, ", "))
	out.WriteString("}")

	return out.String()
}

type CompiledFunction struct {
	Instructions code.Instructions
	NumLocals    int
	NumParams    int
	// Positions parallel Instructions by byte offset: Positions[i] is the
	// source position of the instruction at byte offset i (interior bytes
	// repeat the instruction's position). May be nil for synthesized
	// functions (e.g. in tests), meaning "no positions available".
	Positions []tk.Pos
	// ParamNames holds the declared parameter names for display purposes
	// (Inspect / REPL echo). May be nil for synthesized functions.
	ParamNames []string
}

func (cf *CompiledFunction) Type() ObjectType {
	return COMPILED_FUNCTION_OBJ
}

// formatFnInspect renders a function signature for display, e.g.
// "fn(a, b) { ... }", falling back to underscores when only the
// parameter count is known.
func formatFnInspect(paramNames []string, numParams int) string {
	if len(paramNames) == 0 && numParams > 0 {
		paramNames = make([]string, numParams)
		for i := range paramNames {
			paramNames[i] = "_"
		}
	}
	return "fn(" + strings.Join(paramNames, ", ") + ") { ... }"
}

func (cf *CompiledFunction) Inspect() string {
	return formatFnInspect(cf.ParamNames, cf.NumParams)
}

type Closure struct {
	Fn 		*CompiledFunction
	Free 	[]Object
	Globals []Object
	Constants []Object
}

func (cl *Closure) Type() ObjectType {
	return CLOSURE_OBJ
}
func (cl *Closure) Inspect() string {
	if cl.Fn == nil {
		return "fn(...)"
	}
	return cl.Fn.Inspect()
}

type Cell struct {
	Value Object
}

func (c *Cell) Type() ObjectType {
	return CELL_OBJ
}
func (c *Cell) Inspect() string {
	if c.Value == nil {
		return "null"
	}
	return c.Value.Inspect()
}

func NewCell(v Object) *Cell {
	return &Cell{Value: v}
}

func Deref(o Object) Object {
	if cell, ok := o.(*Cell); ok {
		if cell == nil || cell.Value == nil {
			return NULL
		}
		return cell.Value
	}
	if o == nil {
		return NULL
	}
	return o
}

type Module struct {
	Name 	string
	Env 	*Enviroment
	Globals []Object
	Exports map[string]int
	AllSymbols map[string]int
	Publics map[string]bool
}

func (m *Module) Type() ObjectType {
	return MODULE_OBJ
}
func (m *Module) Inspect() string {
	return "module(" + m.Name + ")"
}

type ImportSpec struct {
	Path       string
	Kind       int
	Names      []string
	Targets    []int
	AliasIndex int
	Alias      string
	// Pos is the position of the import statement, for diagnostics
	// such as missing-module errors reported by `zod check`.
	Pos tk.Pos
}

func (s *ImportSpec) Type() ObjectType {
	return IMPORT_SPEC_OBJ
}
func (s *ImportSpec) Inspect() string {
	if s.Alias != "" {
		return "ImportSpec(" + s.Path + " kind=" + strconv.Itoa(s.Kind) + " alias=" + s.Alias + ")"
	}
	return "ImportSpec(" + s.Path + " kind=" + strconv.Itoa(s.Kind) + ")"
}

const (
	smallIntMin = 0
	smallIntMax = 256
)

var smallInts [smallIntMax - smallIntMin + 1]*Integer

func init() {
	for i := range smallInts {
		smallInts[i] = &Integer{Value: int64(smallIntMin + i)}
	}
}

func NewInteger(v int64) *Integer {
	if v >= smallIntMin && v <= smallIntMax {
		return smallInts[v]
	}
	return &Integer{Value: v}
}


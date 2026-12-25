package repl

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/theawakener0/Zod/compiler"
	lx "github.com/theawakener0/Zod/lexer"
	obj "github.com/theawakener0/Zod/object"
	ps "github.com/theawakener0/Zod/parser"
	zstdlib "github.com/theawakener0/Zod/stdlib"
	"github.com/theawakener0/Zod/vm"
)

const PROMPT = "\x1b[0;32m>>\x1b[0m "

func Start(in io.Reader, out io.Writer) {
	scanner := bufio.NewScanner(in)

	constants := make([]obj.Object, 0, 256)
	globals := make([]obj.Object, vm.GlobalsSize)
	symbolTable := compiler.NewSymbolTable()
	for i, v := range obj.Builtins {
		symbolTable.DefineBuiltin(i, v.Name)
	}
	cwd, _ := os.Getwd()

	for {
		fmt.Printf(PROMPT)

		scanned := scanner.Scan()
		if !scanned {
			return
		}

		line := scanner.Text()

		switch line {
		case "/clear":
			fmt.Printf("\x1b[2J\x1b[H")
			continue
		case "/exit":
			// Return so main.run's deferred terminal cleanup runs.
			return
		}

		if line == "/help" || strings.HasPrefix(line, "/help ") {
			topic := strings.TrimSpace(strings.TrimPrefix(line, "/help"))
			if text, ok := obj.HelpText(topic); ok {
				fmt.Fprint(out, text)
			} else {
				fmt.Fprintf(out, "Oh shit here we go again! no documentation for %q\n", topic)
				if suggestion := obj.HelpSuggestion(topic); suggestion != "" {
					fmt.Fprintf(out, "did you mean %q? try: /help %s\n", suggestion, suggestion)
				}
			}
			continue
		}

		var err error
		constants, err = runVM(line, out, constants, globals, symbolTable, cwd)
		if err != nil {
			fmt.Fprintf(out, "Oh shit here we go again! %s\n", err)
		}
	}
}

func runVM(source string, out io.Writer, constants []obj.Object, globals []obj.Object, symbolTable *compiler.SymbolTable, baseDir string) (constantsOut []obj.Object, err error) {
	constantsOut = constants
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("internal error: %v", r)
			constantsOut = constants
		}
	}()

	bytecode, err0 := compileOnly(source, symbolTable, constants, baseDir)
	if err0 != nil {
		return constants, err0
	}

	machine := vm.NewWithGlobalsStore(bytecode, globals)
	err1 := machine.Run()
	if err1 != nil {
		return bytecode.Constant, fmt.Errorf("executing bytecode failed:\n %s", err1)
	}

	LastPopped := machine.LastPoppedStackElem()
	if errObj, ok := LastPopped.(*obj.Error); ok && !errObj.Inert {
		return bytecode.Constant, fmt.Errorf("%s", errObj.Format())
	}
	if LastPopped != nil && LastPopped.Type() != obj.NULL_OBJ {
		io.WriteString(out, LastPopped.Inspect())
		io.WriteString(out, "\n")
	}

	return bytecode.Constant, nil
}

// compileOnly lexes, parses, and compiles source without executing it.
// Parse and compile errors are formatted exactly as runVM reports them.
func compileOnly(source string, symbolTable *compiler.SymbolTable, constants []obj.Object, baseDir string) (*compiler.Bytecode, error) {
	l := lx.New(source)
	p := ps.New(l)

	program := p.ParseProgram()
	if len(p.Errors()) != 0 {
		return nil, fmt.Errorf("%s", formatParseErrors(p.Errors()))
	}

	comp := compiler.NewWithState(symbolTable, constants)
	comp.BaseDir = baseDir
	if err := comp.Compile(program); err != nil {
		return nil, fmt.Errorf("compilation failed:\n %s", err)
	}
	return comp.Bytecode(), nil
}

// Check parses and compiles source (including import resolution) without
// executing it. It returns nil when the program compiles cleanly.
func Check(source string, baseDir string) error {
	constants := make([]obj.Object, 0, 256)
	symbolTable := compiler.NewSymbolTable()
	for i, v := range obj.Builtins {
		symbolTable.DefineBuiltin(i, v.Name)
	}
	bytecode, err := compileOnly(source, symbolTable, constants, baseDir)
	if err != nil {
		return err
	}
	// Compilation deliberately tolerates unresolvable imports (the VM
	// reports them at load time); check is where they should surface
	// early, with the import statement's position.
	for _, c := range bytecode.Constant {
		spec, ok := c.(*obj.ImportSpec)
		if !ok || zstdlib.IsVirtual(spec.Path) {
			continue
		}
		if _, err := compiler.ResolveModulePath(baseDir, spec.Path); err != nil {
			if spec.Pos.Valid() {
				return fmt.Errorf("%s: module not found: %s", spec.Pos, spec.Path)
			}
			return fmt.Errorf("module not found: %s", spec.Path)
		}
	}
	return nil
}

func Execute(source string, out io.Writer, baseDir string) error {
	constants := make([]obj.Object, 0, 256)
	globals := make([]obj.Object, vm.GlobalsSize)
	symbolTable := compiler.NewSymbolTable()
	for i, v := range obj.Builtins {
		symbolTable.DefineBuiltin(i, v.Name)
	}

	_, err := runVM(source, out, constants, globals, symbolTable, baseDir)
	return err
}

func formatParseErrors(errors []string) string {
	var sb strings.Builder
	sb.WriteString("We ran into some problems while parsing your program.\nParse errors:\n")
	for _, msg := range errors {
		sb.WriteString("\t" + msg + "\n")
	}
	return sb.String()
}

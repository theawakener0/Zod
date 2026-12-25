package repl

import (
	"bytes"
	"strings"
	"testing"

	"github.com/theawakener0/Zod/compiler"
	obj "github.com/theawakener0/Zod/object"
	"github.com/theawakener0/Zod/vm"
)

func TestExecuteSuccess(t *testing.T) {
	var out bytes.Buffer
	err := Execute("1 + 2", &out, ".")
	if err != nil {
		t.Fatalf("Execute(1 + 2) err = %v, want nil", err)
	}
	if !strings.Contains(out.String(), "3") {
		t.Fatalf("Execute(1 + 2) out = %q, want to contain %q", out.String(), "3")
	}
}

func TestExecuteParseFailure(t *testing.T) {
	var out bytes.Buffer
	err := Execute("let x = \n", &out, ".")
	if err == nil {
		t.Fatalf("Execute(parse failure) err = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "Parse errors") {
		t.Fatalf("Execute(parse failure) err = %q, want to contain %q", err.Error(), "Parse errors")
	}
	if out.Len() != 0 {
		t.Fatalf("Execute(parse failure) out = %q, want empty (no diagnostics on stdout)", out.String())
	}
}

func TestExecuteRuntimeError(t *testing.T) {
	var out bytes.Buffer
	err := Execute(`1 / 0`, &out, ".")
	if err == nil {
		t.Fatalf("Execute(1/0) err = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "division by zero") {
		t.Fatalf("Execute(1/0) err = %q, want to contain %q", err.Error(), "division by zero")
	}
	if out.Len() != 0 {
		t.Fatalf("Execute(1/0) out = %q, want empty", out.String())
	}
}

func TestExecuteInertErrorValue(t *testing.T) {
	// error("...") creates an inert value: it can be bound and printed
	// without failing execution.
	var out bytes.Buffer
	err := Execute(`let e = error("boom"); e`, &out, ".")
	if err != nil {
		t.Fatalf("Execute(bind error) err = %v, want nil", err)
	}
	if !strings.Contains(out.String(), "Error: boom") {
		t.Fatalf("Execute(bind error) out = %q, want to contain %q", out.String(), "Error: boom")
	}

	out.Reset()
	err = Execute(`error("boom")`, &out, ".")
	if err != nil {
		t.Fatalf("Execute(bare error) err = %v, want nil", err)
	}
	if !strings.Contains(out.String(), "Error: boom") {
		t.Fatalf("Execute(bare error) out = %q, want to contain %q", out.String(), "Error: boom")
	}
}

func TestExecuteFunctionEcho(t *testing.T) {
	var out bytes.Buffer
	err := Execute(`fn(a, b) { a + b }`, &out, ".")
	if err != nil {
		t.Fatalf("Execute(fn) err = %v, want nil", err)
	}
	if !strings.Contains(out.String(), "fn(a, b) { ... }") {
		t.Fatalf("Execute(fn) out = %q, want to contain %q", out.String(), "fn(a, b) { ... }")
	}
	if strings.Contains(out.String(), "0x") {
		t.Fatalf("Execute(fn) out = %q, must not leak a pointer", out.String())
	}
}

func TestExecuteTrySwallows(t *testing.T) {
	var out bytes.Buffer
	err := Execute(`try(error("x"))`, &out, ".")
	if err != nil {
		t.Fatalf("Execute(try(error)) err = %v, want nil", err)
	}
}

func TestRunVMStateSurvivesErrors(t *testing.T) {
	constants := make([]obj.Object, 0, 256)
	globals := make([]obj.Object, vm.GlobalsSize)
	symbolTable := compiler.NewSymbolTable()
	for i, v := range obj.Builtins {
		symbolTable.DefineBuiltin(i, v.Name)
	}

	var out bytes.Buffer
	updated, err := runVM("42", &out, constants, globals, symbolTable, ".")
	if err != nil {
		t.Fatalf("runVM(42) err = %v, want nil", err)
	}
	if !strings.Contains(out.String(), "42") {
		t.Fatalf("runVM(42) out = %q, want to contain %q", out.String(), "42")
	}
	if updated == nil {
		t.Fatalf("runVM(42) returned nil constants, want usable slice")
	}

	out.Reset()
	afterParseErr, err := runVM("let x = \n", &out, updated, globals, symbolTable, ".")
	if err == nil {
		t.Fatalf("runVM(parse failure) err = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "Parse errors") {
		t.Fatalf("runVM(parse failure) err = %q, want to contain %q", err.Error(), "Parse errors")
	}
	if out.Len() != 0 {
		t.Fatalf("runVM(parse failure) out = %q, want empty", out.String())
	}
	if afterParseErr == nil {
		t.Fatalf("runVM(parse failure) returned nil constants, want usable slice")
	}

	out.Reset()
	afterRuntimeErr, err := runVM(`1 / 0`, &out, afterParseErr, globals, symbolTable, ".")
	if err == nil {
		t.Fatalf("runVM(runtime error) err = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "division by zero") {
		t.Fatalf("runVM(runtime error) err = %q, want to contain %q", err.Error(), "division by zero")
	}
	if out.Len() != 0 {
		t.Fatalf("runVM(runtime error) out = %q, want empty", out.String())
	}
	if afterRuntimeErr == nil {
		t.Fatalf("runVM(runtime error) returned nil constants, want usable slice")
	}

	out.Reset()
	_, err = runVM("42", &out, afterRuntimeErr, globals, symbolTable, ".")
	if err != nil {
		t.Fatalf("runVM(42) after errors err = %v, want nil (state must survive errors)", err)
	}
	if !strings.Contains(out.String(), "42") {
		t.Fatalf("runVM(42) after errors out = %q, want to contain %q", out.String(), "42")
	}
}

func TestForwardReferences(t *testing.T) {
	const src = `let is_even = fn(n) { if (n == 0) { return true; } else { return is_odd(n - 1); } };
let is_odd = fn(n) { if (n == 0) { return false; } else { return is_even(n - 1); } };
is_even(10);`

	var out bytes.Buffer
	if err := Execute(src, &out, "."); err != nil {
		t.Fatalf("Execute(mutual recursion) err = %v, want nil", err)
	}
	if !strings.Contains(out.String(), "true") {
		t.Fatalf("out = %q, want to contain %q", out.String(), "true")
	}
}

func TestNestedIndexAssign(t *testing.T) {
	const src = `let h = {"a": {"b": 0}}; h["a"]["b"] = 5; h["a"]["b"];`

	var out bytes.Buffer
	if err := Execute(src, &out, "."); err != nil {
		t.Fatalf("Execute(nested index assign) err = %v, want nil", err)
	}
	if !strings.Contains(out.String(), "5") {
		t.Fatalf("out = %q, want to contain %q", out.String(), "5")
	}
}

func TestCheck(t *testing.T) {
	if err := Check(`let x = 1 + 2; println(x)`, "."); err != nil {
		t.Errorf("Check(valid) err = %v, want nil", err)
	}
	if err := Check(`import "std/fmt" as fmt; fmt.println("hi")`, "."); err != nil {
		t.Errorf("Check(stdlib import) err = %v, want nil", err)
	}

	err := Check("let x = \n", ".")
	if err == nil {
		t.Fatal("Check(parse error) err = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "Parse errors") {
		t.Errorf("Check(parse error) err = %q, want to contain %q", err.Error(), "Parse errors")
	}
	if !strings.Contains(err.Error(), "1:") {
		t.Errorf("Check(parse error) err = %q, want a line:col position", err.Error())
	}

	err = Check(`undefined_name + 1`, ".")
	if err == nil {
		t.Fatal("Check(compile error) err = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "identifier not found: undefined_name") {
		t.Errorf("Check(compile error) err = %q, want identifier error", err.Error())
	}

	err = Check(`import "no/such/module_xyz" as m; m.f()`, ".")
	if err == nil {
		t.Fatal("Check(missing module) err = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "module not found") {
		t.Errorf("Check(missing module) err = %q, want module-not-found", err.Error())
	}
}

func TestNilReturningStatements(t *testing.T) {
	const src = `let f = fn() { let x = 1; }; f();`

	var out bytes.Buffer
	err := Execute(src, &out, ".")
	if err != nil {
		t.Fatalf("Execute(let-only body) err = %v, want nil", err)
	}
	if out.Len() != 0 {
		t.Fatalf("out = %q, want empty (null results are not printed)", out.String())
	}
}

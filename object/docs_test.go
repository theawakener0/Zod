package object

import (
	"strings"
	"testing"

	zstdlib "github.com/theawakener0/Zod/stdlib"
)

func TestHelpTextCoversPublicBuiltins(t *testing.T) {
	covered := 0
	for _, b := range Builtins {
		if strings.HasPrefix(b.Name, "__") {
			continue
		}
		covered++
		text, ok := HelpText(b.Name)
		if !ok {
			t.Errorf("no help page for builtin %q", b.Name)
			continue
		}
		if !strings.Contains(text, b.Name) {
			t.Errorf("help page for %q does not mention its name:\n%s", b.Name, text)
		}
	}
	if covered == 0 {
		t.Fatal("no public builtins found")
	}
}

func TestHelpTextTopics(t *testing.T) {
	tests := []struct {
		topic   string
		wantSub string
	}{
		{"len", "len(x) -> int"},
		{"for", "for (init; cond; update)"},
		{"integer", "INTEGER"},
		{"int", "int(x) -> int"}, // builtin page wins over the type page
		{"string", "string(x) -> string"},
		{"+", "a + b"},
		{"&&", "short-circuit"},
		{"std/str", "import \"std/str\" as str"},
		{"str", "std/str"},
		{"fmt", "std/fmt"},
		{"LEN", "len(x) -> int"}, // case-insensitive
	}

	for _, tt := range tests {
		text, ok := HelpText(tt.topic)
		if !ok {
			t.Errorf("HelpText(%q) not found", tt.topic)
			continue
		}
		if !strings.Contains(text, tt.wantSub) {
			t.Errorf("HelpText(%q) = %q, want to contain %q", tt.topic, text, tt.wantSub)
		}
	}
}

func TestHelpTextIndex(t *testing.T) {
	text, ok := HelpText("")
	if !ok {
		t.Fatal("HelpText(\"\") not found")
	}
	for _, want := range []string{"Zodox", "CORE FUNCTIONS", "len", "KEYWORDS", "TYPES"} {
		if !strings.Contains(text, want) {
			t.Errorf("index page missing %q:\n%s", want, text)
		}
	}
	for _, mod := range zstdlib.ModuleNames() {
		if !strings.Contains(text, mod) {
			t.Errorf("index page missing stdlib module %q", mod)
		}
	}
}

func TestHelpTextUnknownAndSuggestion(t *testing.T) {
	if _, ok := HelpText("prntln"); ok {
		t.Fatal("HelpText(prntln) found, want not found")
	}
	if got := HelpSuggestion("prntln"); got != "println" {
		t.Errorf("HelpSuggestion(prntln) = %q, want %q", got, "println")
	}
	if got := HelpSuggestion("zzzzqqqq"); got != "" {
		t.Errorf("HelpSuggestion(zzzzqqqq) = %q, want empty", got)
	}
}

func TestHelpTextModulesMatchEmbeddedStdlib(t *testing.T) {
	for _, mod := range zstdlib.ModuleNames() {
		if _, ok := HelpText("std/" + mod); !ok {
			t.Errorf("no help page for embedded stdlib module %q", mod)
		}
	}
}

func TestHelpBuiltin(t *testing.T) {
	textObj := helpFn(&String{Value: "len"})
	s, ok := textObj.(*String)
	if !ok {
		t.Fatalf("help(len) = %T, want *String", textObj)
	}
	if !strings.Contains(s.Value, "len(x) -> int") {
		t.Errorf("help(len) missing signature:\n%s", s.Value)
	}

	// No argument returns the index.
	textObj = helpFn()
	s, ok = textObj.(*String)
	if !ok || !strings.Contains(s.Value, "Zodox") {
		t.Errorf("help() should return the index page, got %T", textObj)
	}

	// Unknown topic yields an inert error value with a suggestion.
	textObj = helpFn(&String{Value: "prntln"})
	errObj, ok := textObj.(*Error)
	if !ok {
		t.Fatalf("help(prntln) = %T, want *Error", textObj)
	}
	if !errObj.Inert {
		t.Error("help(unknown) error should be inert")
	}
	if !strings.Contains(errObj.Message, "println") {
		t.Errorf("help(prntln) message = %q, want suggestion", errObj.Message)
	}

	// Non-string argument is a (fatal) builtin error.
	textObj = helpFn(NewInteger(1))
	if _, ok := textObj.(*Error); !ok {
		t.Fatalf("help(1) = %T, want *Error", textObj)
	} else if textObj.(*Error).Inert {
		t.Error("help(1) error should not be inert")
	}
}

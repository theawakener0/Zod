package object

import (
	"sort"
	"strings"

	zstdlib "github.com/theawakener0/Zod/stdlib"
)

// Zodox is Zod's built-in manual. HelpText resolves a topic (a core
// builtin, keyword, type, operator, or stdlib module) to a formatted
// help page. It backs `zod help`, the REPL's /help command, and the
// help() builtin, so all three always show identical text.
type docEntry struct {
	Topic     string
	Signature string
	Summary   string
	Detail    string
	Example   string
	SeeAlso   string
}

func formatEntry(e docEntry) string {
	var sb strings.Builder
	sb.WriteString(e.Topic)
	sb.WriteString("\n")
	if e.Signature != "" {
		sb.WriteString(e.Signature)
		sb.WriteString("\n")
	}
	sb.WriteString("\n")
	sb.WriteString(e.Summary)
	if e.Detail != "" {
		sb.WriteString("\n\n")
		sb.WriteString(e.Detail)
	}
	if e.Example != "" {
		sb.WriteString("\n\nEXAMPLE\n    ")
		sb.WriteString(e.Example)
	}
	if e.SeeAlso != "" {
		sb.WriteString("\n\nSEE ALSO\n    ")
		sb.WriteString(e.SeeAlso)
	}
	sb.WriteString("\n")
	return sb.String()
}

var docTopics = map[string]docEntry{
	// Core builtins (prelude).
	"len": {
		Topic: "len", Signature: "len(x) -> int",
		Summary: "Length of a string, array, hash, or matrix. For matrices this is the row count; for strings it is the byte length.",
		Example: `len("hello")  -> 5`,
		SeeAlso: "type, make",
	},
	"println": {
		Topic: "println", Signature: "println(...values) -> null",
		Summary: "Prints each argument on its own line.",
		Example: `println("hi", 42)`,
		SeeAlso: "printf, help",
	},
	"printf": {
		Topic: "printf", Signature: `printf(format, ...values) -> null`,
		Summary: "Formatted output using Go-style verbs such as %d, %s, and %f.",
		Example: `printf("%d-%s\n", 42, "x")`,
		SeeAlso: "println",
	},
	"input": {
		Topic: "input", Signature: "input([prompt]) -> string",
		Summary: "Reads one line from standard input. An optional prompt is printed first.",
		Example: `let name = input("Name? ")`,
		SeeAlso: "println",
	},
	"int": {
		Topic: "int", Signature: "int(x) -> int",
		Summary: "Converts a string, float, or bool to an integer. Floats truncate toward zero.",
		Example: `int("42")  -> 42     int(3.9)  -> 3`,
		SeeAlso: "float, string",
	},
	"float": {
		Topic: "float", Signature: "float(x) -> float",
		Summary: "Converts a string, integer, or bool to a float.",
		Example: `float("3.5")  -> 3.5`,
		SeeAlso: "int, string",
	},
	"string": {
		Topic: "string", Signature: "string(x) -> string",
		Summary: "Converts any value to its text form. Errors read Error: message.",
		Example: `string(error("boom"))  -> "Error: boom"`,
		SeeAlso: "type, int, float",
	},
	"type": {
		Topic: "type", Signature: "type(x) -> string",
		Summary: "Returns the type name of a value, such as INTEGER, STRING, ARRAY, HASH, or ERROR.",
		Example: `type([1, 2])  -> "ARRAY"`,
		SeeAlso: "is_error, string",
	},
	"first": {
		Topic: "first", Signature: "first(arr) -> value",
		Summary: "First element of an array, or null when the array is empty.",
		Example: `first([10, 20])  -> 10`,
		SeeAlso: "last, push, pop",
	},
	"last": {
		Topic: "last", Signature: "last(arr) -> value",
		Summary: "Last element of an array, or null when the array is empty.",
		Example: `last([10, 20])  -> 20`,
		SeeAlso: "first, push, pop",
	},
	"push": {
		Topic: "push", Signature: "push(arr, x) -> array",
		Summary: "Returns a new array with x appended. The original array is unchanged.",
		Example: `push([1, 2], 3)  -> [1, 2, 3]`,
		SeeAlso: "pop, first, last",
	},
	"pop": {
		Topic: "pop", Signature: "pop(arr) -> array",
		Summary: "Returns a new array without its last element. An empty array stays empty.",
		Example: `pop([1, 2])  -> [1]`,
		SeeAlso: "push, first, last",
	},
	"insert": {
		Topic: "insert", Signature: "insert(hash, key, value) -> hash",
		Summary: "Returns a new hash with key set to value. The original hash is unchanged.",
		Example: `insert({"a": 1}, "b", 2)  -> {a: 1, b: 2}`,
		SeeAlso: "remove, keys, vals, contains",
	},
	"remove": {
		Topic: "remove", Signature: "remove(hash, key) -> hash",
		Summary: "Returns a new hash without the given key. The original hash is unchanged.",
		Example: `remove({"a": 1, "b": 2}, "a")  -> {b: 2}`,
		SeeAlso: "insert, keys, contains",
	},
	"keys": {
		Topic: "keys", Signature: "keys(hash) -> array",
		Summary: "Array of a hash's keys, in insertion order.",
		Example: `len(keys({"a": 1, "b": 2}))  -> 2`,
		SeeAlso: "vals, insert, contains",
	},
	"vals": {
		Topic: "vals", Signature: "vals(hash) -> array",
		Summary: "Array of a hash's values, in insertion order.",
		Example: `vals({"a": 1, "b": 2})  -> [1, 2]`,
		SeeAlso: "keys, insert, contains",
	},
	"contains": {
		Topic: "contains", Signature: "contains(hash, key) -> bool",
		Summary: "Whether a hash has the given key. The stdlib also has contains in std/str and std/array.",
		Example: `contains({"a": 1}, "a")  -> true`,
		SeeAlso: "keys, insert, remove",
	},
	"random": {
		Topic: "random", Signature: "random([x]) -> number",
		Summary: "Random float in [0, 1). With one argument: a random int (or float) in [0, x).",
		SeeAlso: "std/rand for seeded randomness",
	},
	"matrix": {
		Topic: "matrix", Signature: "matrix(rows, cols, data) -> matrix",
		Summary: "Builds a numeric matrix from a flat array. Index with m[row][col]; len(m) is the row count.",
		Detail:  "Matrices support +, -, * between same-shaped matrices and scalar arithmetic with numbers. See also std/matrix for determinants and inverses.",
		Example: `matrix(2, 2, [1, 2, 3, 4])[0][1]  -> 2`,
		SeeAlso: "make, std/matrix",
	},
	"make": {
		Topic: "make", Signature: "make(size[, fill]) -> array",
		Summary: "New array with size elements, each equal to fill (null by default).",
		Example: `make(3, 0)  -> [0, 0, 0]`,
		SeeAlso: "len, push",
	},
	"color": {
		Topic: "color", Signature: "color(name, text) -> string",
		Summary: "Wraps text in an ANSI color: RED, GREEN, YELLOW, BLUE, MAGENTA, or CYAN.",
		Example: `println(color("RED", "hi"))`,
		SeeAlso: "println, std/term",
	},
	"sleep": {
		Topic: "sleep", Signature: "sleep(ms) -> null",
		Summary: "Pauses execution for the given number of milliseconds.",
		Example: `sleep(100)`,
		SeeAlso: "std/time",
	},
	"exp": {
		Topic: "exp", Signature: "exp(x) -> float",
		Summary: "e raised to the power x.",
		Example: `exp(0)  -> 1.0`,
		SeeAlso: "pi, std/math",
	},
	"pi": {
		Topic: "pi", Signature: "pi() -> float",
		Summary: "The constant pi (3.14159...).",
		Example: `pi()  -> 3.141592653589793`,
		SeeAlso: "exp, std/math",
	},
	"error": {
		Topic: "error", Signature: "error(message) -> ERROR",
		Summary: "Creates an inert error value. It can be bound, stored, returned, and printed without aborting the program.",
		Detail:  "Runtime failures (like 1/0 or int(\"abc\")) are different: they abort execution unless caught with try(). Check values with is_error(), and test one with type(x) == \"ERROR\".",
		Example: `let e = error("boom"); is_error(e)  -> true`,
		SeeAlso: "is_error, try, type",
	},
	"is_error": {
		Topic: "is_error", Signature: "is_error(x) -> bool",
		Summary: "Whether a value is an error value.",
		Example: `is_error(42)  -> false`,
		SeeAlso: "error, type",
	},
	"help": {
		Topic: "help", Signature: "help([topic]) -> string",
		Summary: "Returns this manual's page for a topic: a core function, keyword, type, operator, or stdlib module. With no topic it returns the index.",
		Detail:  "The same pages are available as `zod help <topic>` on the command line and `/help <topic>` in the REPL.",
		Example: `println(help("len"))`,
		SeeAlso: "println",
	},
	"try": {
		Topic: "try", Signature: "try(expr) -> [ok, value]",
		Summary: "Evaluates expr and always returns a two-element array: [true, result] on success, [false, \"message\"] when a runtime failure occurs inside.",
		Detail:  "try() is a special form, not a function, and takes exactly one argument. It also captures inert error values: try(error(\"x\")) returns [false, \"x\"].",
		Example: "let r = try(1 / 0); r[0]  -> false",
		SeeAlso: "error, is_error, type",
	},

	// Keywords.
	"let": {
		Topic: "let", Signature: "let name = expr",
		Summary: "Declares a new variable in the current scope.",
		Detail:  "The name is in scope from the declaration to the end of its block, and may shadow an outer name inside a nested block. Later assignments use =, :=, or compound forms such as +=.",
		Example: "let x = 5",
		SeeAlso: "pub, fn",
	},
	"fn": {
		Topic: "fn", Signature: "fn(param, ...) { body }",
		Summary: "Creates a function value. Functions are first-class: they can be stored, passed, and returned.",
		Detail:  "Functions capture variables from their surroundings (closures). The body's last value is returned implicitly; use return to return earlier.",
		Example: "let add = fn(a, b) { a + b }",
		SeeAlso: "let, return",
	},
	"if": {
		Topic: "if", Signature: "if (cond) { ... } elseif (cond) { ... } else { ... }",
		Summary: "Runs a branch based on a condition. The condition is truthy unless it is false or null.",
		Example: "if (x > 10) { println(\"big\") } else { println(\"small\") }",
		SeeAlso: "for, loop",
	},
	"elseif": {
		Topic: "elseif", Signature: "} elseif (cond) { ... }",
		Summary: "An additional branch in an if chain. `else if` written as two words works too.",
		SeeAlso: "if",
	},
	"else": {
		Topic: "else", Signature: "} else { ... }",
		Summary: "The fallback branch of an if chain, taken when no condition matched.",
		SeeAlso: "if, elseif",
	},
	"for": {
		Topic: "for", Signature: "for (init; cond; update) { body }  |  for (cond) { body }",
		Summary: "Repeats a block: either a C-style loop with init/condition/update, or a while-style loop with only a condition.",
		Detail:  "Any of the three C-style parts may be omitted. Use break to leave early and continue for the next iteration.",
		Example: "for (let i = 0; i < 3; i++) { println(i) }",
		SeeAlso: "loop, break, continue, if",
	},
	"loop": {
		Topic: "loop", Signature: "loop { body }",
		Summary: "Repeats a block forever. Use break to leave it.",
		Example: "loop { if (done) { break } }",
		SeeAlso: "for, break, continue",
	},
	"break": {
		Topic: "break", Signature: "break",
		Summary: "Exits the innermost enclosing loop immediately.",
		SeeAlso: "continue, for, loop",
	},
	"continue": {
		Topic: "continue", Signature: "continue",
		Summary: "Skips to the next iteration of the innermost enclosing loop.",
		SeeAlso: "break, for, loop",
	},
	"return": {
		Topic: "return", Signature: "return expr",
		Summary: "Returns a value from the enclosing function immediately.",
		SeeAlso: "fn",
	},
	"true": {
		Topic: "true", Signature: "true / false",
		Summary: "The two boolean values. Only false and null are falsy; everything else (including 0 and empty strings) is truthy.",
		Example: "if (0) { println(\"0 is truthy\") }",
		SeeAlso: "if",
	},
	"false": {
		Topic: "false", Signature: "true / false",
		Summary: "The two boolean values. Only false and null are falsy; everything else (including 0 and empty strings) is truthy.",
		Example: "if (false) { println(\"never\") }",
		SeeAlso: "if",
	},
	"null": {
		Topic: "null", Signature: "null",
		Summary: "The absence of a value. Missing hash keys and empty-array first()/last() produce null. null is falsy.",
		Example: "let h = {}; h[\"missing\"]  -> null",
		SeeAlso: "if, type",
	},
	"import": {
		Topic: "import", Signature: `import "path" as name   |   from "path" import name, ...`,
		Summary: "Loads another Zod file as a module so its public bindings can be used.",
		Detail:  "Bindings are private unless declared with pub. Import paths starting with std/ resolve to the standard library. Calling a module's function looks like name.fn(...).",
		Example: "import \"std/fmt\" as fmt",
		SeeAlso: "from, pub",
	},
	"from": {
		Topic: "from", Signature: `from "path" import *   |   from "path" import name, ...`,
		Summary: "Imports selected public bindings directly, or all of them with *.",
		Example: "from \"std/fmt\" import println",
		SeeAlso: "import, pub",
	},
	"pub": {
		Topic: "pub", Signature: "pub let name = expr   |   pub name := expr",
		Summary: "Marks a top-level binding as exported from its module. Without pub, other files cannot import it.",
		Example: "pub greet = fn(name) { \"hello, \" + name }",
		SeeAlso: "import, from, let",
	},

	// Types (topic is the name users type; type(x) returns the uppercase form).
	"int-type": {
		Topic: "integer", Signature: "42, -7, 0x10",
		Summary: "A 64-bit signed integer. type(x) returns \"INTEGER\". Division of two integers truncates.",
		Example: "7 / 2  -> 3",
		SeeAlso: "float, type",
	},
	"float-type": {
		Topic: "float", Signature: "3.14, -0.5, 20.0",
		Summary: "A 64-bit floating-point number. type(x) returns \"FLOAT\".",
		Example: "7.0 / 2  -> 3.5",
		SeeAlso: "int, type",
	},
	"bool-type": {
		Topic: "bool", Signature: "true, false",
		Summary: "A boolean value. type(x) returns \"BOOLEAN\". Only false and null are falsy.",
		SeeAlso: "true, false, if",
	},
	"string-type": {
		Topic: "string", Signature: `"Hello, World!"`,
		Summary: "Text in double quotes, with escapes like \\n and \\t. type(x) returns \"STRING\". len() counts bytes.",
		Detail:  "Strings are concatenated with +. See std/str for split, join, trim, upper, and more.",
		Example: `"a" + "b"  -> "ab"`,
		SeeAlso: "len, std/str",
	},
	"array-type": {
		Topic: "array", Signature: "[1, 2, 3]",
		Summary: "An ordered list of values. type(x) returns \"ARRAY\". Index with a[0]; out-of-range reads give null.",
		Detail:  "Core helpers push/pop return new arrays; index assignment a[0] = 9 mutates in place. See std/array for map, filter, sort, and more.",
		Example: "let a = [10, 20]; a[1]  -> 20",
		SeeAlso: "hash, std/array",
	},
	"hash-type": {
		Topic: "hash", Signature: `{"name": "Zod"}`,
		Summary: "A key/value map with string, integer, float, bool, or bytes keys. type(x) returns \"HASH\". Reading a missing key gives null.",
		Detail:  "Keys keep insertion order. h[\"k\"] = v mutates in place; insert() returns a new hash. See std/hash for merge, keys, and more.",
		Example: "let h = {\"a\": 1}; h[\"a\"]  -> 1",
		SeeAlso: "array, std/hash",
	},
	"bytes-type": {
		Topic: "bytes", Signature: "bytes values come from std/bytes",
		Summary: "Raw bytes, for binary data. type(x) returns \"BYTES\". See std/bytes for conversion to and from strings.",
		SeeAlso: "string, std/bytes",
	},
	"null-type": {
		Topic: "null", Signature: "null",
		Summary: "The absence of a value. type(x) returns \"NULL\".",
		SeeAlso: "null",
	},
	"error-type": {
		Topic: "error value", Signature: `error("message")`,
		Summary: "An inert error value created by error(). type(x) returns \"ERROR\"; string(x) reads Error: message.",
		SeeAlso: "error, is_error, try",
	},
	"matrix-type": {
		Topic: "matrix", Signature: "matrix(2, 2, [1, 2, 3, 4])",
		Summary: "A numeric grid. type(x) returns \"MATRIX\". Index as m[row][col]. See std/matrix for determinants and inverses.",
		SeeAlso: "matrix, std/matrix",
	},
	"function-type": {
		Topic: "function", Signature: "fn(x) { x }",
		Summary: "A callable value, including closures. type(x) returns \"CLOSURE\" for user functions and \"BUILTIN\" for built-ins.",
		SeeAlso: "fn, type",
	},

	// Operators.
	"+": {
		Topic: "+", Signature: "a + b",
		Summary: "Addition for numbers, concatenation for strings, element-wise addition for matrices.",
		SeeAlso: "-, *, /, %",
	},
	"-": {
		Topic: "-", Signature: "a - b, -a",
		Summary: "Subtraction, or negation as a prefix operator.",
		SeeAlso: "+, *, /",
	},
	"*": {
		Topic: "*", Signature: "a * b",
		Summary: "Multiplication for numbers; matrix multiplication when both operands are matrices.",
		SeeAlso: "+, -, /",
	},
	"/": {
		Topic: "/", Signature: "a / b",
		Summary: "Division. Two integers divide with truncation; use a float on either side for a fractional result. Division by zero is a runtime error.",
		Example: "7.0 / 2  -> 3.5",
		SeeAlso: "%, try",
	},
	"%": {
		Topic: "%", Signature: "a % b",
		Summary: "Remainder after division. Modulo by zero is a runtime error.",
		Example: "7 % 3  -> 1",
		SeeAlso: "/, try",
	},
	"==": {
		Topic: "==", Signature: "a == b, a != b",
		Summary: "Equality comparison. Numbers compare across int/float (1 == 1.0 is true); arrays and hashes compare by identity, not by contents.",
		SeeAlso: "<, >, &&, ||",
	},
	"!=": {
		Topic: "!=", Signature: "a != b",
		Summary: "Not-equal comparison. See ==.",
		SeeAlso: "==",
	},
	"<": {
		Topic: "<", Signature: "a < b, a <= b, a > b, a >= b",
		Summary: "Ordering comparisons for numbers and strings.",
		SeeAlso: "==, &&, ||",
	},
	">": {
		Topic: ">", Signature: "a < b, a <= b, a > b, a >= b",
		Summary: "Ordering comparisons for numbers and strings.",
		SeeAlso: "==, &&, ||",
	},
	"<=": {
		Topic: "<=", Signature: "a < b, a <= b, a > b, a >= b",
		Summary: "Ordering comparisons for numbers and strings.",
		SeeAlso: "==",
	},
	">=": {
		Topic: ">=", Signature: "a < b, a <= b, a > b, a >= b",
		Summary: "Ordering comparisons for numbers and strings.",
		SeeAlso: "==",
	},
	"&&": {
		Topic: "&&", Signature: "a && b",
		Summary: "Logical AND with short-circuiting: the right side runs only when the left is truthy.",
		SeeAlso: "||, !",
	},
	"||": {
		Topic: "||", Signature: "a || b",
		Summary: "Logical OR with short-circuiting: the right side runs only when the left is falsy.",
		SeeAlso: "&&, !",
	},
	"!": {
		Topic: "!", Signature: "!a",
		Summary: "Logical negation. Only false and null are falsy, so !0 and !\"\" are both false.",
		Example: "!true  -> false",
		SeeAlso: "&&, ||",
	},
	"++": {
		Topic: "++", Signature: "++x, x++, --x, x--",
		Summary: "Increment/decrement a numeric variable by 1, before (prefix) or after (postfix) evaluating it.",
		SeeAlso: "+=",
	},
	"--": {
		Topic: "--", Signature: "++x, x++, --x, x--",
		Summary: "Increment/decrement a numeric variable by 1, before (prefix) or after (postfix) evaluating it.",
		SeeAlso: "++",
	},
	":=": {
		Topic: ":=", Signature: "x := expr",
		Summary: "Assigns expr to x, declaring x in the current scope if it does not exist there yet.",
		Detail:  "let declares without assigning from an outer scope; = assigns to an existing variable; +=, -=, *=, /=, %= combine assignment with arithmetic.",
		Example: "x := 5",
		SeeAlso: "let, pub",
	},
	"+=": {
		Topic: "+=", Signature: "x += expr  (also -=, *=, /=, %=)",
		Summary: "Compound assignment: x += expr means x = x + expr. Works on variables and index targets like a[0] and h[\"k\"] too.",
		SeeAlso: ":=",
	},
}

// typeTopics maps user-facing type names to their doc entries.
var typeTopics = map[string]string{
	"int": "int-type", "integer": "int-type",
	"float": "float-type",
	"bool":  "bool-type", "boolean": "bool-type",
	"string":   "string-type",
	"array":    "array-type",
	"hash":     "hash-type",
	"bytes":    "bytes-type",
	"null":     "null-type",
	"error":    "error-type",
	"matrix":   "matrix-type",
	"function": "function-type",
}

// moduleDescriptions gives each stdlib module a one-line purpose. The set
// of modules itself comes from the embedded stdlib (see
// stdlib.ModuleNames), so these pages cannot drift from what ships.
var moduleDescriptions = map[string]string{
	"anim":    "Animation helpers for terminal programs.",
	"array":   "Functional array tools: map, filter, find, sort, slice, range, zip.",
	"bytes":   "Raw byte manipulation: convert, slice, concatenate, measure.",
	"canvas":  "A double-buffered drawing surface for terminal output.",
	"color":   "ANSI colors and styles for text.",
	"crypto":  "Hashes and identifiers: sha256, uuid, random hex.",
	"fmt":     "Printing formatted text: print, println, eprint, printf, sprintf.",
	"fs":      "Files and directories: read, write, append, list, stat, mkdir.",
	"hash":    "Hash maps: get, set, delete, keys, values, merge.",
	"http":    "HTTP requests: get, post, headers, timeouts, and streaming responses.",
	"io":      "Input/output helpers beyond plain println.",
	"iter":    "Iteration combinators: reduce, chain, take, drop.",
	"json":    "Parse and stringify JSON values.",
	"log":     "Small leveled logging helpers.",
	"math":    "Constants (pi, e, tau) and functions: abs, floor, sqrt, pow, sin, cos.",
	"matrix":  "Matrix operations: identity, zeros, transpose, determinant, inverse.",
	"os":      "Operating system access: args, environment variables, cwd, exit.",
	"path":    "Path joining and inspection.",
	"process": "Running external commands and capturing their output.",
	"rand":    "Seeded randomness: floats, ints, choices, shuffles.",
	"sort":    "Sorting helpers.",
	"str":     "String tools: split, join, trim, upper, lower, replace, slice.",
	"term":    "Terminal control: raw mode, size, colors, key input, alternate screen.",
	"test":    "Tiny assertions for test scripts: assert, assert_eq, assert_true.",
	"time":    "Time: sleep, current time in milliseconds and seconds.",
	"vec":     "2D/3D vector math for graphics and games.",
}

func modulePage(name string) string {
	desc := moduleDescriptions[name]
	if desc == "" {
		desc = "A standard library module."
	}
	return "std/" + name + "\n\n" + desc + "\n\nImport it with: import \"std/" + name + "\" as " + name + "\nFunction-level pages for stdlib modules are not available yet; try zod help for core functions and keywords.\n"
}

func helpIndex() string {
	var sb strings.Builder
	sb.WriteString("Zodox - Zod's built-in manual\n")
	sb.WriteString("Type `zod help <topic>`, `/help <topic>` in the REPL, or help(\"<topic>\") in code.\n\n")

	sb.WriteString("START HERE\n    let, fn, if, for, loop, return\n\n")

	sb.WriteString("CORE FUNCTIONS\n")
	names := make([]string, 0)
	for _, b := range Builtins {
		if !strings.HasPrefix(b.Name, "__") {
			names = append(names, b.Name)
		}
	}
	sort.Strings(names)
	writeWrapped(&sb, names)
	sb.WriteString("\n\nKEYWORDS\n")
	writeWrapped(&sb, []string{"let", "fn", "if", "elseif", "else", "for", "loop", "break", "continue", "return", "true", "false", "null", "import", "from", "pub", "try"})
	sb.WriteString("\n\nTYPES\n")
	writeWrapped(&sb, []string{"int", "float", "bool", "string", "array", "hash", "bytes", "null", "error", "matrix", "function"})
	sb.WriteString("\n\nSTDLIB MODULES (import \"std/<name>\")\n")
	writeWrapped(&sb, zstdlib.ModuleNames())
	sb.WriteString("\n")
	return sb.String()
}

func writeWrapped(sb *strings.Builder, words []string) {
	line := "    "
	for _, w := range words {
		if len(line)+len(w)+1 > 76 && line != "    " {
			sb.WriteString(line)
			sb.WriteString("\n")
			line = "    "
		}
		line += w + " "
	}
	sb.WriteString(strings.TrimRight(line, " "))
}

// helpFn implements the help() builtin. Registered in init (rather than
// in the Builtins literal) to avoid an initialization cycle: HelpText
// reads Builtins for the index page.
func helpFn(args ...Object) Object {
	if len(args) > 1 {
		return newError("wrong number of arguments. got=%d, want=0 or 1", len(args))
	}
	topic := ""
	if len(args) == 1 {
		s, ok := args[0].(*String)
		if !ok {
			return newError("argument to `help` must be STRING. got=%s", args[0].Type())
		}
		topic = s.Value
	}
	if text, ok := HelpText(topic); ok {
		return &String{Value: text}
	}
	msg := "no documentation for \"" + topic + "\""
	if suggestion := HelpSuggestion(topic); suggestion != "" {
		msg += ". did you mean \"" + suggestion + "\"?"
	}
	return &Error{Message: msg, Inert: true}
}

func init() {
	Builtins = append(Builtins, struct {
		Name    string
		Builtin *Builtin
	}{Name: "help", Builtin: &Builtin{Fn: helpFn}})
}

// HelpText returns the Zodox page for topic. An empty topic returns the
// index page. The second result is false when no page exists; use
// HelpSuggestion for a "did you mean" candidate.
func HelpText(topic string) (string, bool) {
	topic = strings.TrimSpace(topic)
	if topic == "" {
		return helpIndex(), true
	}
	lower := strings.ToLower(topic)

	if entry, ok := docTopics[lower]; ok {
		return formatEntry(entry), true
	}
	if key, ok := typeTopics[lower]; ok {
		return formatEntry(docTopics[key]), true
	}
	mod := strings.TrimPrefix(lower, "std/")
	if _, ok := moduleDescriptions[mod]; ok {
		// Confirm the module actually ships in the embedded stdlib.
		for _, m := range zstdlib.ModuleNames() {
			if m == mod {
				return modulePage(mod), true
			}
		}
	}
	return "", false
}

// HelpSuggestion returns the closest known topic to the given input, or
// "" when nothing is close enough to suggest.
func HelpSuggestion(topic string) string {
	topic = strings.ToLower(strings.TrimSpace(topic))
	if topic == "" {
		return ""
	}
	candidates := make([]string, 0, len(docTopics)+len(typeTopics)+len(moduleDescriptions))
	for k := range docTopics {
		candidates = append(candidates, k)
	}
	for k := range typeTopics {
		candidates = append(candidates, k)
	}
	for k := range moduleDescriptions {
		candidates = append(candidates, k, "std/"+k)
	}
	sort.Strings(candidates)

	best := ""
	bestDist := 3 // suggest only within edit distance 2
	for _, c := range candidates {
		if d := levenshtein(topic, c); d < bestDist {
			best, bestDist = c, d
		}
	}
	return best
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min3(cur[j-1]+1, prev[j]+1, prev[j-1]+cost)
		}
		copy(prev, cur)
	}
	return prev[len(rb)]
}

func min3(a, b, c int) int {
	m := a
	if b < m {
		m = b
	}
	if c < m {
		m = c
	}
	return m
}

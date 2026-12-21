package lexer

import (
	"testing"
	tk "github.com/theawakener0/Zod/token"
)

func TestNextToken(t *testing.T) {
	input := `let five = 5;
	let ten = 10;

	let add = fn(x, y) {
		x+y;
	};

	FiveAndTen := 10 + 5 * 1;

	loop {FiveAndTen -= 1;}

	if (five >= ten) {
		for (;;) {
			FiveAndTen += 1/1;
		}
	} else {
		end := add(FiveAndTen, ten) / 2; 
	}


	let result = add(five, ten);
	"foobar"
	"foo bar"
	[1, 2];
	{"foo": "bar"}
	20.0
	`

	tests := []tk.Token {
		{tk.LET, "let", tk.Pos{}},
		{tk.IDENT, "five", tk.Pos{}},
		{tk.ASSIGN, "=", tk.Pos{}},
		{tk.INT, "5", tk.Pos{}},
		{tk.SEMICOLON, ";", tk.Pos{}},
		{tk.LET, "let", tk.Pos{}},
		{tk.IDENT, "ten", tk.Pos{}},
		{tk.ASSIGN, "=", tk.Pos{}},
		{tk.INT, "10", tk.Pos{}},
		{tk.SEMICOLON, ";", tk.Pos{}},
		{tk.LET, "let", tk.Pos{}},
		{tk.IDENT, "add", tk.Pos{}},
		{tk.ASSIGN, "=", tk.Pos{}},
		{tk.FUNCTION, "fn", tk.Pos{}},
		{tk.LPAREN, "(", tk.Pos{}},
		{tk.IDENT, "x", tk.Pos{}},
		{tk.COMMA, ",", tk.Pos{}},
		{tk.IDENT, "y", tk.Pos{}},
		{tk.RPAREN, ")", tk.Pos{}},
		{tk.LBRACE, "{", tk.Pos{}},
		{tk.IDENT, "x", tk.Pos{}},
		{tk.PLUS, "+", tk.Pos{}},
		{tk.IDENT, "y", tk.Pos{}},
		{tk.SEMICOLON, ";", tk.Pos{}},
		{tk.RBRACE, "}", tk.Pos{}},
		{tk.SEMICOLON, ";", tk.Pos{}},
		{tk.IDENT, "FiveAndTen", tk.Pos{}},
		{tk.ASSIGNCHAR, ":=", tk.Pos{}},
		{tk.INT, "10", tk.Pos{}},
		{tk.PLUS, "+", tk.Pos{}},
		{tk.INT, "5", tk.Pos{}},
		{tk.ASTERISK, "*", tk.Pos{}},
		{tk.INT, "1", tk.Pos{}},
		{tk.SEMICOLON, ";", tk.Pos{}},
		{tk.LOOP, "loop", tk.Pos{}},
		{tk.LBRACE, "{", tk.Pos{}},
		{tk.IDENT, "FiveAndTen", tk.Pos{}},
		{tk.DECDASSIGN, "-=", tk.Pos{}},
		{tk.INT, "1", tk.Pos{}},
		{tk.SEMICOLON, ";", tk.Pos{}},
		{tk.RBRACE, "}", tk.Pos{}},
		{tk.SEMICOLON, "\n", tk.Pos{}},
		{tk.IF, "if", tk.Pos{}},
		{tk.LPAREN, "(", tk.Pos{}},
		{tk.IDENT, "five", tk.Pos{}},
		{tk.GTEQ, ">=", tk.Pos{}},
		{tk.IDENT, "ten", tk.Pos{}},
		{tk.RPAREN, ")", tk.Pos{}},
		{tk.LBRACE, "{", tk.Pos{}},
		{tk.FOR, "for", tk.Pos{}},
		{tk.LPAREN, "(", tk.Pos{}},
		{tk.SEMICOLON, ";", tk.Pos{}},
		{tk.SEMICOLON, ";", tk.Pos{}},
		{tk.RPAREN, ")", tk.Pos{}},
		{tk.LBRACE, "{", tk.Pos{}},
		{tk.IDENT, "FiveAndTen", tk.Pos{}},
		{tk.INCASSIGN, "+=", tk.Pos{}},
		{tk.INT, "1", tk.Pos{}},
		{tk.SLASH, "/", tk.Pos{}},
		{tk.INT, "1", tk.Pos{}},
		{tk.SEMICOLON, ";", tk.Pos{}},
		{tk.RBRACE, "}", tk.Pos{}},
		{tk.SEMICOLON, "\n", tk.Pos{}},
		{tk.RBRACE, "}", tk.Pos{}},
		{tk.ELSE, "else", tk.Pos{}},
		{tk.LBRACE, "{", tk.Pos{}},
		{tk.IDENT, "end", tk.Pos{}},
		{tk.ASSIGNCHAR, ":=", tk.Pos{}},
		{tk.IDENT, "add", tk.Pos{}},
		{tk.LPAREN, "(", tk.Pos{}},
		{tk.IDENT, "FiveAndTen", tk.Pos{}},
		{tk.COMMA, ",", tk.Pos{}},
		{tk.IDENT, "ten", tk.Pos{}},
		{tk.RPAREN, ")", tk.Pos{}},
		{tk.SLASH, "/", tk.Pos{}},
		{tk.INT, "2", tk.Pos{}},
		{tk.SEMICOLON, ";", tk.Pos{}},
		{tk.RBRACE, "}", tk.Pos{}},
		{tk.SEMICOLON, "\n", tk.Pos{}},
		{tk.LET, "let", tk.Pos{}},
		{tk.IDENT, "result", tk.Pos{}},
		{tk.ASSIGN, "=", tk.Pos{}},
		{tk.IDENT, "add", tk.Pos{}},
		{tk.LPAREN, "(", tk.Pos{}},
		{tk.IDENT, "five", tk.Pos{}},
		{tk.COMMA, ",", tk.Pos{}},
		{tk.IDENT, "ten", tk.Pos{}},
		{tk.RPAREN, ")", tk.Pos{}},
		{tk.SEMICOLON, ";", tk.Pos{}},
		{tk.STRING, "foobar", tk.Pos{}},
		{tk.SEMICOLON, "\n", tk.Pos{}},
		{tk.STRING, "foo bar", tk.Pos{}},
		{tk.SEMICOLON, "\n", tk.Pos{}},
		{tk.LBRACKET, "[", tk.Pos{}},
		{tk.INT, "1", tk.Pos{}},
		{tk.COMMA, ",", tk.Pos{}},
		{tk.INT, "2", tk.Pos{}},
		{tk.RBRACKET, "]", tk.Pos{}},
		{tk.SEMICOLON, ";", tk.Pos{}},
		{tk.LBRACE, "{", tk.Pos{}},
		{tk.STRING, "foo", tk.Pos{}},
		{tk.COLOMN, ":", tk.Pos{}},
		{tk.STRING, "bar", tk.Pos{}},
		{tk.RBRACE, "}", tk.Pos{}},
		{tk.SEMICOLON, "\n", tk.Pos{}},
		{tk.FLOAT, "20.0", tk.Pos{}},
		{tk.SEMICOLON, "\n", tk.Pos{}},
		{tk.EOF, "", tk.Pos{}},
	}

	l := New(input)

	for i, tt := range tests {
		tok := l.NextToken()

		if tok.Type != tt.Type {
			t.Fatalf("test[%d] - tokentype wrong. expected=%q, got=%q", i, tt.Type, tok.Type)
		}

		if tok.Literal != tt.Literal {
			t.Fatalf("test[%d] - literal wrong. expected=%q, got=%q", i, tt.Literal, tok.Literal)
		}
	}
}

func TestFloatTokens(t *testing.T) {
	input := "20.0; 3.14; 20.; .5; 5;"

	tests := []tk.Token{
		{tk.FLOAT, "20.0", tk.Pos{}},
		{tk.SEMICOLON, ";", tk.Pos{}},
		{tk.FLOAT, "3.14", tk.Pos{}},
		{tk.SEMICOLON, ";", tk.Pos{}},
		{tk.FLOAT, "20.", tk.Pos{}},
		{tk.SEMICOLON, ";", tk.Pos{}},
		{tk.FLOAT, ".5", tk.Pos{}},
		{tk.SEMICOLON, ";", tk.Pos{}},
		{tk.INT, "5", tk.Pos{}},
		{tk.SEMICOLON, ";", tk.Pos{}},
		{tk.EOF, "", tk.Pos{}},
	}

	l := New(input)

	for i, tt := range tests {
		tok := l.NextToken()

		if tok.Type != tt.Type {
			t.Fatalf("test[%d] - tokentype wrong. expected=%q, got=%q", i, tt.Type, tok.Type)
		}

		if tok.Literal != tt.Literal {
			t.Fatalf("test[%d] - literal wrong. expected=%q, got=%q", i, tt.Literal, tok.Literal)
		}
	}
}

func TestStringEscapes(t *testing.T) {
	input := `"hello\nworld\t\"quoted\"\\done"`

	l := New(input)
	tok := l.NextToken()

	if tok.Type != tk.STRING {
		t.Fatalf("expected STRING token, got %q", tok.Type)
	}
	if tok.Literal != "hello\nworld\t\"quoted\"\\done" {
		t.Fatalf("literal wrong. expected=%q, got=%q", "hello\nworld\t\"quoted\"\\done", tok.Literal)
	}
}

func TestHexEscapes(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"ansi", `"\x1b[0;34m%s\x1b[0m"`, "\x1b[0;34m%s\x1b[0m"},
		{"uppercase", `"\x41\x42"`, "AB"},
		{"invalid", `"\xZZ"`, `\xZZ`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := New(tt.input)
			tok := l.NextToken()

			if tok.Type != tk.STRING {
				t.Fatalf("expected STRING token, got %q", tok.Type)
			}
			if tok.Literal != tt.want {
				t.Fatalf("literal wrong. expected=%q, got=%q", tt.want, tok.Literal)
			}
		})
	}
}

func TestComments(t *testing.T) {
	input := `5; // line comment
	// full line comment
	let x = 5; /* block */ x;
	/* multi
	line */ 7;
	x = 10 / 2; // trailing
	/* unterminated
	`

	tests := []tk.Token{
		{Type: tk.INT, Literal: "5"},
		{Type: tk.SEMICOLON, Literal: ";"},
		{Type: tk.LET, Literal: "let"},
		{Type: tk.IDENT, Literal: "x"},
		{Type: tk.ASSIGN, Literal: "="},
		{Type: tk.INT, Literal: "5"},
		{Type: tk.SEMICOLON, Literal: ";"},
		{Type: tk.IDENT, Literal: "x"},
		{Type: tk.SEMICOLON, Literal: ";"},
		{Type: tk.INT, Literal: "7"},
		{Type: tk.SEMICOLON, Literal: ";"},
		{Type: tk.IDENT, Literal: "x"},
		{Type: tk.ASSIGN, Literal: "="},
		{Type: tk.INT, Literal: "10"},
		{Type: tk.SLASH, Literal: "/"},
		{Type: tk.INT, Literal: "2"},
		{Type: tk.SEMICOLON, Literal: ";"},
		{Type: tk.EOF, Literal: ""},
	}

	l := New(input)

	for i, tt := range tests {
		tok := l.NextToken()

		if tok.Type != tt.Type {
			t.Fatalf("test[%d] - tokentype wrong. expected=%q, got=%q", i, tt.Type, tok.Type)
		}

		if tok.Literal != tt.Literal {
			t.Fatalf("test[%d] - literal wrong. expected=%q, got=%q", i, tt.Literal, tok.Literal)
		}
	}
}

func TestNewKeywords(t *testing.T) {
	input := "break; continue; null"

	tests := []tk.Token{
		{Type: tk.BREAK, Literal: "break"},
		{Type: tk.SEMICOLON, Literal: ";"},
		{Type: tk.CONTINUE, Literal: "continue"},
		{Type: tk.SEMICOLON, Literal: ";"},
		{Type: tk.NULL, Literal: "null"},
		{Type: tk.EOF, Literal: ""},
	}

	l := New(input)

	for i, tt := range tests {
		tok := l.NextToken()

		if tok.Type != tt.Type {
			t.Fatalf("test[%d] - tokentype wrong. expected=%q, got=%q", i, tt.Type, tok.Type)
		}

		if tok.Literal != tt.Literal {
			t.Fatalf("test[%d] - literal wrong. expected=%q, got=%q", i, tt.Literal, tok.Literal)
		}
	}
}

func TestNewlineSemicolonInsertion(t *testing.T) {
	input := `let a = 5
let b = 6
println(a)
x := 1 +
	2
y := [1,
	2]
if (a > 5)
{
	z := "s" + "t"
}
`

	tests := []tk.Token{
		{tk.LET, "let", tk.Pos{}},
		{tk.IDENT, "a", tk.Pos{}},
		{tk.ASSIGN, "=", tk.Pos{}},
		{tk.INT, "5", tk.Pos{}},
		{tk.SEMICOLON, "\n", tk.Pos{}},
		{tk.LET, "let", tk.Pos{}},
		{tk.IDENT, "b", tk.Pos{}},
		{tk.ASSIGN, "=", tk.Pos{}},
		{tk.INT, "6", tk.Pos{}},
		{tk.SEMICOLON, "\n", tk.Pos{}},
		{tk.IDENT, "println", tk.Pos{}},
		{tk.LPAREN, "(", tk.Pos{}},
		{tk.IDENT, "a", tk.Pos{}},
		{tk.RPAREN, ")", tk.Pos{}},
		{tk.SEMICOLON, "\n", tk.Pos{}},
		{tk.IDENT, "x", tk.Pos{}},
		{tk.ASSIGNCHAR, ":=", tk.Pos{}},
		{tk.INT, "1", tk.Pos{}},
		{tk.PLUS, "+", tk.Pos{}},
		{tk.INT, "2", tk.Pos{}},
		{tk.SEMICOLON, "\n", tk.Pos{}},
		{tk.IDENT, "y", tk.Pos{}},
		{tk.ASSIGNCHAR, ":=", tk.Pos{}},
		{tk.LBRACKET, "[", tk.Pos{}},
		{tk.INT, "1", tk.Pos{}},
		{tk.COMMA, ",", tk.Pos{}},
		{tk.INT, "2", tk.Pos{}},
		{tk.RBRACKET, "]", tk.Pos{}},
		{tk.SEMICOLON, "\n", tk.Pos{}},
		{tk.IF, "if", tk.Pos{}},
		{tk.LPAREN, "(", tk.Pos{}},
		{tk.IDENT, "a", tk.Pos{}},
		{tk.GT, ">", tk.Pos{}},
		{tk.INT, "5", tk.Pos{}},
		{tk.RPAREN, ")", tk.Pos{}},
		{tk.SEMICOLON, "\n", tk.Pos{}},
		{tk.LBRACE, "{", tk.Pos{}},
		{tk.IDENT, "z", tk.Pos{}},
		{tk.ASSIGNCHAR, ":=", tk.Pos{}},
		{tk.STRING, "s", tk.Pos{}},
		{tk.PLUS, "+", tk.Pos{}},
		{tk.STRING, "t", tk.Pos{}},
		{tk.SEMICOLON, "\n", tk.Pos{}},
		{tk.RBRACE, "}", tk.Pos{}},
		{tk.SEMICOLON, "\n", tk.Pos{}},
		{tk.EOF, "", tk.Pos{}},
	}

	l := New(input)

	for i, tt := range tests {
		tok := l.NextToken()

		if tok.Type != tt.Type {
			t.Fatalf("test[%d] - tokentype wrong. expected=%q, got=%q", i, tt.Type, tok.Type)
		}

		if tok.Literal != tt.Literal {
			t.Fatalf("test[%d] - literal wrong. expected=%q, got=%q", i, tt.Literal, tok.Literal)
		}
	}
}

func TestNoSemicolonAfterOperator(t *testing.T) {
	input := `x := 1 +
2
y := 3
a :=
4
`

	tests := []tk.Token{
		{tk.IDENT, "x", tk.Pos{}},
		{tk.ASSIGNCHAR, ":=", tk.Pos{}},
		{tk.INT, "1", tk.Pos{}},
		{tk.PLUS, "+", tk.Pos{}},
		{tk.INT, "2", tk.Pos{}},
		{tk.SEMICOLON, "\n", tk.Pos{}},
		{tk.IDENT, "y", tk.Pos{}},
		{tk.ASSIGNCHAR, ":=", tk.Pos{}},
		{tk.INT, "3", tk.Pos{}},
		{tk.SEMICOLON, "\n", tk.Pos{}},
		{tk.IDENT, "a", tk.Pos{}},
		{tk.ASSIGNCHAR, ":=", tk.Pos{}},
		{tk.INT, "4", tk.Pos{}},
		{tk.SEMICOLON, "\n", tk.Pos{}},
		{tk.EOF, "", tk.Pos{}},
	}

	l := New(input)

	for i, tt := range tests {
		tok := l.NextToken()

		if tok.Type != tt.Type {
			t.Fatalf("test[%d] - tokentype wrong. expected=%q, got=%q", i, tt.Type, tok.Type)
		}

		if tok.Literal != tt.Literal {
			t.Fatalf("test[%d] - literal wrong. expected=%q, got=%q", i, tt.Literal, tok.Literal)
		}
	}
}

func TestNoDoubleSemicolonOnBlankLines(t *testing.T) {
	input := `x := 1

y := 2
`

	tests := []tk.Token{
		{tk.IDENT, "x", tk.Pos{}},
		{tk.ASSIGNCHAR, ":=", tk.Pos{}},
		{tk.INT, "1", tk.Pos{}},
		{tk.SEMICOLON, "\n", tk.Pos{}},
		{tk.IDENT, "y", tk.Pos{}},
		{tk.ASSIGNCHAR, ":=", tk.Pos{}},
		{tk.INT, "2", tk.Pos{}},
		{tk.SEMICOLON, "\n", tk.Pos{}},
		{tk.EOF, "", tk.Pos{}},
	}

	l := New(input)

	for i, tt := range tests {
		tok := l.NextToken()

		if tok.Type != tt.Type {
			t.Fatalf("test[%d] - tokentype wrong. expected=%q, got=%q", i, tt.Type, tok.Type)
		}

		if tok.Literal != tt.Literal {
			t.Fatalf("test[%d] - literal wrong. expected=%q, got=%q", i, tt.Literal, tok.Literal)
		}
	}
}

func TestElseIfKeywords(t *testing.T) {
	input := "if (x) { } else if (y) { } elseif (z) { }"

	tests := []tk.Token{
		{tk.IF, "if", tk.Pos{}},
		{tk.LPAREN, "(", tk.Pos{}},
		{tk.IDENT, "x", tk.Pos{}},
		{tk.RPAREN, ")", tk.Pos{}},
		{tk.LBRACE, "{", tk.Pos{}},
		{tk.RBRACE, "}", tk.Pos{}},
		{tk.ELSE, "else", tk.Pos{}},
		{tk.IF, "if", tk.Pos{}},
		{tk.LPAREN, "(", tk.Pos{}},
		{tk.IDENT, "y", tk.Pos{}},
		{tk.RPAREN, ")", tk.Pos{}},
		{tk.LBRACE, "{", tk.Pos{}},
		{tk.RBRACE, "}", tk.Pos{}},
		{tk.ELSEIF, "elseif", tk.Pos{}},
		{tk.LPAREN, "(", tk.Pos{}},
		{tk.IDENT, "z", tk.Pos{}},
		{tk.RPAREN, ")", tk.Pos{}},
		{tk.LBRACE, "{", tk.Pos{}},
		{tk.RBRACE, "}", tk.Pos{}},
		{tk.EOF, "", tk.Pos{}},
	}

	l := New(input)

	for i, tt := range tests {
		tok := l.NextToken()

		if tok.Type != tt.Type {
			t.Fatalf("test[%d] - tokentype wrong. expected=%q, got=%q", i, tt.Type, tok.Type)
		}

		if tok.Literal != tt.Literal {
			t.Fatalf("test[%d] - literal wrong. expected=%q, got=%q", i, tt.Literal, tok.Literal)
		}
	}
}

func TestImportToken(t *testing.T) {
	input := `import "math.zd"`
	tests := []tk.Token{
		{tk.IMPORT, "import", tk.Pos{}},
		{tk.STRING, "math.zd", tk.Pos{}},
		{tk.EOF, "", tk.Pos{}},
	}

	l := New(input)
	for i, tt := range tests {
		tok := l.NextToken()

		if tok.Type != tt.Type {
			t.Fatalf("test[%d] - tokentype wrong. expected=%q, got=%q", i, tt.Type, tok.Type)
		}

		if tok.Literal != tt.Literal {
			t.Fatalf("test[%d] - literal wrong. expected=%q, got=%q", i, tt.Literal, tok.Literal)
		}
	}

}

func TestTokenPositions(t *testing.T) {
	//            1111111111222222
	//  0123456789012345678901234  (byte offsets)
	input := "let x = 5;\nlet yy = 10;"

	type want struct {
		lit  string
		line int
		col  int
		off  int
	}
	wants := []want{
		{"let", 1, 1, 0},
		{"x", 1, 5, 4},
		{"=", 1, 7, 6},
		{"5", 1, 9, 8},
		{";", 1, 10, 9},
		{"let", 2, 1, 11},
		{"yy", 2, 5, 15},
		{"=", 2, 8, 18},
		{"10", 2, 10, 20},
	}

	l := New(input)
	seen := 0
	for {
		tok := l.NextToken()
		if tok.Type == tk.EOF {
			break
		}
		if seen < len(wants) {
			w := wants[seen]
			if tok.Literal != w.lit {
				t.Fatalf("token[%d]: expected literal %q, got %q", seen, w.lit, tok.Literal)
			}
			if tok.Pos.Line != w.line || tok.Pos.Column != w.col || tok.Pos.Offset != w.off {
				t.Fatalf("token[%d] %q: expected pos %d:%d@%d, got %s@%d",
					seen, w.lit, w.line, w.col, w.off, tok.Pos, tok.Pos.Offset)
			}
		}
		seen++
	}
	_ = seen
}

func TestTokenPositionAfterMultibyteRune(t *testing.T) {
	// Column counts runes, not bytes: "é" is one column though two bytes.
	// Input bytes: " é(2 bytes) " space 5  ->  5 is at column 5, offset 5.
	l := New(`"é" 5`)
	tok := l.NextToken()
	if tok.Type != tk.STRING || tok.Pos.Line != 1 || tok.Pos.Column != 1 || tok.Pos.Offset != 0 {
		t.Fatalf("expected STRING at 1:1@0, got %s %s@%d", tok.Type, tok.Pos, tok.Pos.Offset)
	}
	tok = l.NextToken()
	if tok.Type != tk.INT || tok.Literal != "5" {
		t.Fatalf("expected INT 5, got %s %q", tok.Type, tok.Literal)
	}
	if tok.Pos.Line != 1 || tok.Pos.Column != 5 || tok.Pos.Offset != 5 {
		t.Fatalf("expected INT at 1:5@5, got %s@%d", tok.Pos, tok.Pos.Offset)
	}
}




package token

import "fmt"

type TokenType string

// Pos is a source position. Line and Column are 1-based; Offset is a
// 0-based byte offset. The zero value means "no position known".
type Pos struct {
	File   string
	Line   int
	Column int
	Offset int
}

// String renders the position as "file:line:col", "line:col", or "" when
// no position is known.
func (p Pos) String() string {
	switch {
	case !p.Valid():
		return ""
	case p.File != "":
		return fmt.Sprintf("%s:%d:%d", p.File, p.Line, p.Column)
	default:
		return fmt.Sprintf("%d:%d", p.Line, p.Column)
	}
}

func (p Pos) Valid() bool { return p.Line > 0 }

type Token struct {
	Type    TokenType
	Literal string
	Pos     Pos
}

const (
	ILLEGAL = "ILLEGAL"
	EOF     = "EOF"

	IDENT  = "IDENT"
	INT    = "INT"
	FLOAT  = "FLOAT"
	STRING = "STRING"

	ASSIGN   = "="
	PLUS     = "+"
	MINUS    = "-"
	BANG     = "!"
	ASTERISK = "*"
	SLASH    = "/"
	MOD      = "%"

	LT = "<"
	GT = ">"

	EQ         = "=="
	NOTEQ      = "!="
	LTEQ       = "<="
	GTEQ       = ">="
	INCASSIGN  = "+="
	DECDASSIGN = "-="
	MLTASSIGN  = "*="
	DIVASSIGN  = "/="
	MODASSIGN  = "%="
	LAND       = "&&"
	LOR        = "||"
	INC        = "++"
	DEC        = "--"
	ASSIGNCHAR = ":="

	COMMA     = ","
	COLOMN    = ":"
	SEMICOLON = ";"
	DOT       = "."

	LPAREN   = "("
	RPAREN   = ")"
	LBRACE   = "{"
	RBRACE   = "}"
	LBRACKET = "["
	RBRACKET = "]"

	FUNCTION = "FUNCTION"
	LET      = "LET"
	TRUE     = "TRUE"
	FALSE    = "FALSE"
	IF       = "IF"
	ELSEIF   = "ELSEIF"
	ELSE     = "ELSE"
	RETURN   = "RETURN"
	FOR      = "FOR"
	LOOP     = "LOOP"
	BREAK    = "BREAK"
	CONTINUE = "CONTINUE"
	NULL     = "NULL"

	IMPORT = "IMPORT"
	FROM   = "FROM"
	PUB    = "PUB"
)

var keywords = map[string]TokenType{
	"fn":       FUNCTION,
	"let":      LET,
	"true":     TRUE,
	"false":    FALSE,
	"if":       IF,
	"elseif":   ELSEIF,
	"else":     ELSE,
	"return":   RETURN,
	"for":      FOR,
	"loop":     LOOP,
	"break":    BREAK,
	"continue": CONTINUE,
	"null":     NULL,
	"import":   IMPORT,
	"from":     FROM,
	"pub":      PUB,
}

func LookupIdent(ident string) TokenType {
	switch ident {
	case "fn":
		return FUNCTION
	case "let":
		return LET
	case "true":
		return TRUE
	case "false":
		return FALSE
	case "if":
		return IF
	case "else":
		return ELSE
	case "return":
		return RETURN
	case "for":
		return FOR
	}
	if tok, ok := keywords[ident]; ok {
		return tok
	}
	return IDENT
}

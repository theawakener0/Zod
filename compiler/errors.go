package compiler

import tk "github.com/theawakener0/Zod/token"

// Error is a compiler diagnostic carrying its source position. Error()
// renders the same "line:col: message" form the compiler has always
// returned, so CLI and REPL output stay unchanged.
type Error struct {
	Pos     tk.Pos
	Message string
}

func (e *Error) Error() string {
	if e.Pos.Valid() {
		return e.Pos.String() + ": " + e.Message
	}
	return e.Message
}

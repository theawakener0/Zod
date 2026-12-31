package parser

import tk "github.com/theawakener0/Zod/token"

// Error is a parser diagnostic with source offsets. Start and End are byte
// offsets into the parsed source; End is exclusive. Pos carries the token's
// source position for human-readable formatting.
type Error struct {
	Pos     tk.Pos
	Start   int
	End     int
	Message string
}

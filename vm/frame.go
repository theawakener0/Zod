package vm

import (
	"github.com/theawakener0/Zod/code"
	obj "github.com/theawakener0/Zod/object"
	tk "github.com/theawakener0/Zod/token"
)

type Frame struct {
	cl				*obj.Closure
	ip 				int
	basePointer 	int
	globals []obj.Object
	instructions code.Instructions
	// curPos is the source position of the instruction currently being
	// executed in this frame. Caller frames keep the position of their
	// OpCall while a callee runs, which is what makes stack traces work.
	curPos tk.Pos
}

// posAt returns the source position recorded for byte offset ip, or the
// zero Pos when the function carries no position information.
func (f *Frame) posAt(ip int) tk.Pos {
	if f == nil || f.cl == nil || f.cl.Fn == nil {
		return tk.Pos{}
	}
	positions := f.cl.Fn.Positions
	if ip < 0 || ip >= len(positions) {
		return tk.Pos{}
	}
	return positions[ip]
}

func NewFrame(cl *obj.Closure, basePointer int, globals []obj.Object) *Frame {
	return &Frame{
		cl: cl,
		ip: -1,
		basePointer: basePointer,
		globals: globals,
		instructions: cl.Fn.Instructions,
	}
}

func (f *Frame) Instructions() code.Instructions {
	return f.instructions
}

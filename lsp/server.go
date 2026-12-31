package lsp

import (
	"github.com/tliron/glsp/server"
)

// RunStdio runs the Zod language server over stdin/stdout. It is the shared
// entrypoint for both `zod lsp` and the standalone `zod-lsp` binary.
func RunStdio() error {
	s := NewServer()
	srv := server.NewServer(s.Handler(), lsName, false)
	return srv.RunStdio()
}

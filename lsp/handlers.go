package lsp

import (
	"github.com/theawakener0/Zod/lsp"
	"github.com/tliron/glsp"
	prt "github.com/tliron/glsp/protocol_3_16"
)

const lsName = "zod-lsp"

type Server struct {
	store	*Store
}

func NewServer() *Server { return &Server{store: NewStore()} }

func (s *Server) Handler() prt.Handler {
	return prt.Handler{

	}
}

func (s *Server) initialize(ctx *glsp.Context, params *prt.InitializeParams) (prt.InitializeResult, error) {
	capabilities := prt.ServerCapabilities{
		TextDocumentSync: prt.TextDocumentSyncKindFull,
	}

	return prt.InitializeResult{
		Capabilities: capabilities,
		ServerInfo: &prt.InitializeResultServerInfo{
			Name: lsName,
			Version: strPtr("0.1.0"),
		},
	}, nil
}

func (s *Server) initialized(ctx *glsp.Context, params *prt.InitializedParams) error { return nil }
func (s *Server) shutdown(ctx *glsp.Context) error { return nil }
func (s *Server) setTrace(ctx *glsp.Context, params *prt.SetTraceParams) error { return nil }




package lsp

import (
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
			Initialize:             s.initialize,
			Initialized:            s.initialized,
			Shutdown:               s.shutdown,
			SetTrace:               s.setTrace,
			TextDocumentDidOpen:    s.didOpen,
			TextDocumentDidChange:  s.didChange,
			TextDocumentDidClose:   s.didClose,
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

func (s *Server) didOpen(ctx *glsp.Context, params *prt.DidOpenTextDocumentParams) error {
	uri := params.TextDocument.URI
	text := params.TextDocument.Text
	version := params.TextDocument.Version
	s.store.Set(string(uri), text, version)
	s.publicDiagnostics(ctx, string(uri), text)
	return nil
}

func (s *Server) didChange(ctx *glsp.Context, params *prt.DidChangeTextDocumentParams) error {
	uri := string(params.TextDocument.URI)
	
	if len(params.ContentChanges) == 0 {
		return nil
	}
	change := params.ContentChanges[len(params.ContentChanges) - 1]
	text, ok := change.(prt.TextDocumentContentChangeEvent)
	if !ok {
		panic("We're Fucked...")
	}

	s.store.Set(uri, text.Text, params.TextDocument.Version)
	s.publicDiagnostics(ctx, uri, text.Text)
	return nil
}

func (s *Server) didClose(ctx *glsp.Context, params *prt.DidChangeTextDocumentParams) error {
	uri := string(params.TextDocument.URI)
	s.store.Delete(uri)

	ctx.Notify(prt.ServerTextDocumentPublishDiagnostics, prt.PublishDiagnosticsParams{
		URI: prt.DocumentUri(uri),
		Diagnostics: []prt.Diagnostic{},
	})
	return nil
}

func (s *Server) publicDiagnostics(ctx *glsp.Context, uri, source string) {
	diags := Analyze(uri, source)
	ctx.Notify(prt.ServerTextDocumentPublishDiagnostics, prt.PublishDiagnosticsParams{
		URI: prt.DocumentUri(uri),
		Diagnostics: diags,
	})
}



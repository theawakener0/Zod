package lsp

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/tliron/glsp"
	prt "github.com/tliron/glsp/protocol_3_16"
)

const (
	lsName    = "zod-lsp"
	lsVersion = "0.1.0"
)

type diagState struct {
	timer *time.Timer
	seq   uint64
}

// Server is the Zod language server. It keeps a Workspace (open documents,
// module/analysis caches) and schedules debounced, version-guarded diagnostic
// publication.
type Server struct {
	ws           *Workspace
	mu           sync.Mutex
	publishMu    sync.Mutex
	states       map[string]*diagState
	debounce     time.Duration
	shuttingDown bool
}

func NewServer() *Server {
	return &Server{
		ws:       NewWorkspace(),
		states:   make(map[string]*diagState),
		debounce: 120 * time.Millisecond,
	}
}

// Workspace exposes the server's workspace for embedding and tests.
func (s *Server) Workspace() *Workspace { return s.ws }

func (s *Server) Handler() *prt.Handler {
	return &prt.Handler{
		Initialize:                      s.handleInitialize,
		Initialized:                     s.initialized,
		Shutdown:                        s.handleShutdown,
		Exit:                            s.exit,
		SetTrace:                        s.setTrace,
		TextDocumentDidOpen:             s.didOpen,
		TextDocumentDidChange:           s.didChange,
		TextDocumentDidClose:            s.didClose,
		TextDocumentCompletion:          s.handleCompletion,
		TextDocumentHover:               s.handleHover,
		TextDocumentSignatureHelp:       s.handleSignatureHelp,
		TextDocumentDefinition:          s.handleDefinition,
		TextDocumentReferences:          s.handleReferences,
		TextDocumentDocumentSymbol:      s.handleDocumentSymbols,
		TextDocumentCodeAction:          s.handleCodeActions,
		TextDocumentDocumentLink:        s.handleDocumentLinks,
		TextDocumentRename:              s.handleRename,
		TextDocumentPrepareRename:       s.handlePrepareRename,
		TextDocumentFoldingRange:        s.handleFoldingRange,
		TextDocumentSemanticTokensFull:  s.handleSemanticTokensFull,
		TextDocumentSemanticTokensRange: s.handleSemanticTokensRange,
		WorkspaceSymbol:                 s.handleWorkspaceSymbol,
	}
}

func (s *Server) handleInitialize(ctx *glsp.Context, params *prt.InitializeParams) (result any, err error) {
	defer recoverTo(&err)
	if params != nil {
		root := ""
		if params.RootURI != nil && *params.RootURI != "" {
			if p, ok := uriToPath(string(*params.RootURI)); ok {
				root = p
			}
		}
		if root == "" && params.RootPath != nil {
			root = *params.RootPath
		}
		if root == "" && len(params.WorkspaceFolders) > 0 {
			if p, ok := uriToPath(params.WorkspaceFolders[0].URI); ok {
				root = p
			}
		}
		if root != "" {
			s.ws.SetRoot(root)
		}
	}
	capabilities := prt.ServerCapabilities{
		TextDocumentSync:       prt.TextDocumentSyncKindFull,
		CompletionProvider:     &prt.CompletionOptions{TriggerCharacters: []string{".", "\"", "/"}},
		HoverProvider:          true,
		SignatureHelpProvider:  &prt.SignatureHelpOptions{TriggerCharacters: []string{"(", ","}},
		DefinitionProvider:     true,
		ReferencesProvider:     true,
		DocumentSymbolProvider: true,
		CodeActionProvider:     &prt.CodeActionOptions{CodeActionKinds: []prt.CodeActionKind{prt.CodeActionKindQuickFix}},
		DocumentLinkProvider:   &prt.DocumentLinkOptions{},
		RenameProvider:         &prt.RenameOptions{PrepareProvider: ptr(true)},
		FoldingRangeProvider:   true,
		SemanticTokensProvider: &prt.SemanticTokensOptions{
			Legend: semanticLegend(),
			Full:   true,
			Range:  true,
		},
		WorkspaceSymbolProvider: true,
	}
	return prt.InitializeResult{
		Capabilities: capabilities,
		ServerInfo: &prt.InitializeResultServerInfo{
			Name:    lsName,
			Version: ptr(lsVersion),
		},
	}, nil
}

func (s *Server) initialized(ctx *glsp.Context, params *prt.InitializedParams) error { return nil }

func (s *Server) handleShutdown(ctx *glsp.Context) error {
	s.publishMu.Lock()
	defer s.publishMu.Unlock()
	s.mu.Lock()
	s.shuttingDown = true
	for uri, st := range s.states {
		if st != nil && st.timer != nil {
			st.timer.Stop()
		}
		delete(s.states, uri)
	}
	s.mu.Unlock()
	return nil
}

func (s *Server) exit(ctx *glsp.Context) error                                 { return nil }
func (s *Server) setTrace(ctx *glsp.Context, params *prt.SetTraceParams) error { return nil }

func (s *Server) didOpen(ctx *glsp.Context, params *prt.DidOpenTextDocumentParams) (err error) {
	defer recoverTo(&err)
	if params == nil {
		return nil
	}
	uri := string(params.TextDocument.URI)
	s.ws.OpenDocument(uri, params.TextDocument.Text, int32(params.TextDocument.Version))
	s.scheduleAllDiagnostics(notifyOf(ctx), 0)
	return nil
}

func (s *Server) didChange(ctx *glsp.Context, params *prt.DidChangeTextDocumentParams) (err error) {
	defer recoverTo(&err)
	if params == nil {
		return nil
	}
	uri := string(params.TextDocument.URI)
	doc, ok := s.ws.Docs().Get(uri)
	if !ok || doc == nil {
		return nil
	}
	text := doc.Text
	for _, raw := range params.ContentChanges {
		switch change := raw.(type) {
		case prt.TextDocumentContentChangeEventWhole:
			text = change.Text
		case *prt.TextDocumentContentChangeEventWhole:
			if change != nil {
				text = change.Text
			}
		case prt.TextDocumentContentChangeEvent:
			if change.Range != nil {
				src := NewSource(text)
				start, end := src.OffsetRange(*change.Range)
				if start < 0 {
					start = 0
				}
				if start > len(text) {
					start = len(text)
				}
				if end < start {
					end = start
				}
				if end > len(text) {
					end = len(text)
				}
				text = text[:start] + change.Text + text[end:]
			} else {
				text = change.Text
			}
		case *prt.TextDocumentContentChangeEvent:
			if change == nil {
				continue
			}
			if change.Range != nil {
				src := NewSource(text)
				start, end := src.OffsetRange(*change.Range)
				if start < 0 {
					start = 0
				}
				if start > len(text) {
					start = len(text)
				}
				if end < start {
					end = start
				}
				if end > len(text) {
					end = len(text)
				}
				text = text[:start] + change.Text + text[end:]
			} else {
				text = change.Text
			}
		}
	}
	s.ws.OpenDocument(uri, text, int32(params.TextDocument.Version))
	s.scheduleAllDiagnostics(notifyOf(ctx), 0)
	return nil
}

func (s *Server) didClose(ctx *glsp.Context, params *prt.DidCloseTextDocumentParams) (err error) {
	defer recoverTo(&err)
	if params == nil {
		return nil
	}
	uri := string(params.TextDocument.URI)
	s.publishMu.Lock()
	defer s.publishMu.Unlock()
	s.cancelDiagnostics(uri)
	s.ws.CloseDocument(uri)
	if notify := notifyOf(ctx); notify != nil {
		notify(prt.ServerTextDocumentPublishDiagnostics, prt.PublishDiagnosticsParams{
			URI:         prt.DocumentUri(uri),
			Diagnostics: []prt.Diagnostic{},
		})
	}
	return nil
}

func notifyOf(ctx *glsp.Context) glsp.NotifyFunc {
	if ctx == nil {
		return nil
	}
	return ctx.Notify
}

func (s *Server) cancelDiagnostics(uri string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st := s.states[uri]; st != nil {
		if st.timer != nil {
			st.timer.Stop()
		}
		delete(s.states, uri)
	}
}

func (s *Server) scheduleAllDiagnostics(notify glsp.NotifyFunc, delay time.Duration) {
	docs := s.ws.Docs().All()
	for _, doc := range docs {
		if doc == nil {
			continue
		}
		s.scheduleDiagnostics(notify, doc.URI, delay)
	}
}

func (s *Server) scheduleDiagnostics(notify glsp.NotifyFunc, uri string, delay time.Duration) {
	s.mu.Lock()
	if s.shuttingDown {
		s.mu.Unlock()
		return
	}
	st := s.states[uri]
	if st == nil {
		st = &diagState{}
		s.states[uri] = st
	}
	if st.timer != nil {
		st.timer.Stop()
	}
	st.seq++
	seq := st.seq
	if delay <= 0 {
		delay = s.debounce
	}
	if delay < 0 {
		delay = 0
	}
	st.timer = time.AfterFunc(delay, func() {
		s.publishDiagnosticsFor(notify, uri, seq)
	})
	s.mu.Unlock()
}

func (s *Server) publishDiagnosticsFor(notify glsp.NotifyFunc, uri string, seq uint64) {
	defer func() {
		_ = recover()
	}()
	s.mu.Lock()
	st := s.states[uri]
	if st == nil || st.seq != seq || s.shuttingDown {
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	doc, ok := s.ws.Docs().Get(uri)
	if !ok || doc == nil {
		return
	}
	report := s.ws.Diagnostics(doc)
	diags := report.Diagnostics
	if diags == nil {
		diags = []prt.Diagnostic{}
	}
	// Serialize publication with close/shutdown, then re-check the document
	// version and schedule token so a slow analysis can never overwrite newer
	// diagnostics with stale ones or arrive after a close.
	s.publishMu.Lock()
	defer s.publishMu.Unlock()
	s.mu.Lock()
	st = s.states[uri]
	if st == nil || st.seq != seq || s.shuttingDown {
		s.mu.Unlock()
		return
	}
	current, ok := s.ws.Docs().Get(uri)
	if !ok || current == nil || current.Version != doc.Version {
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	if notify != nil {
		notify(prt.ServerTextDocumentPublishDiagnostics, prt.PublishDiagnosticsParams{
			URI:         prt.DocumentUri(uri),
			Version:     ptr(prt.UInteger(doc.Version)),
			Diagnostics: diags,
		})
	}
}

func (s *Server) docFor(uri prt.DocumentUri) *Document {
	if uri == "" {
		return nil
	}
	doc, _ := s.ws.Docs().Get(string(uri))
	return doc
}

func (s *Server) handleCompletion(ctx *glsp.Context, params *prt.CompletionParams) (result any, err error) {
	defer recoverTo(&err)
	if params == nil {
		return &prt.CompletionList{Items: []prt.CompletionItem{}}, nil
	}
	doc := s.docFor(params.TextDocument.URI)
	if doc == nil {
		return &prt.CompletionList{Items: []prt.CompletionItem{}}, nil
	}
	return s.Completion(doc, params.Position), nil
}

func (s *Server) handleHover(ctx *glsp.Context, params *prt.HoverParams) (result *prt.Hover, err error) {
	defer recoverTo(&err)
	if params == nil {
		return nil, nil
	}
	return s.Hover(s.docFor(params.TextDocument.URI), params.Position), nil
}

func (s *Server) handleSignatureHelp(ctx *glsp.Context, params *prt.SignatureHelpParams) (result *prt.SignatureHelp, err error) {
	defer recoverTo(&err)
	if params == nil {
		return nil, nil
	}
	return s.SignatureHelp(s.docFor(params.TextDocument.URI), params.Position), nil
}

func (s *Server) handleDefinition(ctx *glsp.Context, params *prt.DefinitionParams) (result any, err error) {
	defer recoverTo(&err)
	if params == nil {
		return nil, nil
	}
	locs := s.Definition(s.docFor(params.TextDocument.URI), params.Position)
	if len(locs) == 0 {
		return nil, nil
	}
	return locs, nil
}

func (s *Server) handleReferences(ctx *glsp.Context, params *prt.ReferenceParams) (result []prt.Location, err error) {
	defer recoverTo(&err)
	if params == nil {
		return nil, nil
	}
	return s.References(s.docFor(params.TextDocument.URI), params.Position, params.Context.IncludeDeclaration), nil
}

func (s *Server) handleDocumentSymbols(ctx *glsp.Context, params *prt.DocumentSymbolParams) (result any, err error) {
	defer recoverTo(&err)
	if params == nil {
		return nil, nil
	}
	return s.DocumentSymbols(s.docFor(params.TextDocument.URI)), nil
}

func (s *Server) handleCodeActions(ctx *glsp.Context, params *prt.CodeActionParams) (result any, err error) {
	defer recoverTo(&err)
	if params == nil {
		return nil, nil
	}
	return s.CodeActions(s.docFor(params.TextDocument.URI), params.Range, params.Context.Only, params.Context.Diagnostics), nil
}

func (s *Server) handleDocumentLinks(ctx *glsp.Context, params *prt.DocumentLinkParams) (result []prt.DocumentLink, err error) {
	defer recoverTo(&err)
	if params == nil {
		return nil, nil
	}
	return s.DocumentLinks(s.docFor(params.TextDocument.URI)), nil
}

func (s *Server) handleRename(ctx *glsp.Context, params *prt.RenameParams) (result *prt.WorkspaceEdit, err error) {
	defer recoverTo(&err)
	if params == nil {
		return nil, nil
	}
	return s.Rename(s.docFor(params.TextDocument.URI), params.Position, params.NewName)
}

func (s *Server) handlePrepareRename(ctx *glsp.Context, params *prt.PrepareRenameParams) (result any, err error) {
	defer recoverTo(&err)
	if params == nil {
		return nil, nil
	}
	return s.PrepareRename(s.docFor(params.TextDocument.URI), params.Position)
}

func (s *Server) handleFoldingRange(ctx *glsp.Context, params *prt.FoldingRangeParams) (result []prt.FoldingRange, err error) {
	defer recoverTo(&err)
	if params == nil {
		return nil, nil
	}
	return s.FoldingRanges(s.docFor(params.TextDocument.URI)), nil
}

func (s *Server) handleSemanticTokensFull(ctx *glsp.Context, params *prt.SemanticTokensParams) (result *prt.SemanticTokens, err error) {
	defer recoverTo(&err)
	if params == nil {
		return &prt.SemanticTokens{Data: []prt.UInteger{}}, nil
	}
	return s.SemanticTokens(s.docFor(params.TextDocument.URI)), nil
}

func (s *Server) handleSemanticTokensRange(ctx *glsp.Context, params *prt.SemanticTokensRangeParams) (result any, err error) {
	defer recoverTo(&err)
	if params == nil {
		return &prt.SemanticTokens{Data: []prt.UInteger{}}, nil
	}
	return s.SemanticTokensRange(s.docFor(params.TextDocument.URI), params.Range), nil
}

func (s *Server) handleWorkspaceSymbol(ctx *glsp.Context, params *prt.WorkspaceSymbolParams) (result []prt.SymbolInformation, err error) {
	defer recoverTo(&err)
	all := s.ws.WorkspaceSymbols()
	if params == nil || strings.TrimSpace(params.Query) == "" {
		return all, nil
	}
	q := strings.ToLower(strings.TrimSpace(params.Query))
	out := make([]prt.SymbolInformation, 0, len(all))
	for _, info := range all {
		if strings.Contains(strings.ToLower(info.Name), q) {
			out = append(out, info)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		pi := strings.HasPrefix(strings.ToLower(out[i].Name), q)
		pj := strings.HasPrefix(strings.ToLower(out[j].Name), q)
		if pi != pj {
			return pi
		}
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Location.URI < out[j].Location.URI
	})
	return out, nil
}

func recoverTo(err *error) {
	if r := recover(); r != nil {
		if err != nil {
			*err = fmt.Errorf("internal language server error: %v", r)
		}
	}
}

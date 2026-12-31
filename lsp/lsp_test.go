package lsp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tliron/glsp"
	prt "github.com/tliron/glsp/protocol_3_16"
)

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func openDoc(t *testing.T, ws *Workspace, path, content string) *Document {
	t.Helper()
	uri := pathToURI(path)
	return ws.OpenDocument(uri, content, 1)
}

func posOf(t *testing.T, doc *Document, sub string, occurrence int) prt.Position {
	t.Helper()
	idx := -1
	for i := 0; i <= occurrence; i++ {
		j := strings.Index(doc.Text, sub)
		if j < 0 {
			t.Fatalf("substring %q not found", sub)
		}
		if i == 0 {
			idx = j
		} else {
			rest := doc.Text[idx+len(sub):]
			k := strings.Index(rest, sub)
			if k < 0 {
				t.Fatalf("occurrence %d of %q not found", occurrence, sub)
			}
			idx = idx + len(sub) + k
		}
	}
	// Point at the end of the first character of the match.
	off := idx + 1
	return doc.OffsetToPosition(off)
}

func TestDocumentUTF16(t *testing.T) {
	text := "let a = \"😀\"\nlet b = a\n"
	src := NewSource(text)
	p := src.RangeFromOffsets(strings.Index(text, "a ="), strings.Index(text, "a =")+1)
	if p.Start.Line != 0 || p.Start.Character != 4 {
		t.Fatalf("unexpected position: %+v", p.Start)
	}
	p2 := src.RangeFromOffsets(strings.Index(text, "b ="), strings.Index(text, "b =")+1)
	if p2.Start.Line != 1 || p2.Start.Character != 4 {
		t.Fatalf("unexpected line2 position: %+v", p2.Start)
	}
	emojiOff := strings.Index(text, "😀")
	got := src.OffsetToPosition(emojiOff)
	if got.Character != 9 {
		t.Fatalf("emoji offset = %d, want 9: %+v", got.Character, got)
	}
	back := src.PositionToOffset(prt.Position{Line: 0, Character: 11})
	if back != emojiOff+len("😀") {
		t.Fatalf("round trip emoji offset = %d, want %d", back, emojiOff+len("😀"))
	}
}

func TestDiagnosticsAndQuickFixes(t *testing.T) {
	dir := t.TempDir()
	modPath := writeFile(t, dir, "lib.zd", "let hidden = 1\nlet secret = 2\npub let shown = 3\npub let hello = 4\n")
	path := filepath.Join(dir, "main.zd")
	text := "import \"lib\" as lib\nlet x = lib.hello\nlet y = lib.secret\nlet z = lib.helo\nlet q = unknownName\n"
	ws := NewWorkspace()
	doc := openDoc(t, ws, path, text)
	ws.OpenDocument(pathToURI(modPath), "let hidden = 1\nlet secret = 2\npub let shown = 3\npub let hello = 4\n", 1)
	doc = ws.OpenDocument(doc.URI, text, 2)
	report := ws.Diagnostics(doc)
	if len(report.Diagnostics) == 0 {
		t.Fatal("expected diagnostics")
	}
	joined := ""
	for _, d := range report.Diagnostics {
		joined += d.Message + "\n"
	}
	if !strings.Contains(joined, "is private") {
		t.Fatalf("missing private diagnostic: %s", joined)
	}
	if !strings.Contains(joined, "undefined property helo") || !strings.Contains(joined, "did you mean") {
		t.Fatalf("missing property suggestion: %s", joined)
	}
	if !strings.Contains(joined, "identifier not found: unknownName") || !strings.Contains(joined, "did you mean") {
		t.Fatalf("missing unknown identifier suggestion: %s", joined)
	}
	foundPubFix := false
	foundRenameFix := false
	for _, fix := range report.Fixes {
		if strings.Contains(fix.Title, "Make \"secret\" public") {
			foundPubFix = true
		}
		if strings.Contains(fix.Title, "Replace with") || strings.Contains(fix.Title, "Use") {
			foundRenameFix = true
		}
	}
	if !foundPubFix {
		t.Fatalf("missing make public quick fix: %+v", report.Fixes)
	}
	if !foundRenameFix {
		t.Fatalf("missing rename quick fix")
	}
}

func TestParserDiagnosticRanges(t *testing.T) {
	dir := t.TempDir()
	ws := NewWorkspace()
	doc := openDoc(t, ws, filepath.Join(dir, "bad.zd"), "let = 1\n")
	report := ws.Diagnostics(doc)
	if len(report.Diagnostics) == 0 {
		t.Fatal("expected parse diagnostic")
	}
	if report.Diagnostics[0].Range.Start.Line != 0 {
		t.Fatalf("unexpected range: %+v", report.Diagnostics[0].Range)
	}
}

func TestHoverCompletionDefinitionReferencesRename(t *testing.T) {
	dir := t.TempDir()
	libPath := writeFile(t, dir, "lib.zd", "pub let greet = fn(name) { return \"hi\" + name }\npub let answer = 42\n")
	mainPath := filepath.Join(dir, "main.zd")
	mainText := "import \"lib\" as lib\nlet msg = lib.greet(\"world\")\nlet n = lib.answer\nlet m = msg\n"
	ws := NewWorkspace()
	ws.OpenDocument(pathToURI(libPath), "pub let greet = fn(name) { return \"hi\" + name }\npub let answer = 42\n", 1)
	doc := openDoc(t, ws, mainPath, mainText)
	s := NewServer()
	s.ws = ws

	// Hover on module member
	h := s.Hover(doc, posOf(t, doc, "greet", 0))
	if h == nil {
		t.Fatal("expected hover")
	}
	md := h.Contents.(prt.MarkupContent).Value
	if !strings.Contains(md, "greet") || !strings.Contains(md, "lib.zd") {
		t.Fatalf("unexpected hover: %s", md)
	}
	// Hover on import path
	h2 := s.Hover(doc, posOf(t, doc, "lib", 0))
	if h2 == nil || !strings.Contains(h2.Contents.(prt.MarkupContent).Value, "Exports") {
		t.Fatalf("expected module hover, got %+v", h2)
	}

	// Member completion after dot
	dotText := "import \"lib\" as lib\nlet x = lib.\n"
	dotDoc := ws.OpenDocument(pathToURI(filepath.Join(dir, "dot.zd")), dotText, 1)
	list := s.Completion(dotDoc, prt.Position{Line: 1, Character: 12})
	if list == nil || len(list.Items) != 2 {
		t.Fatalf("expected 2 member completions, got %+v", list)
	}
	// Import path completion
	impDoc := ws.OpenDocument(pathToURI(filepath.Join(dir, "imp.zd")), "import \"std/f", 1)
	list = s.Completion(impDoc, prt.Position{Line: 0, Character: 12})
	if list == nil || len(list.Items) == 0 {
		t.Fatal("expected import completions")
	}
	foundFmt := false
	for _, it := range list.Items {
		if it.Label == "std/fmt" {
			foundFmt = true
		}
	}
	if !foundFmt {
		t.Fatalf("expected std/fmt completion in %+v", list.Items)
	}
	// General completion includes visible symbols + builtin + keyword
	list = s.Completion(doc, prt.Position{Line: 3, Character: 8})
	if list == nil {
		t.Fatal("expected completion")
	}
	labels := map[string]bool{}
	for _, it := range list.Items {
		labels[it.Label] = true
	}
	for _, want := range []string{"msg", "lib", "len", "let"} {
		if !labels[want] {
			t.Fatalf("missing completion %q", want)
		}
	}

	// Definition cross-file
	locs := s.Definition(doc, posOf(t, doc, "greet", 0))
	if len(locs) != 1 || locs[0].URI != prt.DocumentUri(pathToURI(libPath)) {
		t.Fatalf("unexpected definition: %+v", locs)
	}

	// References and rename on imported member
	refs := s.References(doc, posOf(t, doc, "greet", 0), true)
	if len(refs) != 2 {
		t.Fatalf("expected 2 references (decl + use), got %+v", refs)
	}
	edit, err := s.Rename(doc, posOf(t, doc, "greet", 0), "welcome")
	if err != nil {
		t.Fatal(err)
	}
	if len(edit.Changes[prt.DocumentUri(pathToURI(libPath))]) != 1 || len(edit.Changes[prt.DocumentUri(doc.URI)]) != 1 {
		t.Fatalf("unexpected rename edits: %+v", edit.Changes)
	}

	// Local rename only changes local occurrences.
	edit, err = s.Rename(doc, posOf(t, doc, "msg", 0), "message")
	if err != nil {
		t.Fatal(err)
	}
	if len(edit.Changes) != 1 || len(edit.Changes[prt.DocumentUri(doc.URI)]) != 2 {
		t.Fatalf("unexpected local rename: %+v", edit.Changes)
	}
}

func TestDocumentSymbolsSignatureLinksSemanticFolding(t *testing.T) {
	dir := t.TempDir()
	libPath := writeFile(t, dir, "lib.zd", "pub let fmt_num = fn(v) { return v }\n")
	mainPath := filepath.Join(dir, "main.zd")
	text := `// top comment
// second line
import "lib" as lib
import "std/fmt" as fmt

let add = fn(a, b) {
    let inner = a + b
    return inner
}
let result = add(1, 2)
let x = lib.fmt_num(3)
let y = printf("hi %s", "there")
`
	ws := NewWorkspace()
	ws.OpenDocument(pathToURI(libPath), "pub let fmt_num = fn(v) { return v }\n", 1)
	doc := openDoc(t, ws, mainPath, text)
	s := NewServer()
	s.ws = ws

	syms := s.DocumentSymbols(doc)
	if len(syms) == 0 {
		t.Fatal("expected document symbols")
	}
	foundAdd := false
	for _, ds := range syms {
		if ds.Name == "add" {
			foundAdd = true
			if ds.Detail == nil || !strings.Contains(*ds.Detail, "fn add(a, b)") {
				t.Fatalf("unexpected detail: %+v", ds.Detail)
			}
		}
	}
	if !foundAdd {
		t.Fatalf("missing add symbol: %+v", syms)
	}

	// User signature help
	sig := s.SignatureHelp(doc, posOf(t, doc, "add(1, 2)", 0))
	if sig == nil {
		// position at start char is at '(' maybe need inside args; test a later position below
	}
	inside := doc.OffsetToPosition(strings.Index(text, "add(1, 2)") + len("add(1, "))
	sig = s.SignatureHelp(doc, inside)
	if sig == nil || len(sig.Signatures) != 1 {
		t.Fatalf("expected user signature help: %+v", sig)
	}
	if sig.Signatures[0].Label != "add(a, b)" {
		t.Fatalf("unexpected signature: %s", sig.Signatures[0].Label)
	}
	if sig.ActiveParameter == nil || *sig.ActiveParameter != 1 {
		t.Fatalf("expected active param 1, got %+v", sig.ActiveParameter)
	}
	// Builtin signature help
	inside = doc.OffsetToPosition(strings.Index(text, "printf(") + len("printf(\"hi %s\", "))
	sig = s.SignatureHelp(doc, inside)
	if sig == nil || !strings.Contains(sig.Signatures[0].Label, "printf") {
		t.Fatalf("expected builtin signature help: %+v", sig)
	}
	if sig.ActiveParameter == nil || *sig.ActiveParameter != 1 {
		t.Fatalf("unexpected builtin active param: %+v", sig.ActiveParameter)
	}

	links := s.DocumentLinks(doc)
	if len(links) != 2 {
		t.Fatalf("expected 2 document links, got %+v", links)
	}
	for _, l := range links {
		if l.Target == nil || *l.Target == "" {
			t.Fatalf("missing target: %+v", l)
		}
	}

	tokens := s.SemanticTokens(doc)
	if tokens == nil || len(tokens.Data) == 0 || len(tokens.Data)%5 != 0 {
		t.Fatalf("bad semantic tokens: %+v", tokens)
	}
	// Ensure deltas decode within document line count.
	line := uint32(0)
	char := uint32(0)
	for i := 0; i+4 < len(tokens.Data); i += 5 {
		dl := uint32(tokens.Data[i])
		dc := uint32(tokens.Data[i+1])
		if dl == 0 {
			char += dc
		} else {
			line += dl
			char = dc
		}
		if int(line)*0 < 0 { // no-op to keep conversions
		}
		if int(line) >= doc.LineCount() {
			t.Fatalf("semantic token line out of range: %d", line)
		}
		if tokens.Data[i+3] >= prt.UInteger(len(semanticTokenTypes)) {
			t.Fatalf("token type out of range: %d", tokens.Data[i+3])
		}
	}

	folds := s.FoldingRanges(doc)
	if len(folds) == 0 {
		t.Fatal("expected folding ranges")
	}
	foundCommentFold := false
	for _, f := range folds {
		if f.Kind != nil && *f.Kind == string(prt.FoldingRangeKindComment) {
			foundCommentFold = true
		}
	}
	if !foundCommentFold {
		t.Fatalf("expected comment folding: %+v", folds)
	}
}

func TestHandlersNotificationsDebounceAndVersioning(t *testing.T) {
	dir := t.TempDir()
	ws := NewServer()
	ws.debounce = 5 * time.Millisecond
	var got []prt.PublishDiagnosticsParams
	var mu = make(chan struct{}, 1)
	mu <- struct{}{}
	notify := func(method string, params any) {
		if method != prt.ServerTextDocumentPublishDiagnostics {
			return
		}
		<-mu
		got = append(got, params.(prt.PublishDiagnosticsParams))
		mu <- struct{}{}
	}
	ctx := &glsp.Context{Notify: notify}
	path := filepath.Join(dir, "main.zd")
	uri := pathToURI(path)
	handler := ws.Handler()
	if err := handler.TextDocumentDidOpen(ctx, &prt.DidOpenTextDocumentParams{
		TextDocument: prt.TextDocumentItem{URI: prt.DocumentUri(uri), LanguageID: "zod", Version: 1, Text: "let x = 1\nlet y = x\n"},
	}); err != nil {
		t.Fatal(err)
	}
	// Full sync change with an error.
	if err := handler.TextDocumentDidChange(ctx, &prt.DidChangeTextDocumentParams{
		TextDocument:   prt.VersionedTextDocumentIdentifier{TextDocumentIdentifier: prt.TextDocumentIdentifier{URI: prt.DocumentUri(uri)}, Version: 2},
		ContentChanges: []any{prt.TextDocumentContentChangeEventWhole{Text: "let x = nope\n"}},
	}); err != nil {
		t.Fatal(err)
	}
	// Ranged change updates only the typo token: done through ranged event next.
	deadline := time.Now().Add(2 * time.Second)
	for {
		<-mu
		ok := false
		for _, p := range got {
			if p.Version != nil && int(*p.Version) == 2 && len(p.Diagnostics) == 1 && strings.Contains(p.Diagnostics[0].Message, "nope") {
				ok = true
			}
		}
		mu <- struct{}{}
		if ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for diagnostics: %+v", got)
		}
		time.Sleep(5 * time.Millisecond)
	}
	// Ensure no stale version 1 diagnostics overwrite version 2 afterwards.
	if err := handler.TextDocumentDidChange(ctx, &prt.DidChangeTextDocumentParams{
		TextDocument: prt.VersionedTextDocumentIdentifier{TextDocumentIdentifier: prt.TextDocumentIdentifier{URI: prt.DocumentUri(uri)}, Version: 3},
		ContentChanges: []any{prt.TextDocumentContentChangeEvent{
			Range: &prt.Range{Start: prt.Position{Line: 0, Character: 8}, End: prt.Position{Line: 0, Character: 12}},
			Text:  "1",
		}},
	}); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for {
		<-mu
		found := false
		for _, p := range got {
			if p.Version != nil && int(*p.Version) == 3 && len(p.Diagnostics) == 0 {
				found = true
			}
		}
		mu <- struct{}{}
		if found {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for clean version 3: %+v", got)
		}
		time.Sleep(5 * time.Millisecond)
	}
	// Closing publishes empty diagnostics without a version.
	if err := handler.TextDocumentDidClose(ctx, &prt.DidCloseTextDocumentParams{TextDocument: prt.TextDocumentIdentifier{URI: prt.DocumentUri(uri)}}); err != nil {
		t.Fatal(err)
	}
	<-mu
	last := got[len(got)-1]
	mu <- struct{}{}
	if len(last.Diagnostics) != 0 {
		t.Fatalf("expected clear on close: %+v", last)
	}
	// DidOpen version 1 stale timer must not publish after close.
	if err := handler.TextDocumentDidOpen(ctx, &prt.DidOpenTextDocumentParams{TextDocument: prt.TextDocumentItem{URI: prt.DocumentUri(uri), Version: 4, Text: "let z = 1\n"}}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
}

func TestCodeActionOverlapAndFiltering(t *testing.T) {
	dir := t.TempDir()
	ws := NewServer()
	doc := ws.ws.OpenDocument(pathToURI(filepath.Join(dir, "main.zd")), "let x = lenn\n", 1)
	r := doc.RangeFromOffsets(strings.Index(doc.Text, "lenn"), strings.Index(doc.Text, "lenn")+len("lenn"))
	actions := ws.CodeActions(doc, r, nil, nil)
	if len(actions) == 0 {
		t.Fatal("expected code action")
	}
	if actions[0].Kind == nil || *actions[0].Kind != prt.CodeActionKindQuickFix {
		t.Fatalf("unexpected kind: %+v", actions[0].Kind)
	}
	if actions := ws.CodeActions(doc, r, []prt.CodeActionKind{"refactor"}, nil); len(actions) != 0 {
		t.Fatalf("expected refactor filter to drop quickfixes: %+v", actions)
	}
}

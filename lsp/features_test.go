package lsp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tliron/glsp"
	prt "github.com/tliron/glsp/protocol_3_16"
)

func occurrencesNamed(a *Analysis, name string) []*Occurrence {
	var out []*Occurrence
	for _, o := range a.Occurrences {
		if o != nil && o.Name == name {
			out = append(out, o)
		}
	}
	return out
}

func TestImportCompletionReplacesWholePathPrefix(t *testing.T) {
	dir := t.TempDir()
	s := NewServer()
	doc := s.ws.OpenDocument(pathToURI(filepath.Join(dir, "main.zd")), "import \"std/f\"\n", 1)
	cursor := doc.OffsetToPosition(strings.Index(doc.Text, "std/f") + len("std/f"))
	list := s.Completion(doc, cursor)
	if list == nil {
		t.Fatal("expected completion list")
	}
	found := false
	for _, it := range list.Items {
		if it.Label != "std/fmt" {
			continue
		}
		found = true
		te, ok := it.TextEdit.(*prt.TextEdit)
		if !ok || te == nil {
			t.Fatalf("import completion missing *TextEdit: %#v", it.TextEdit)
		}
		start := doc.PositionToOffset(te.Range.Start)
		end := doc.PositionToOffset(te.Range.End)
		if got := doc.Text[start:end]; got != "std/f" {
			t.Fatalf("completion replaces %q, want %q", got, "std/f")
		}
		if te.NewText != "std/fmt" {
			t.Fatalf("new text = %q", te.NewText)
		}
	}
	if !found {
		t.Fatalf("expected std/fmt completion, got %+v", list.Items)
	}
}

func TestFromImportsScopesAndRename(t *testing.T) {
	dir := t.TempDir()
	libText := "pub let alpha = 1\nlet hidden = 2\npub let beta = 3\n"
	libPath := writeFile(t, dir, "lib.zd", libText)
	mainPath := filepath.Join(dir, "main.zd")
	mainText := `from "lib" import alpha, hidden, nope
let top = alpha
let f = fn(p) {
    let local = p
    let inner = fn() { return local + top }
    return inner
}
for (i := 0; i < 3; i++) {
    let loopVar = i
}
let after = loopVar
rec := fn(n) { if (n <= 0) { return 0 } return rec(n - 1) }
`
	s := NewServer()
	libURI := pathToURI(libPath)
	s.ws.OpenDocument(libURI, libText, 1)
	doc := s.ws.OpenDocument(pathToURI(mainPath), mainText, 1)

	report := s.ws.Diagnostics(doc)
	var joined strings.Builder
	for _, d := range report.Diagnostics {
		joined.WriteString(d.Message)
		joined.WriteString("\n")
	}
	for _, want := range []string{
		"no public export named hidden",
		"no export named nope",
		"identifier not found: loopVar",
	} {
		if !strings.Contains(joined.String(), want) {
			t.Errorf("diagnostics missing %q:\n%s", want, joined.String())
		}
	}
	foundPublicFix := false
	for _, fix := range report.Fixes {
		if strings.Contains(fix.Title, `Make "hidden" public`) {
			foundPublicFix = true
		}
	}
	if !foundPublicFix {
		t.Fatalf("missing make-public quick fix: %+v", report.Fixes)
	}

	a := s.ws.Analyze(doc)
	alphaOccs := occurrencesNamed(a, "alpha")
	if len(alphaOccs) != 2 {
		t.Fatalf("expected import + use occurrences for alpha, got %d", len(alphaOccs))
	}
	useAlpha := alphaOccs[1]
	if useAlpha.CanonicalSymbol() == nil || useAlpha.CanonicalSymbol().DefURI != libURI {
		t.Fatalf("alpha did not resolve to imported declaration: %+v", useAlpha.Symbol)
	}
	if got := useAlpha.CanonicalSymbol().DefStart; got != strings.Index(libText, "alpha") {
		t.Fatalf("alpha def start = %d, want %d", got, strings.Index(libText, "alpha"))
	}

	loopVarOccs := occurrencesNamed(a, "loopVar")
	if len(loopVarOccs) != 2 {
		t.Fatalf("expected 2 loopVar occurrences, got %d", len(loopVarOccs))
	}
	if loopVarOccs[1].Kind != OccReference || loopVarOccs[1].Symbol != nil {
		t.Fatalf("loopVar should be unresolved outside loop block: %+v", loopVarOccs[1])
	}

	localOccs := occurrencesNamed(a, "local")
	if len(localOccs) != 2 || localOccs[1].Symbol == nil || localOccs[1].Symbol.DefStart != localOccs[0].Start {
		t.Fatalf("local should resolve to declaration inside function: %+v", localOccs)
	}
	recOccs := occurrencesNamed(a, "rec")
	if len(recOccs) != 2 || recOccs[1].Symbol == nil || recOccs[1].Symbol.Kind != SymFunction {
		t.Fatalf("recursive top-level := function reference unresolved: %+v", recOccs)
	}

	// Completion inside the nested closure sees local, parameter and top-level
	// bindings, but not names that leaked out of the for body.
	insideClosure := strings.Index(mainText, "local + top") + 1
	list := s.Completion(doc, doc.OffsetToPosition(insideClosure))
	labels := map[string]bool{}
	for _, it := range list.Items {
		labels[it.Label] = true
	}
	for _, want := range []string{"local", "p", "top", "f"} {
		if !labels[want] {
			t.Errorf("completion inside closure missing %q", want)
		}
	}
	afterLoop := strings.Index(mainText, "let after") + len("let after = ")
	list = s.Completion(doc, doc.OffsetToPosition(afterLoop))
	labels = map[string]bool{}
	for _, it := range list.Items {
		labels[it.Label] = true
	}
	for _, unwanted := range []string{"loopVar", "i", "local"} {
		if labels[unwanted] {
			t.Errorf("completion outside scopes leaked %q", unwanted)
		}
	}

	// Rename from a use of a from-imported binding edits the source module
	// declaration and the import name plus use in the importing module.
	edit, err := s.Rename(doc, posOf(t, doc, "alpha", 1), "renamed_alpha")
	if err != nil {
		t.Fatal(err)
	}
	if got := len(edit.Changes[prt.DocumentUri(libURI)]); got != 1 {
		t.Fatalf("expected 1 edit in library, got %d: %+v", got, edit.Changes)
	}
	if got := len(edit.Changes[prt.DocumentUri(doc.URI)]); got != 2 {
		t.Fatalf("expected 2 edits in main (import + use), got %d: %+v", got, edit.Changes)
	}
}

func TestImportReadAndParseErrorDiagnostics(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "bad.zd", "let = 1\n")
	if err := os.Mkdir(filepath.Join(dir, "dir.zd"), 0o755); err != nil {
		t.Fatal(err)
	}
	s := NewServer()
	doc := s.ws.OpenDocument(pathToURI(filepath.Join(dir, "main.zd")),
		"import \"bad\" as bad\nimport \"dir\" as dir\n", 1)
	report := s.ws.Diagnostics(doc)
	var joined strings.Builder
	for _, d := range report.Diagnostics {
		joined.WriteString(d.Message)
		joined.WriteString("\n")
	}
	if !strings.Contains(joined.String(), "module bad has syntax errors") {
		t.Errorf("missing syntax error import diagnostic:\n%s", joined.String())
	}
	if !strings.Contains(joined.String(), "cannot read module dir") {
		t.Errorf("missing unreadable import diagnostic:\n%s", joined.String())
	}
}

func TestStdlibVirtualModuleFeatures(t *testing.T) {
	dir := t.TempDir()
	s := NewServer()
	doc := s.ws.OpenDocument(pathToURI(filepath.Join(dir, "main.zd")),
		"import \"std/fmt\" as fmt\nlet x = fmt.println\n", 1)
	report := s.ws.Diagnostics(doc)
	if len(report.Diagnostics) != 0 {
		t.Fatalf("expected clean stdlib diagnostics, got %+v", report.Diagnostics)
	}

	links := s.DocumentLinks(doc)
	if len(links) != 1 || links[0].Target == nil {
		t.Fatalf("expected stdlib document link, got %+v", links)
	}
	if got := string(*links[0].Target); got != "zod-stdlib:/fmt.zd" {
		t.Fatalf("stdlib link target = %q", got)
	}

	// Hover on the alias and on an exported member.
	h := s.Hover(doc, posOf(t, doc, "fmt", 1))
	if h == nil {
		t.Fatal("expected hover on alias")
	}
	if md := h.Contents.(prt.MarkupContent).Value; !strings.Contains(md, "Exports") || !strings.Contains(md, "println") {
		t.Fatalf("unexpected alias hover: %s", md)
	}
	h = s.Hover(doc, posOf(t, doc, "println", 0))
	if h == nil || !strings.Contains(h.Contents.(prt.MarkupContent).Value, "println") {
		t.Fatalf("expected member hover, got %+v", h)
	}

	// Definition jumps into the virtual stdlib document.
	locs := s.Definition(doc, posOf(t, doc, "println", 0))
	if len(locs) != 1 || locs[0].URI != prt.DocumentUri("zod-stdlib:/fmt.zd") {
		t.Fatalf("unexpected stdlib definition: %+v", locs)
	}

	// Member completion lists public stdlib exports.
	dotDoc := s.ws.OpenDocument(pathToURI(filepath.Join(dir, "dot.zd")),
		"import \"std/fmt\" as fmt\nlet y = fmt.\n", 1)
	cursor := dotDoc.OffsetToPosition(strings.Index(dotDoc.Text, "fmt.") + len("fmt."))
	list := s.Completion(dotDoc, cursor)
	labels := map[string]bool{}
	for _, it := range list.Items {
		labels[it.Label] = true
	}
	for _, want := range []string{"println", "printf", "sprintf"} {
		if !labels[want] {
			t.Errorf("stdlib member completion missing %q", want)
		}
	}

	// Stdlib symbols cannot be renamed, but a local import alias can.
	if _, err := s.PrepareRename(doc, posOf(t, doc, "println", 0)); err == nil {
		t.Fatal("expected PrepareRename to reject stdlib symbol")
	}
	if _, err := s.Rename(doc, posOf(t, doc, "println", 0), "p"); err == nil {
		t.Fatal("expected Rename to reject stdlib symbol")
	}
	edit, err := s.Rename(doc, posOf(t, doc, "fmt", 1), "f")
	if err != nil {
		t.Fatal(err)
	}
	if got := len(edit.Changes[prt.DocumentUri(doc.URI)]); got != 2 {
		t.Fatalf("expected alias declaration + use edits, got %d: %+v", got, edit.Changes)
	}
}

func TestHoverSkipsStringsAndComments(t *testing.T) {
	dir := t.TempDir()
	s := NewServer()
	text := "// len in comment\nlet s = \"len\"\n"
	doc := s.ws.OpenDocument(pathToURI(filepath.Join(dir, "main.zd")), text, 1)
	// First "len" is in the line comment, second inside the string literal.
	for i := 0; i < 2; i++ {
		if h := s.Hover(doc, posOf(t, doc, "len", i)); h != nil {
			t.Fatalf("hover %d inside comment/string = %+v, want nil", i, h)
		}
	}
	// A real keyword still hovers.
	kw := s.Hover(doc, doc.OffsetToPosition(strings.Index(text, "let")))
	if kw == nil || !strings.Contains(kw.Contents.(prt.MarkupContent).Value, "let") {
		t.Fatalf("expected keyword hover, got %+v", kw)
	}
}

func TestAssignScopingAndParseFailureResilience(t *testing.T) {
	dir := t.TempDir()
	s := NewServer()
	text := "let x = 1\nlet f = fn() {\n    x := 2\n    return x\n}\nlet y = x\n"
	doc := s.ws.OpenDocument(pathToURI(filepath.Join(dir, "assign.zd")), text, 1)

	a := s.ws.Analyze(doc)
	xOccs := occurrencesNamed(a, "x")
	if len(xOccs) != 4 {
		t.Fatalf("expected 4 x occurrences, got %d", len(xOccs))
	}
	topDecl, localDecl, localUse, topUse := xOccs[0], xOccs[1], xOccs[2], xOccs[3]
	if localDecl.Kind != OccDeclaration || localUse.Symbol == nil || localUse.Symbol.DefStart != localDecl.Start {
		t.Fatalf(":= inside function should declare a local x: decl=%+v use=%+v", localDecl, localUse)
	}
	if topUse.Symbol == nil || topUse.Symbol.DefStart != topDecl.Start {
		t.Fatalf("outer x should still resolve to top-level binding: %+v", topUse.Symbol)
	}

	// A document that fails to parse must still answer every feature request
	// without panicking.
	badURI := pathToURI(filepath.Join(dir, "bad.zd"))
	badText := "let = 1\nlet b = 2\n"
	bad := s.ws.OpenDocument(badURI, badText, 1)
	report := s.ws.Diagnostics(bad)
	if len(report.Diagnostics) == 0 {
		t.Fatal("expected parser diagnostics for malformed document")
	}
	pos := bad.OffsetToPosition(strings.Index(badText, "b"))
	_ = s.Hover(bad, pos)
	_ = s.Completion(bad, pos)
	_ = s.Definition(bad, pos)
	_ = s.References(bad, pos, true)
	_ = s.DocumentSymbols(bad)
	_ = s.SemanticTokens(bad)
	_ = s.SemanticTokensRange(bad, prt.Range{Start: prt.Position{}, End: pos})
	_ = s.FoldingRanges(bad)
	_ = s.DocumentLinks(bad)
	_ = s.SignatureHelp(bad, pos)
	_ = s.CodeActions(bad, prt.Range{Start: pos, End: pos}, nil, report.Diagnostics)
	_, _ = s.PrepareRename(bad, pos)
	_, _ = s.Rename(bad, pos, "b2")
}

func TestWorkspaceSymbolsPrepareRenameAndHandlers(t *testing.T) {
	dir := t.TempDir()
	s := NewServer()
	ctx := &glsp.Context{Notify: func(string, any) {}}
	res, err := s.handleInitialize(ctx, &prt.InitializeParams{
		RootURI: ptr(prt.DocumentUri(pathToURI(dir))),
	})
	if err != nil {
		t.Fatal(err)
	}
	initRes, ok := res.(prt.InitializeResult)
	if !ok {
		t.Fatalf("initialize result = %T", res)
	}
	if initRes.Capabilities.HoverProvider != true || initRes.Capabilities.RenameProvider == nil {
		t.Fatalf("unexpected capabilities: %+v", initRes.Capabilities)
	}
	if want, _ := filepath.Abs(dir); s.ws.Root() != want {
		t.Fatalf("workspace root = %q, want %q", s.ws.Root(), want)
	}
	handler := s.Handler()
	if handler.Initialize == nil || handler.TextDocumentHover == nil ||
		handler.TextDocumentRename == nil || handler.WorkspaceSymbol == nil {
		t.Fatal("handler missing core method")
	}

	mainURI := pathToURI(filepath.Join(dir, "main.zd"))
	mainText := "let foo = 1\nlet use = foo\nlet zbar = len(use)\nlet bar = 2\n"
	doc := s.ws.OpenDocument(mainURI, mainText, 1)
	s.ws.OpenDocument(pathToURI(filepath.Join(dir, "lib.zd")), "pub let bar2 = 3\n", 1)

	all, err := s.handleWorkspaceSymbol(ctx, &prt.WorkspaceSymbolParams{Query: ""})
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, sym := range all {
		names[sym.Name] = true
	}
	for _, want := range []string{"foo", "bar", "bar2", "zbar"} {
		if !names[want] {
			t.Errorf("workspace symbols missing %q: %+v", want, all)
		}
	}
	filtered, err := s.handleWorkspaceSymbol(ctx, &prt.WorkspaceSymbolParams{Query: "bar"})
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered) < 3 {
		t.Fatalf("filtered workspace symbols = %+v", filtered)
	}
	// Prefix matches sort before contains matches.
	if !strings.HasPrefix(filtered[0].Name, "bar") || filtered[len(filtered)-1].Name != "zbar" {
		t.Fatalf("unexpected workspace symbol ordering: %+v", filtered)
	}

	prep, err := s.PrepareRename(doc, posOf(t, doc, "foo", 0))
	if err != nil {
		t.Fatal(err)
	}
	rwp, ok := prep.(prt.RangeWithPlaceholder)
	if !ok || rwp.Placeholder != "foo" {
		t.Fatalf("unexpected prepare rename result: %#v", prep)
	}
	if _, err := s.PrepareRename(doc, posOf(t, doc, "len", 0)); err == nil {
		t.Fatal("expected builtin prepare rename to fail")
	}
	for _, bad := range []string{"1bad", "if", ""} {
		if _, err := s.Rename(doc, posOf(t, doc, "foo", 0), bad); err == nil {
			t.Errorf("Rename accepted invalid name %q", bad)
		}
	}

	pos := posOf(t, doc, "foo", 1)
	tdp := prt.TextDocumentPositionParams{
		TextDocument: prt.TextDocumentIdentifier{URI: prt.DocumentUri(mainURI)},
		Position:     pos,
	}
	if hover, err := s.handleHover(ctx, &prt.HoverParams{TextDocumentPositionParams: tdp}); err != nil || hover == nil {
		t.Fatalf("handler hover = %+v, err %v", hover, err)
	}
	if comp, err := s.handleCompletion(ctx, &prt.CompletionParams{TextDocumentPositionParams: tdp}); err != nil {
		t.Fatalf("handler completion err: %v", err)
	} else if list, ok := comp.(*prt.CompletionList); !ok || list == nil || len(list.Items) == 0 {
		t.Fatalf("handler completion = %#v", comp)
	}
	if def, err := s.handleDefinition(ctx, &prt.DefinitionParams{TextDocumentPositionParams: tdp}); err != nil || def == nil {
		t.Fatalf("handler definition = %+v, err %v", def, err)
	}
	refs, err := s.handleReferences(ctx, &prt.ReferenceParams{
		TextDocumentPositionParams: tdp,
		Context:                    prt.ReferenceContext{IncludeDeclaration: true},
	})
	if err != nil || len(refs) != 2 {
		t.Fatalf("handler references = %+v, err %v", refs, err)
	}
	syms, err := s.handleDocumentSymbols(ctx, &prt.DocumentSymbolParams{
		TextDocument: prt.TextDocumentIdentifier{URI: prt.DocumentUri(mainURI)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if ds, ok := syms.([]prt.DocumentSymbol); !ok || len(ds) == 0 {
		t.Fatalf("handler document symbols = %#v", syms)
	}
	rename, err := s.handleRename(ctx, &prt.RenameParams{TextDocumentPositionParams: tdp, NewName: "foo2"})
	if err != nil || rename == nil {
		t.Fatalf("handler rename = %+v, err %v", rename, err)
	}
	prepRes, err := s.handlePrepareRename(ctx, &prt.PrepareRenameParams{TextDocumentPositionParams: tdp})
	if err != nil || prepRes == nil {
		t.Fatalf("handler prepare rename = %#v, err %v", prepRes, err)
	}
	if _, err := s.handleDocumentLinks(ctx, &prt.DocumentLinkParams{
		TextDocument: prt.TextDocumentIdentifier{URI: prt.DocumentUri(mainURI)},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.handleFoldingRange(ctx, &prt.FoldingRangeParams{
		TextDocument: prt.TextDocumentIdentifier{URI: prt.DocumentUri(mainURI)},
	}); err != nil {
		t.Fatal(err)
	}
	stringsRange := prt.Range{
		Start: prt.Position{Line: 0, Character: 0},
		End:   prt.Position{Line: 3, Character: 0},
	}
	tokens, err := s.handleSemanticTokensFull(ctx, &prt.SemanticTokensParams{
		TextDocument: prt.TextDocumentIdentifier{URI: prt.DocumentUri(mainURI)},
	})
	if err != nil || tokens == nil || len(tokens.Data) == 0 {
		t.Fatalf("handler semantic tokens = %+v, err %v", tokens, err)
	}
	tokensRange, err := s.handleSemanticTokensRange(ctx, &prt.SemanticTokensRangeParams{
		TextDocument: prt.TextDocumentIdentifier{URI: prt.DocumentUri(mainURI)},
		Range:        stringsRange,
	})
	if err != nil {
		t.Fatal(err)
	}
	if tr, ok := tokensRange.(*prt.SemanticTokens); !ok || tr == nil || len(tr.Data) == 0 {
		t.Fatalf("handler semantic tokens range = %#v", tokensRange)
	}
	// Signature help inside len(use).
	sigPos := doc.OffsetToPosition(strings.Index(mainText, "len(") + len("len("))
	sig, err := s.handleSignatureHelp(ctx, &prt.SignatureHelpParams{
		TextDocumentPositionParams: prt.TextDocumentPositionParams{
			TextDocument: prt.TextDocumentIdentifier{URI: prt.DocumentUri(mainURI)},
			Position:     sigPos,
		},
	})
	if err != nil || sig == nil {
		t.Fatalf("handler signature help = %+v, err %v", sig, err)
	}

	// Code actions need a diagnostic; open a document with a typo.
	typoURI := pathToURI(filepath.Join(dir, "typo.zd"))
	typo := s.ws.OpenDocument(typoURI, "let x = lenn\n", 1)
	typoRange := typo.RangeFromOffsets(strings.Index(typo.Text, "lenn"), strings.Index(typo.Text, "lenn")+4)
	actions, err := s.handleCodeActions(ctx, &prt.CodeActionParams{
		TextDocument: prt.TextDocumentIdentifier{URI: prt.DocumentUri(typoURI)},
		Range:        typoRange,
		Context:      prt.CodeActionContext{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if as, ok := actions.([]prt.CodeAction); !ok || len(as) == 0 {
		t.Fatalf("handler code actions = %#v", actions)
	}

	// Nil params and unknown documents should be handled without panics.
	if _, err := s.handleHover(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.handleCompletion(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.handleRename(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.handleWorkspaceSymbol(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.handleSemanticTokensFull(ctx, nil); err != nil {
		t.Fatal(err)
	}
}

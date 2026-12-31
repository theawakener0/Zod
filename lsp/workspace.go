package lsp

import (
	"hash/fnv"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/theawakener0/Zod/ast"
	"github.com/theawakener0/Zod/compiler"
	lx "github.com/theawakener0/Zod/lexer"
	ps "github.com/theawakener0/Zod/parser"
	zstdlib "github.com/theawakener0/Zod/stdlib"
	prt "github.com/tliron/glsp/protocol_3_16"
)

// ModuleInfo is the cached, top-level view of an imported module: its source,
// parse result and declaration symbols. It deliberately does not recursively
// resolve imports, which keeps circular imports cheap and safe for editor
// features.
type ModuleInfo struct {
	Path        string
	URI         string
	Source      *Source
	Program     *ast.Program
	ParseErrors []ps.Error
	Exports     map[string]*Symbol
	All         map[string]*Symbol
	Decls       []*Symbol
	Err         string
}

func (m *ModuleInfo) ExportNames() []string {
	if m == nil {
		return nil
	}
	names := make([]string, 0, len(m.Exports))
	for name := range m.Exports {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (m *ModuleInfo) AllNames() []string {
	if m == nil {
		return nil
	}
	names := make([]string, 0, len(m.All))
	for name := range m.All {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

type moduleCacheEntry struct {
	hash uint64
	info *ModuleInfo
}

type analysisCacheEntry struct {
	doc *Document
	gen uint64
	a   *Analysis
}

// Workspace owns open documents, module resolution and the parse caches that
// all language features share.
type Workspace struct {
	mu      sync.RWMutex
	root    string
	docs    *Store
	modules map[string]*moduleCacheEntry
	gen     atomic.Uint64

	analysisMu sync.RWMutex
	analyses   map[string]*analysisCacheEntry
}

func NewWorkspace() *Workspace {
	return &Workspace{
		docs:     NewStore(),
		modules:  make(map[string]*moduleCacheEntry),
		analyses: make(map[string]*analysisCacheEntry),
	}
}

func (w *Workspace) Docs() *Store { return w.docs }

func (w *Workspace) Generation() uint64 { return w.gen.Load() }

func (w *Workspace) SetRoot(root string) {
	w.mu.Lock()
	w.root = root
	w.mu.Unlock()
	w.gen.Add(1)
}

func (w *Workspace) Root() string {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.root
}

// BaseDir is the module search base for a document: its own directory, then
// the workspace root, then the process working directory.
func (w *Workspace) BaseDir(doc *Document) string {
	if doc != nil && doc.Path != "" {
		return filepath.Dir(doc.Path)
	}
	if r := w.Root(); r != "" {
		return r
	}
	cwd, _ := os.Getwd()
	return cwd
}

func (w *Workspace) ResolveImport(baseDir, rawPath string) (string, error) {
	if abs, err := compiler.ResolveModulePath(baseDir, rawPath); err == nil {
		return abs, nil
	}
	// Unsaved/new files exist only as open editor buffers. Let imports resolve
	// against those paths too, so editing a just-created module works before
	// it is written to disk.
	if w != nil && rawPath != "" && !strings.HasPrefix(rawPath, "std/") {
		var candidates []string
		add := func(p string) {
			if p != "" {
				candidates = append(candidates, p)
				if !strings.HasSuffix(p, ".zd") {
					candidates = append(candidates, p+".zd")
				}
			}
		}
		if filepath.IsAbs(rawPath) {
			add(rawPath)
		} else {
			if baseDir != "" {
				add(filepath.Join(baseDir, rawPath))
			}
			if abs, err := filepath.Abs(rawPath); err == nil {
				add(abs)
			}
		}
		for _, cand := range candidates {
			if _, ok := w.docs.ByPath(cand); ok {
				if abs, err := filepath.Abs(cand); err == nil {
					return abs, nil
				}
				return filepath.Clean(cand), nil
			}
		}
	}
	return "", os.ErrNotExist
}

func hashString(s string) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(s))
	return h.Sum64()
}

func parseText(text string) (prog *ast.Program, perrs []ps.Error, panicked bool) {
	defer func() {
		if r := recover(); r != nil {
			prog = nil
			perrs = []ps.Error{{Message: "internal parser error"}}
			panicked = true
		}
	}()
	l := lx.New(text)
	p := ps.New(l)
	prog = p.ParseProgram()
	perrs = p.Diagnostics()
	return prog, perrs, false
}

// Module returns the cached metadata for an already-resolved module path.
// Open editor buffers overlay files on disk, so edits in a dependency are
// reflected without restarting the server.
func (w *Workspace) Module(path string) *ModuleInfo {
	if path == "" {
		return nil
	}
	var text string
	var readErr error
	if doc, ok := w.docs.ByPath(path); ok {
		text = doc.Source.Text
	} else {
		data, err := zstdlib.ReadFile(path)
		if err != nil {
			readErr = err
		} else {
			text = string(data)
		}
	}
	if readErr != nil {
		uri := moduleURI(path)
		return &ModuleInfo{
			Path:    path,
			URI:     uri,
			Exports: map[string]*Symbol{},
			All:     map[string]*Symbol{},
			Err:     readErr.Error(),
		}
	}
	h := hashString(text)
	w.mu.RLock()
	if e, ok := w.modules[path]; ok && e != nil && e.hash == h {
		info := e.info
		w.mu.RUnlock()
		return info
	}
	w.mu.RUnlock()

	src := NewSource(text)
	prog, perrs, _ := parseText(text)
	info := buildModuleInfo(path, moduleURI(path), src, prog, perrs)

	w.mu.Lock()
	w.modules[path] = &moduleCacheEntry{hash: h, info: info}
	w.mu.Unlock()
	return info
}

func moduleURI(path string) string {
	if zstdlib.IsVirtual(path) {
		return "zod-stdlib:/" + strings.TrimPrefix(path, zstdlib.VirtualPrefix)
	}
	return pathToURI(path)
}

func buildModuleInfo(path, uri string, src *Source, prog *ast.Program, perrs []ps.Error) *ModuleInfo {
	info := &ModuleInfo{
		Path:        path,
		URI:         uri,
		Source:      src,
		Program:     prog,
		ParseErrors: perrs,
		Exports:     map[string]*Symbol{},
		All:         map[string]*Symbol{},
	}
	if prog == nil {
		return info
	}
	for _, stmt := range prog.Statements {
		switch node := stmt.(type) {
		case *ast.LetStatement:
			if node == nil || node.Name == nil {
				continue
			}
			sym := makeDeclSymbol(uri, src, node.Name, node.Token.Pos.Offset, node.Value, node.Public, "let")
			info.All[sym.Name] = sym
			info.Decls = append(info.Decls, sym)
			if node.Public {
				info.Exports[sym.Name] = sym
			}
		case *ast.AssignStatement:
			if node == nil || node.Token.Literal != ":=" {
				continue
			}
			ident, ok := node.Left.(*ast.Identifier)
			if !ok {
				continue
			}
			sym := makeDeclSymbol(uri, src, ident, ident.Token.Pos.Offset, node.Value, node.Public, ":=")
			// The declaration token is := but the name is on the left.
			if !info.containsName(sym.Name) {
				info.All[sym.Name] = sym
				info.Decls = append(info.Decls, sym)
				if node.Public {
					info.Exports[sym.Name] = sym
				}
			}
		}
	}
	return info
}

func (m *ModuleInfo) containsName(name string) bool {
	_, ok := m.All[name]
	return ok
}

// makeDeclSymbol creates the symbol for a let / := declaration. tokenStart is
// the byte offset of let or := (or the identifier for :=), used to find the
// enclosing statement range.
func makeDeclSymbol(uri string, src *Source, name *ast.Identifier, tokenStart int, value ast.Expression, public bool, keyword string) *Symbol {
	nameStart := name.Token.Pos.Offset
	if nameStart < 0 {
		nameStart = 0
	}
	nameEnd := nameStart + len(name.Value)
	if nameEnd > len(src.Text) {
		nameEnd = len(src.Text)
	}
	stmtStart := prevPubStart(src, tokenStart)
	if tokenStart > stmtStart && tokenStart >= len(src.Text) {
		stmtStart = tokenStart
	}
	stmtEnd := scanStatementEnd(src, tokenStart)
	if stmtEnd < nameEnd {
		stmtEnd = nameEnd
	}
	kind := SymVariable
	detail := ""
	var params []string
	if fl, ok := value.(*ast.FunctionLiteral); ok && fl != nil {
		kind = SymFunction
		for _, p := range fl.Parameters {
			if p != nil {
				params = append(params, p.Value)
			}
		}
		detail = "fn " + name.Value + "(" + strings.Join(params, ", ") + ")"
	} else if keyword == ":=" {
		detail = name.Value + " := ..."
	} else {
		detail = "let " + name.Value
	}
	return &Symbol{
		Name:      name.Value,
		Kind:      kind,
		Detail:    detail,
		DefURI:    uri,
		DefStart:  nameStart,
		DefEnd:    nameEnd,
		DeclStart: stmtStart,
		DefRange:  src.RangeFromOffsets(nameStart, nameEnd),
		FullRange: src.RangeFromOffsets(stmtStart, stmtEnd),
		Public:    public,
		Params:    params,
		Renamable: true,
	}
}

// OpenDocument replaces the open snapshot for uri and bumps the generation.
func (w *Workspace) OpenDocument(uri, text string, version int32) *Document {
	d := w.docs.Set(uri, text, version)
	w.gen.Add(1)
	return d
}

func (w *Workspace) CloseDocument(uri string) {
	w.docs.Delete(uri)
	w.gen.Add(1)
}

// Analyze returns the cached analysis for doc. The cache invalidates on any
// document change or module overlay change via the workspace generation.
func (w *Workspace) Analyze(doc *Document) *Analysis {
	if doc == nil {
		return nil
	}
	gen := w.gen.Load()
	w.analysisMu.RLock()
	if e, ok := w.analyses[doc.URI]; ok && e != nil && e.doc == doc && e.gen == gen {
		a := e.a
		w.analysisMu.RUnlock()
		return a
	}
	w.analysisMu.RUnlock()

	a := analyzeDocument(w, doc)

	w.analysisMu.Lock()
	w.analyses[doc.URI] = &analysisCacheEntry{doc: doc, gen: gen, a: a}
	w.analysisMu.Unlock()
	return a
}

// AnalyzeURI looks up an open document and analyzes it.
func (w *Workspace) AnalyzeURI(uri string) (*Document, *Analysis, bool) {
	doc, ok := w.docs.Get(uri)
	if !ok {
		return nil, nil, false
	}
	return doc, w.Analyze(doc), true
}

func (w *Workspace) WorkspaceSymbols() []prt.SymbolInformation {
	var out []prt.SymbolInformation
	for _, doc := range w.docs.All() {
		a := w.Analyze(doc)
		for _, s := range a.Symbols {
			if s == nil || s.Synthetic || s.Name == "" {
				continue
			}
			kind := symbolKindForLSP(s)
			if s.EffectiveKind() == SymVariable || s.EffectiveKind() == SymFunction {
				kind = prt.SymbolKindVariable
				if s.EffectiveKind() == SymFunction {
					kind = prt.SymbolKindFunction
				}
			}
			out = append(out, prt.SymbolInformation{
				Name: s.Name,
				Kind: kind,
				Location: prt.Location{
					URI:   prt.DocumentUri(s.DefURI),
					Range: s.DefRange,
				},
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Location.URI < out[j].Location.URI
	})
	return out
}

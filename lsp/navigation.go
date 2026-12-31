package lsp

import (
	"fmt"
	"sort"
	"strings"

	"github.com/theawakener0/Zod/compiler"
	prt "github.com/tliron/glsp/protocol_3_16"
)

// Definition returns the declaration location for the symbol at pos.
func (s *Server) Definition(doc *Document, pos prt.Position) []prt.Location {
	if doc == nil {
		return nil
	}
	a := s.ws.Analyze(doc)
	if a == nil {
		return nil
	}
	offset := doc.PositionToOffset(pos)
	occ := a.OccurrenceAt(offset)
	if occ == nil {
		return nil
	}
	if occ.Import != nil && occ.Kind == OccImportPath {
		if occ.Import.Path != "" {
			uri := moduleURI(occ.Import.Path)
			return []prt.Location{{URI: prt.DocumentUri(uri), Range: prt.Range{}}}
		}
		return nil
	}
	if occ.Symbol != nil && occ.Symbol.Kind == SymModule {
		if occ.Symbol.ModulePath != "" {
			return []prt.Location{{URI: prt.DocumentUri(moduleURI(occ.Symbol.ModulePath)), Range: prt.Range{}}}
		}
	}
	sym := occ.CanonicalSymbol()
	if sym == nil || sym.Builtin || sym.DefURI == "" || strings.HasPrefix(sym.DefURI, "builtin:") {
		return nil
	}
	return []prt.Location{{
		URI:   prt.DocumentUri(sym.DefURI),
		Range: sym.DefRange,
	}}
}

func (s *Server) allOpenDocsIncluding(extra *Document) []*Document {
	docs := s.ws.Docs().All()
	if extra != nil {
		found := false
		for _, d := range docs {
			if d != nil && d.URI == extra.URI {
				found = true
				break
			}
		}
		if !found {
			docs = append(docs, extra)
		}
	}
	sort.Slice(docs, func(i, j int) bool {
		if docs[i] == nil {
			return false
		}
		if docs[j] == nil {
			return true
		}
		return docs[i].URI < docs[j].URI
	})
	return docs
}

func locationLess(a, b prt.Location) bool {
	if a.URI != b.URI {
		return a.URI < b.URI
	}
	if a.Range.Start.Line != b.Range.Start.Line {
		return a.Range.Start.Line < b.Range.Start.Line
	}
	if a.Range.Start.Character != b.Range.Start.Character {
		return a.Range.Start.Character < b.Range.Start.Character
	}
	if a.Range.End.Line != b.Range.End.Line {
		return a.Range.End.Line < b.Range.End.Line
	}
	return a.Range.End.Character < b.Range.End.Character
}

// References finds all occurrences of the symbol at pos in open documents.
func (s *Server) References(doc *Document, pos prt.Position, includeDeclaration bool) []prt.Location {
	if doc == nil {
		return nil
	}
	a := s.ws.Analyze(doc)
	if a == nil {
		return nil
	}
	occ := a.OccurrenceAt(doc.PositionToOffset(pos))
	if occ == nil {
		return nil
	}
	key := occ.CanonicalKey()
	if key == "" {
		return nil
	}
	canonical := occ.CanonicalSymbol()
	seen := make(map[string]bool)
	var out []prt.Location
	add := func(uri string, r prt.Range) {
		k := fmt.Sprintf("%s:%d:%d:%d:%d", uri, r.Start.Line, r.Start.Character, r.End.Line, r.End.Character)
		if seen[k] {
			return
		}
		seen[k] = true
		out = append(out, prt.Location{URI: prt.DocumentUri(uri), Range: r})
	}
	for _, d := range s.allOpenDocsIncluding(doc) {
		da := s.ws.Analyze(d)
		if da == nil {
			continue
		}
		for _, o := range da.Occurrences {
			if o == nil || o.Kind == OccImportPath {
				continue
			}
			if o.CanonicalKey() != key {
				continue
			}
			if !includeDeclaration && o.IsDeclaration() {
				continue
			}
			add(d.URI, o.Range)
		}
	}
	if includeDeclaration && canonical != nil && !canonical.Builtin &&
		canonical.DefURI != "" && !strings.HasPrefix(canonical.DefURI, "builtin:") {
		add(canonical.DefURI, canonical.DefRange)
	}
	sort.Slice(out, func(i, j int) bool { return locationLess(out[i], out[j]) })
	return out
}

func symbolRangeOffsets(a *Analysis, sym *Symbol) (int, int) {
	if a == nil || a.Source == nil || sym == nil {
		return 0, 0
	}
	start, end := a.Source.OffsetRange(sym.FullRange)
	if end <= start {
		start, end = sym.DefStart, sym.DefEnd
	}
	if start < 0 {
		start = 0
	}
	if end < start {
		end = start
	}
	if end > len(a.Source.Text) {
		end = len(a.Source.Text)
	}
	return start, end
}

// DocumentSymbols returns a hierarchical outline of declarations in doc.
func (s *Server) DocumentSymbols(doc *Document) []prt.DocumentSymbol {
	if doc == nil {
		return nil
	}
	a := s.ws.Analyze(doc)
	if a == nil {
		return nil
	}
	type node struct {
		sym      *Symbol
		start    int
		end      int
		children []*node
	}
	var nodes []*node
	for _, sym := range a.Symbols {
		if sym == nil || sym.Synthetic || sym.Builtin || sym.Name == "" {
			continue
		}
		if sym.DefURI != doc.URI {
			continue
		}
		start, end := symbolRangeOffsets(a, sym)
		nodes = append(nodes, &node{sym: sym, start: start, end: end})
	}
	sort.SliceStable(nodes, func(i, j int) bool {
		if nodes[i].start != nodes[j].start {
			return nodes[i].start < nodes[j].start
		}
		if nodes[i].end != nodes[j].end {
			return nodes[i].end > nodes[j].end
		}
		return nodes[i].sym.DefStart < nodes[j].sym.DefStart
	})
	var roots []*node
	for _, n := range nodes {
		var best *node
		for _, p := range nodes {
			if p == n || p.start > n.start || p.end < n.end {
				continue
			}
			if p.start == n.start && p.end == n.end {
				// Identical ranges should not nest; order wins.
				continue
			}
			if best == nil || (p.end-p.start) < (best.end-best.start) {
				best = p
			}
		}
		if best == nil {
			roots = append(roots, n)
		} else {
			best.children = append(best.children, n)
		}
	}
	var build func(list []*node) []prt.DocumentSymbol
	build = func(list []*node) []prt.DocumentSymbol {
		out := make([]prt.DocumentSymbol, 0, len(list))
		for _, n := range list {
			sym := n.sym
			full := a.Source.RangeFromOffsets(n.start, n.end)
			sel := sym.DefRange
			if sel == (prt.Range{}) && sym.DefEnd >= sym.DefStart {
				sel = a.Source.RangeFromOffsets(sym.DefStart, sym.DefEnd)
			}
			ds := prt.DocumentSymbol{
				Name:           sym.Name,
				Detail:         ptr(sym.EffectiveDetail()),
				Kind:           symbolKindForLSP(sym),
				Range:          full,
				SelectionRange: sel,
			}
			if len(n.children) > 0 {
				sort.SliceStable(n.children, func(i, j int) bool {
					return n.children[i].sym.DefStart < n.children[j].sym.DefStart
				})
				ds.Children = build(n.children)
			}
			out = append(out, ds)
		}
		return out
	}
	return build(roots)
}

// PrepareRename validates that the symbol at pos can be renamed and returns
// its range for the editor's inline rename box.
func (s *Server) PrepareRename(doc *Document, pos prt.Position) (any, error) {
	if doc == nil {
		return nil, fmt.Errorf("no document")
	}
	a := s.ws.Analyze(doc)
	if a == nil {
		return nil, fmt.Errorf("nothing to rename")
	}
	occ := a.OccurrenceAt(doc.PositionToOffset(pos))
	if occ == nil || occ.Kind == OccImportPath {
		return nil, fmt.Errorf("nothing to rename here")
	}
	sym := occ.CanonicalSymbol()
	if sym == nil {
		return nil, fmt.Errorf("cannot rename %q: symbol is unresolved", occ.Name)
	}
	if sym.Builtin {
		return nil, fmt.Errorf("cannot rename built-in %q", sym.Name)
	}
	if isStdlibSymbol(sym) {
		return nil, fmt.Errorf("cannot rename standard library symbol %q", sym.Name)
	}
	if !sym.Renamable {
		return nil, fmt.Errorf("cannot rename %q", sym.Name)
	}
	return prt.RangeWithPlaceholder{Range: occ.Range, Placeholder: sym.Name}, nil
}

// Rename produces a workspace edit renaming the symbol at pos to newName.
func (s *Server) Rename(doc *Document, pos prt.Position, newName string) (*prt.WorkspaceEdit, error) {
	if doc == nil {
		return nil, fmt.Errorf("no document")
	}
	if !validIdentifier(newName) {
		return nil, fmt.Errorf("invalid identifier %q", newName)
	}
	a := s.ws.Analyze(doc)
	if a == nil {
		return nil, fmt.Errorf("nothing to rename")
	}
	occ := a.OccurrenceAt(doc.PositionToOffset(pos))
	if occ == nil || occ.Kind == OccImportPath {
		return nil, fmt.Errorf("nothing to rename here")
	}
	sym := occ.CanonicalSymbol()
	if sym == nil {
		return nil, fmt.Errorf("cannot rename %q: symbol is unresolved", occ.Name)
	}
	if sym.Builtin {
		return nil, fmt.Errorf("cannot rename built-in %q", sym.Name)
	}
	if isStdlibSymbol(sym) {
		return nil, fmt.Errorf("cannot rename standard library symbol %q", sym.Name)
	}
	if !sym.Renamable {
		return nil, fmt.Errorf("cannot rename %q", sym.Name)
	}
	key := sym.Key()
	seen := make(map[string]bool)
	changes := make(map[prt.DocumentUri][]prt.TextEdit)
	addEdit := func(uri string, r prt.Range) {
		k := fmt.Sprintf("%s:%d:%d:%d:%d", uri, r.Start.Line, r.Start.Character, r.End.Line, r.End.Character)
		if seen[k] {
			return
		}
		seen[k] = true
		changes[prt.DocumentUri(uri)] = append(changes[prt.DocumentUri(uri)], prt.TextEdit{Range: r, NewText: newName})
	}
	if sym.DefURI != "" && sym.DefStart >= 0 && !strings.HasPrefix(sym.DefURI, "builtin:") {
		r := sym.DefRange
		if r == (prt.Range{}) {
			if src := sourceForURI(s, sym.DefURI, doc); src != nil {
				r = src.RangeFromOffsets(sym.DefStart, sym.DefEnd)
			}
		}
		addEdit(sym.DefURI, r)
	}
	for _, d := range s.allOpenDocsIncluding(doc) {
		da := s.ws.Analyze(d)
		if da == nil {
			continue
		}
		for _, o := range da.Occurrences {
			if o == nil || o.Kind == OccImportPath {
				continue
			}
			if o.CanonicalKey() != key {
				continue
			}
			addEdit(d.URI, o.Range)
		}
	}
	for uri := range changes {
		edits := changes[uri]
		sort.SliceStable(edits, func(i, j int) bool {
			a, b := edits[i].Range, edits[j].Range
			if a.Start.Line != b.Start.Line {
				return a.Start.Line < b.Start.Line
			}
			if a.Start.Character != b.Start.Character {
				return a.Start.Character < b.Start.Character
			}
			if a.End.Line != b.End.Line {
				return a.End.Line < b.End.Line
			}
			return a.End.Character < b.End.Character
		})
		changes[uri] = edits
	}
	return &prt.WorkspaceEdit{Changes: changes}, nil
}

func isStdlibSymbol(sym *Symbol) bool {
	if sym == nil {
		return false
	}
	if strings.HasPrefix(sym.DefURI, "zod-stdlib:") {
		return true
	}
	if p, ok := uriToPath(sym.DefURI); ok && compiler.IsStdlibPath(p) {
		return true
	}
	return false
}

func sourceForURI(s *Server, uri string, current *Document) *Source {
	if current != nil && current.URI == uri {
		return current.Source
	}
	if d, ok := s.ws.Docs().Get(uri); ok && d != nil {
		return d.Source
	}
	if p, ok := uriToPath(uri); ok {
		if m := s.ws.Module(p); m != nil {
			return m.Source
		}
	}
	return nil
}

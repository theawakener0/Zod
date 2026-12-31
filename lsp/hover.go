package lsp

import (
	"path/filepath"
	"strings"

	prt "github.com/tliron/glsp/protocol_3_16"
)

// wordAt returns the identifier-like word touching offset, preferring the
// identifier that contains or ends immediately before the cursor.
func wordAt(text string, offset int) (word string, start, end int) {
	if offset < 0 {
		offset = 0
	}
	if offset > len(text) {
		offset = len(text)
	}
	inIdent := func(i int) bool {
		return i >= 0 && i < len(text) && isIdentByte(text[i])
	}
	var s, e int
	switch {
	case inIdent(offset):
		s = offset
		e = offset + 1
	case offset > 0 && inIdent(offset-1):
		s = offset - 1
		e = offset
	default:
		return "", offset, offset
	}
	for s > 0 && inIdent(s-1) {
		s--
	}
	for e < len(text) && inIdent(e) {
		e++
	}
	return text[s:e], s, e
}

// Hover returns documentation for the symbol at pos.
func (s *Server) Hover(doc *Document, pos prt.Position) *prt.Hover {
	if doc == nil {
		return nil
	}
	a := s.ws.Analyze(doc)
	if a == nil {
		return nil
	}
	offset := doc.PositionToOffset(pos)
	if occ := a.OccurrenceAt(offset); occ != nil {
		if occ.Symbol != nil {
			md := occ.Symbol.Markdown()
			if md == "" {
				return nil
			}
			return &prt.Hover{
				Contents: prt.MarkupContent{Kind: prt.MarkupKindMarkdown, Value: md},
				Range:    ptr(occ.Range),
			}
		}
		if occ.Import != nil && occ.Kind == OccImportPath {
			imp := occ.Import
			if imp.Module == nil {
				return nil
			}
			name := strings.TrimSuffix(filepath.Base(imp.Module.Path), ".zd")
			sym := &Symbol{
				Name:       name,
				Kind:       SymModule,
				RawPath:    imp.RawPath,
				ModulePath: imp.Path,
				Module:     imp.Module,
			}
			md := sym.Markdown()
			if md == "" {
				return nil
			}
			return &prt.Hover{
				Contents: prt.MarkupContent{Kind: prt.MarkupKindMarkdown, Value: md},
				Range:    ptr(occ.Range),
			}
		}
		// An unresolved property or identifier should not fall through to a
		// same-named keyword/builtin elsewhere in the language.
		return nil
	}
	if offsetInCommentOrString(doc.Text, offset) {
		return nil
	}
	word, start, end := wordAt(doc.Text, offset)
	if word == "" {
		return nil
	}
	if keywordSet[word] || word == "as" {
		return &prt.Hover{
			Contents: prt.MarkupContent{Kind: prt.MarkupKindMarkdown, Value: keywordMarkdown(word)},
			Range:    ptr(doc.RangeFromOffsets(start, end)),
		}
	}
	if sym, ok := builtinSymbols[word]; ok {
		return &prt.Hover{
			Contents: prt.MarkupContent{Kind: prt.MarkupKindMarkdown, Value: sym.Markdown()},
			Range:    ptr(doc.RangeFromOffsets(start, end)),
		}
	}
	return nil
}

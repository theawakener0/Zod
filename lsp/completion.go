package lsp

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	obj "github.com/theawakener0/Zod/object"
	zstdlib "github.com/theawakener0/Zod/stdlib"
	prt "github.com/tliron/glsp/protocol_3_16"
)

// Completion returns context-aware completions at pos.
func (s *Server) Completion(doc *Document, pos prt.Position) *prt.CompletionList {
	list := &prt.CompletionList{}
	if doc == nil {
		return list
	}
	a := s.ws.Analyze(doc)
	if a == nil {
		return list
	}
	offset := doc.PositionToOffset(pos)

	// Inside an import string: offer stdlib modules and sibling .zd files.
	if pathPrefix, prefixStart, ok := importStringPrefix(doc, offset); ok {
		return s.importPathCompletion(doc, pathPrefix, prefixStart, offset)
	}

	// After a dot on a known module alias: offer its public exports.
	if dotPos, ok := memberCompletionDot(doc.Text, offset); ok {
		end := dotPos
		for end > 0 && (doc.Text[end-1] == ' ' || doc.Text[end-1] == '\t') {
			end--
		}
		wordStart := end
		for wordStart > 0 && isIdentByte(doc.Text[wordStart-1]) {
			wordStart--
		}
		base := doc.Text[wordStart:end]
		if base != "" {
			if sym := a.ScopeAt(offset).lookup(base); sym != nil {
				if sym.Kind == SymModule {
					mod := sym.Module
					if mod == nil && sym.ModulePath != "" {
						mod = s.ws.Module(sym.ModulePath)
					}
					if mod != nil {
						return moduleMemberCompletion(mod)
					}
				}
			}
		}
		return list
	}

	items := make([]prt.CompletionItem, 0, 64)
	seen := make(map[string]bool)
	for _, sym := range a.VisibleSymbols(offset) {
		if sym == nil || sym.Name == "" || seen[sym.Name] {
			continue
		}
		seen[sym.Name] = true
		kind := symbolKindForCompletion(sym)
		item := prt.CompletionItem{
			Label:  sym.Name,
			Kind:   ptr(kind),
			Detail: ptr(sym.EffectiveDetail()),
			Documentation: prt.MarkupContent{
				Kind:  prt.MarkupKindMarkdown,
				Value: sym.Markdown(),
			},
			SortText: ptr("0" + sym.Name),
		}
		items = append(items, item)
	}
	for _, name := range builtinNames(false) {
		if seen[name] {
			continue
		}
		seen[name] = true
		sym := builtinSymbols[name]
		items = append(items, prt.CompletionItem{
			Label:  name,
			Kind:   ptr(prt.CompletionItemKindFunction),
			Detail: ptr(sym.Detail),
			Documentation: prt.MarkupContent{
				Kind:  prt.MarkupKindMarkdown,
				Value: sym.Markdown(),
			},
			SortText: ptr("1" + name),
		})
	}
	for _, kw := range zodKeywords {
		if seen[kw] {
			continue
		}
		seen[kw] = true
		items = append(items, prt.CompletionItem{
			Label:  kw,
			Kind:   ptr(prt.CompletionItemKindKeyword),
			Detail: ptr("keyword"),
			Documentation: prt.MarkupContent{
				Kind:  prt.MarkupKindMarkdown,
				Value: keywordMarkdown(kw),
			},
			SortText: ptr("2" + kw),
		})
	}
	list.Items = items
	return list
}

func moduleMemberCompletion(mod *ModuleInfo) *prt.CompletionList {
	list := &prt.CompletionList{}
	if mod == nil {
		return list
	}
	names := mod.ExportNames()
	items := make([]prt.CompletionItem, 0, len(names))
	for _, name := range names {
		sym := mod.Exports[name]
		if sym == nil {
			continue
		}
		items = append(items, prt.CompletionItem{
			Label:  name,
			Kind:   ptr(symbolKindForCompletion(sym)),
			Detail: ptr(sym.EffectiveDetail()),
			Documentation: prt.MarkupContent{
				Kind:  prt.MarkupKindMarkdown,
				Value: sym.Markdown(),
			},
			SortText: ptr("0" + name),
		})
	}
	list.Items = items
	return list
}

// importStringPrefix reports whether the cursor is inside the string literal
// of an import/from statement and returns the path text typed so far along
// with the byte offset where that path text starts.
func importStringPrefix(doc *Document, offset int) (string, int, bool) {
	if doc == nil {
		return "", 0, false
	}
	if offset < 0 {
		offset = 0
	}
	if offset > len(doc.Text) {
		offset = len(doc.Text)
	}
	lineStart := doc.LineStart(doc.LineOfOffset(offset))
	line := doc.Text[lineStart:offset]
	trimmed := strings.TrimLeft(line, " \t")
	if !(strings.HasPrefix(trimmed, "import ") || strings.HasPrefix(trimmed, "from ")) {
		return "", 0, false
	}
	if strings.HasPrefix(trimmed, "from ") {
		// Only the path string, before the import keyword.
		if idx := strings.Index(trimmed, " import "); idx >= 0 {
			trimmed = trimmed[:idx]
		}
	}
	quoteCount := 0
	lastQuote := -1
	escaped := false
	for i := 0; i < len(trimmed); i++ {
		if escaped {
			escaped = false
			continue
		}
		if trimmed[i] == '\\' {
			escaped = true
			continue
		}
		if trimmed[i] == '"' {
			quoteCount++
			lastQuote = i
		}
	}
	if quoteCount == 0 || quoteCount%2 == 0 || lastQuote < 0 {
		return "", 0, false
	}
	prefix := trimmed[lastQuote+1:]
	return prefix, offset - len(prefix), true
}

func memberCompletionDot(text string, offset int) (int, bool) {
	if offset < 0 {
		offset = 0
	}
	if offset > len(text) {
		offset = len(text)
	}
	i := offset
	for i > 0 && isIdentByte(text[i-1]) {
		i--
	}
	// Allow spaces around the dot, which some people write.
	j := i
	for j > 0 && (text[j-1] == ' ' || text[j-1] == '\t') {
		j--
	}
	if j > 0 && text[j-1] == '.' {
		return j - 1, true
	}
	return 0, false
}

func (s *Server) importPathCompletion(doc *Document, prefix string, prefixStart, cursor int) *prt.CompletionList {
	list := &prt.CompletionList{}
	seen := make(map[string]bool)
	replace := doc.RangeFromOffsets(prefixStart, cursor)
	add := func(label, detail, markdown string, kind prt.CompletionItemKind) {
		if label == "" || seen[label] {
			return
		}
		seen[label] = true
		item := prt.CompletionItem{
			Label:  label,
			Kind:   ptr(kind),
			Detail: ptr(detail),
			// Replace the whole path prefix; clients do not treat '/' as
			// part of a word inside a string literal.
			TextEdit: &prt.TextEdit{Range: replace, NewText: label},
		}
		if markdown != "" {
			item.Documentation = prt.MarkupContent{Kind: prt.MarkupKindMarkdown, Value: markdown}
		}
		list.Items = append(list.Items, item)
	}
	for _, name := range zstdlib.ModuleNames() {
		label := "std/" + name
		md := ""
		if td, ok := obj.ModuleDoc(name); ok {
			md = topicMarkdown(td)
		}
		add(label, "standard library module", md, prt.CompletionItemKindModule)
	}
	dir := s.ws.BaseDir(doc)
	if dir != "" {
		if entries, err := os.ReadDir(dir); err == nil {
			var files []string
			for _, e := range entries {
				if e.IsDir() || !strings.HasSuffix(e.Name(), ".zd") {
					continue
				}
				files = append(files, e.Name())
			}
			sort.Strings(files)
			for _, name := range files {
				base := strings.TrimSuffix(name, ".zd")
				label := "./" + base
				// If the user started with a directory prefix, keep it.
				if slash := strings.LastIndex(prefix, "/"); slash >= 0 {
					dirPart := prefix[:slash+1]
					if dirPart != "./" {
						label = dirPart + base
					}
				}
				add(label, filepath.Base(name), "", prt.CompletionItemKindFile)
			}
		}
	}
	return list
}

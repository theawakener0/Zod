package lsp

import (
	"sort"

	prt "github.com/tliron/glsp/protocol_3_16"
)

// FoldingRanges computes brace/delimiter, import and comment folding regions.
func (s *Server) FoldingRanges(doc *Document) []prt.FoldingRange {
	if doc == nil {
		return nil
	}
	src := doc.Source
	text := src.Text
	seen := make(map[[2]int]bool)
	var out []prt.FoldingRange
	addRange := func(startLine, endLine int, kind *string) {
		if startLine < 0 || endLine <= startLine || endLine >= src.LineCount() {
			return
		}
		key := [2]int{startLine, endLine}
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, prt.FoldingRange{
			StartLine: prt.UInteger(startLine),
			EndLine:   prt.UInteger(endLine),
			Kind:      kind,
		})
	}

	// Delimiter-based folding for braces, brackets and parentheses.
	type opener struct {
		ch   byte
		line int
	}
	var stack []opener
	for i := 0; i < len(text); {
		c := text[i]
		switch c {
		case '"':
			i = scanStringEnd(text, i)
			continue
		case '/':
			if i+1 < len(text) && text[i+1] == '/' {
				i += 2
				for i < len(text) && text[i] != '\n' {
					i++
				}
				continue
			}
			if i+1 < len(text) && text[i+1] == '*' {
				i += 2
				for i+1 < len(text) && !(text[i] == '*' && text[i+1] == '/') {
					i++
				}
				if i+1 < len(text) {
					i += 2
				} else {
					i = len(text)
				}
				continue
			}
		case '{', '[', '(':
			stack = append(stack, opener{ch: c, line: src.LineOfOffset(i)})
		case '}', ']', ')':
			if len(stack) > 0 {
				top := stack[len(stack)-1]
				if (top.ch == '{' && c == '}') || (top.ch == '[' && c == ']') || (top.ch == '(' && c == ')') {
					stack = stack[:len(stack)-1]
					endLine := src.LineOfOffset(i)
					if endLine > top.line {
						addRange(top.line, endLine, nil)
					}
				}
			}
		}
		i++
	}

	// Comment folding: block comments and consecutive line comments.
	comments := scanComments(text)
	commentKind := string(prt.FoldingRangeKindComment)
	for i := 0; i < len(comments); {
		c := comments[i]
		startLine := src.LineOfOffset(c.Start)
		endLine := src.LineOfOffset(c.End)
		if c.Block {
			if endLine > startLine {
				addRange(startLine, endLine, &commentKind)
			}
			i++
			continue
		}
		// Merge consecutive comment-only line comments into one fold.
		lastEnd := endLine
		j := i + 1
		if isCommentOnlyLine(src.LineText(startLine)) {
			for j < len(comments) {
				n := comments[j]
				if n.Block {
					break
				}
				ns := src.LineOfOffset(n.Start)
				if ns > lastEnd+1 || !isCommentOnlyLine(src.LineText(ns)) {
					break
				}
				lastEnd = src.LineOfOffset(n.End)
				j++
			}
		}
		if lastEnd > startLine {
			addRange(startLine, lastEnd, &commentKind)
		}
		i = j
	}

	// Import block folding: consecutive import/from statements.
	importKind := string(prt.FoldingRangeKindImports)
	importStart := -1
	importEnd := -1
	flushImports := func() {
		if importStart >= 0 && importEnd > importStart {
			addRange(importStart, importEnd, &importKind)
		}
		importStart, importEnd = -1, -1
	}
	for line := 0; line < src.LineCount(); line++ {
		trimmed := trimSpace(src.LineText(line))
		if trimmed == "" {
			continue
		}
		if hasImportPrefix(trimmed) {
			if importStart < 0 {
				importStart = line
			}
			importEnd = line
		} else {
			flushImports()
		}
	}
	flushImports()

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].StartLine != out[j].StartLine {
			return out[i].StartLine < out[j].StartLine
		}
		return out[i].EndLine < out[j].EndLine
	})
	return out
}

func trimSpace(s string) string {
	start := 0
	for start < len(s) && (s[start] == ' ' || s[start] == '\t' || s[start] == '\r') {
		start++
	}
	end := len(s)
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\r') {
		end--
	}
	return s[start:end]
}

func isCommentOnlyLine(s string) bool {
	t := trimSpace(s)
	return len(t) >= 2 && t[0] == '/' && t[1] == '/'
}

func hasImportPrefix(s string) bool {
	return len(s) >= 6 && (s[:6] == "import" && (len(s) == 6 || s[6] == ' ' || s[6] == '\t')) ||
		len(s) >= 4 && (s[:4] == "from" && (len(s) == 4 || s[4] == ' ' || s[4] == '\t'))
}

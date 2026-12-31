package lsp

// CommentInfo records a source comment. The language lexer skips comments, so
// editor features that display or fold them scan them separately.
type CommentInfo struct {
	Start int
	End   int
	Block bool
}

// scanStringEnd scans from the opening quote at quotePos and returns the byte
// offset just past the closing quote (or len(text) if unterminated).
func scanStringEnd(text string, quotePos int) int {
	if quotePos < 0 {
		quotePos = 0
	}
	if quotePos >= len(text) || text[quotePos] != '"' {
		return quotePos
	}
	for i := quotePos + 1; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return len(text)
}

// scanStatementEnd finds the end of the statement that starts at start,
// treating nested braces, brackets, parentheses, strings and comments
// correctly. It is used for declaration symbol ranges and quick fixes.
func scanStatementEnd(src *Source, start int) int {
	text := src.Text
	if start < 0 {
		start = 0
	}
	if start >= len(text) {
		return len(text)
	}
	depth := 0
	for i := start; i < len(text); {
		c := text[i]
		switch c {
		case '"':
			i = scanStringEnd(text, i)
			continue
		case '/':
			if i+1 < len(text) && text[i+1] == '/' {
				j := i + 2
				for j < len(text) && text[j] != '\n' {
					j++
				}
				i = j
				continue
			}
			if i+1 < len(text) && text[i+1] == '*' {
				j := i + 2
				for j+1 < len(text) && !(text[j] == '*' && text[j+1] == '/') {
					j++
				}
				if j+1 < len(text) {
					j += 2
				} else {
					j = len(text)
				}
				i = j
				continue
			}
		case '{', '(', '[':
			depth++
		case '}', ')', ']':
			if depth > 0 {
				depth--
			}
		case '\n':
			if depth == 0 {
				return i
			}
		case ';':
			if depth == 0 {
				return i
			}
		}
		i++
	}
	return len(text)
}

// prevPubStart returns the start offset of a `pub` keyword immediately before
// start when one is present, so declaration ranges/fixes include it.
func prevPubStart(src *Source, start int) int {
	text := src.Text
	if start > len(text) {
		start = len(text)
	}
	i := start
	for i > 0 && (text[i-1] == ' ' || text[i-1] == '\t') {
		i--
	}
	if i >= 3 && text[i-3:i] == "pub" {
		if i-3 == 0 || !isIdentByte(text[i-4]) {
			return i - 3
		}
	}
	return start
}

// scanComments collects comments in source order, skipping string literals.
func scanComments(text string) []CommentInfo {
	var out []CommentInfo
	for i := 0; i < len(text); {
		switch {
		case text[i] == '"':
			i = scanStringEnd(text, i)
		case i+1 < len(text) && text[i] == '/' && text[i+1] == '/':
			start := i
			i += 2
			for i < len(text) && text[i] != '\n' && text[i] != '\r' {
				i++
			}
			out = append(out, CommentInfo{Start: start, End: i})
		case i+1 < len(text) && text[i] == '/' && text[i+1] == '*':
			start := i
			i += 2
			for i+1 < len(text) && !(text[i] == '*' && text[i+1] == '/') {
				i++
			}
			if i+1 < len(text) {
				i += 2
			} else {
				i = len(text)
			}
			out = append(out, CommentInfo{Start: start, End: i, Block: true})
		default:
			i++
		}
	}
	return out
}

// offsetInCommentOrString reports whether offset lies inside a string literal
// or a comment. It is used to keep keyword/builtin hover from firing on text
// that only looks like an identifier.
func offsetInCommentOrString(text string, offset int) bool {
	if offset < 0 {
		return false
	}
	if offset > len(text) {
		offset = len(text)
	}
	for i := 0; i < len(text) && i <= offset; {
		switch {
		case text[i] == '"':
			end := scanStringEnd(text, i)
			if offset > i && offset < end {
				return true
			}
			if end <= i {
				return false
			}
			i = end
		case i+1 < len(text) && text[i] == '/' && text[i+1] == '/':
			start := i
			i += 2
			for i < len(text) && text[i] != '\n' {
				i++
			}
			if offset >= start && offset < i {
				return true
			}
		case i+1 < len(text) && text[i] == '/' && text[i+1] == '*':
			start := i
			i += 2
			for i+1 < len(text) && !(text[i] == '*' && text[i+1] == '/') {
				i++
			}
			if i+1 < len(text) {
				i += 2
			} else {
				i = len(text)
			}
			if offset >= start && offset < i {
				return true
			}
		default:
			i++
		}
	}
	return false
}

// matchDelimiter returns the byte offset just past the delimiter that closes
// the one at open, or limit if it is unmatched. Strings and comments are
// skipped so braces inside them do not count.
func matchDelimiter(text string, open int, openCh, closeCh byte) int {
	if open < 0 || open >= len(text) || text[open] != openCh {
		return open
	}
	depth := 0
	for i := open; i < len(text); {
		c := text[i]
		switch c {
		case '"':
			i = scanStringEnd(text, i)
			continue
		case '/':
			if i+1 < len(text) && text[i+1] == '/' {
				j := i + 2
				for j < len(text) && text[j] != '\n' {
					j++
				}
				i = j
				continue
			}
			if i+1 < len(text) && text[i+1] == '*' {
				j := i + 2
				for j+1 < len(text) && !(text[j] == '*' && text[j+1] == '/') {
					j++
				}
				if j+1 < len(text) {
					j += 2
				} else {
					j = len(text)
				}
				i = j
				continue
			}
		case openCh:
			depth++
		case closeCh:
			depth--
			if depth == 0 {
				return i + 1
			}
		}
		i++
	}
	return len(text)
}

// matchingBraceEnd returns the end offset of the brace block that starts at
// open, or len(text).
func matchingBraceEnd(text string, open int) int {
	if open < 0 || open >= len(text) || text[open] != '{' {
		return open
	}
	return matchDelimiter(text, open, '{', '}')
}

// matchingParenEnd returns the end offset of the parenthesised group that
// starts at open, or len(text).
func matchingParenEnd(text string, open int) int {
	if open < 0 || open >= len(text) || text[open] != '(' {
		return open
	}
	return matchDelimiter(text, open, '(', ')')
}

package lsp

import (
	"sort"

	lx "github.com/theawakener0/Zod/lexer"
	tk "github.com/theawakener0/Zod/token"
	prt "github.com/tliron/glsp/protocol_3_16"
)

// Semantic token legend. glsp deliberately keeps these as plain strings, so
// the indices below are the wire contract shared with the client.
var semanticTokenTypes = []string{
	"namespace",
	"function",
	"variable",
	"parameter",
	"property",
	"keyword",
	"string",
	"number",
	"comment",
}

var semanticTokenModifiers = []string{
	"declaration",
	"defaultLibrary",
	"modification",
}

const (
	semNamespace = iota
	semFunction
	semVariable
	semParameter
	semProperty
	semKeyword
	semString
	semNumber
	semComment
)

func semanticLegend() prt.SemanticTokensLegend {
	return prt.SemanticTokensLegend{
		TokenTypes:     append([]string(nil), semanticTokenTypes...),
		TokenModifiers: append([]string(nil), semanticTokenModifiers...),
	}
}

type semToken struct {
	line, char, length int
	typ                int
	mods               int
}

// SemanticTokens returns semantic tokens for the whole document.
func (s *Server) SemanticTokens(doc *Document) *prt.SemanticTokens {
	if doc == nil {
		return &prt.SemanticTokens{Data: []prt.UInteger{}}
	}
	a := s.ws.Analyze(doc)
	if a == nil {
		return &prt.SemanticTokens{Data: []prt.UInteger{}}
	}
	src := doc.Source
	text := src.Text

	occByStart := make(map[int]*Occurrence, len(a.Occurrences))
	for _, o := range a.Occurrences {
		if o != nil {
			if _, exists := occByStart[o.Start]; !exists {
				occByStart[o.Start] = o
			}
		}
	}

	var tokens []semToken
	addToken := func(start, end, typ, mods int) {
		if start < 0 {
			start = 0
		}
		if end > len(text) {
			end = len(text)
		}
		if end <= start {
			return
		}
		// Semantic tokens are single-line; split tokens that span lines
		// (multi-line strings and block comments) into per-line pieces.
		for start < end {
			sp := src.OffsetToPosition(start)
			line := int(sp.Line)
			lineEnd := src.LineEnd(line)
			segEnd := end
			if segEnd > lineEnd {
				segEnd = lineEnd
			}
			if segEnd > start {
				ep := src.OffsetToPosition(segEnd)
				length := int(ep.Character - sp.Character)
				if length > 0 {
					tokens = append(tokens, semToken{
						line: line, char: int(sp.Character), length: length, typ: typ, mods: mods,
					})
				}
			}
			if line+1 >= src.LineCount() {
				return
			}
			next := src.LineStart(line + 1)
			if next <= start || next >= end {
				return
			}
			start = next
		}
	}

	l := lx.New(text)
	for {
		tok := l.NextToken()
		if tok.Type == tk.EOF {
			break
		}
		start := tok.Pos.Offset
		if start < 0 {
			continue
		}
		switch tok.Type {
		case tk.IDENT:
			end := start + len(tok.Literal)
			occ := occByStart[start]
			typ := semVariable
			mods := 0
			if occ != nil {
				if occ.IsDeclaration() {
					mods |= 1 << 0
				}
				if occ.IsWrite {
					mods |= 1 << 2
				}
				sym := occ.Symbol
				if sym == nil {
					// Unresolved or missing property: still classify by kind.
					typ = semVariable
				} else {
					switch sym.EffectiveKind() {
					case SymFunction:
						typ = semFunction
					case SymModule:
						typ = semNamespace
					case SymParameter:
						typ = semParameter
					case SymBuiltin:
						typ = semFunction
						mods |= 1 << 1
					default:
						typ = semVariable
					}
					if sym.Builtin {
						mods |= 1 << 1
					}
				}
				if occ.Kind == OccProperty && typ == semVariable {
					typ = semProperty
				}
			} else if keywordSet[tok.Literal] || tok.Literal == "as" {
				typ = semKeyword
			} else if _, ok := builtinSymbols[tok.Literal]; ok {
				typ = semFunction
				mods |= 1 << 1
			}
			addToken(start, end, typ, mods)
		case tk.STRING:
			end := scanStringEnd(text, start)
			addToken(start, end, semString, 0)
		case tk.INT, tk.FLOAT:
			end := start + len(tok.Literal)
			addToken(start, end, semNumber, 0)
		case tk.FUNCTION, tk.LET, tk.TRUE, tk.FALSE, tk.IF, tk.ELSEIF, tk.ELSE,
			tk.RETURN, tk.FOR, tk.LOOP, tk.BREAK, tk.CONTINUE, tk.NULL,
			tk.IMPORT, tk.FROM, tk.PUB:
			end := start + len(tok.Literal)
			addToken(start, end, semKeyword, 0)
		}
	}

	for _, c := range scanComments(text) {
		addToken(c.Start, c.End, semComment, 0)
	}

	sort.SliceStable(tokens, func(i, j int) bool {
		if tokens[i].line != tokens[j].line {
			return tokens[i].line < tokens[j].line
		}
		return tokens[i].char < tokens[j].char
	})
	// Drop overlapping duplicates (e.g. a comment token inside a merged range).
	filtered := tokens[:0]
	lastLine, lastEnd := -1, -1
	for _, t := range tokens {
		if t.line == lastLine && t.char < lastEnd {
			continue
		}
		filtered = append(filtered, t)
		lastLine = t.line
		lastEnd = t.char + t.length
	}
	tokens = filtered

	data := make([]prt.UInteger, 0, len(tokens)*5)
	prevLine, prevChar := 0, 0
	for i, t := range tokens {
		deltaLine := t.line - prevLine
		deltaChar := t.char
		if i > 0 && deltaLine == 0 {
			deltaChar = t.char - prevChar
		}
		data = append(data,
			prt.UInteger(deltaLine),
			prt.UInteger(deltaChar),
			prt.UInteger(t.length),
			prt.UInteger(t.typ),
			prt.UInteger(t.mods),
		)
		prevLine = t.line
		prevChar = t.char
	}
	return &prt.SemanticTokens{Data: data}
}

// SemanticTokensRange filters full-document tokens to the requested range. It
// is a convenience for servers that advertise range support.
func (s *Server) SemanticTokensRange(doc *Document, r prt.Range) *prt.SemanticTokens {
	full := s.SemanticTokens(doc)
	if full == nil || doc == nil {
		return full
	}
	src := doc.Source
	startOff, endOff := src.OffsetRange(r)
	// Recompute in position form from the flat data.
	var out []semToken
	line, char := 0, 0
	data := full.Data
	for i := 0; i+4 < len(data); i += 5 {
		dl := int(data[i])
		dc := int(data[i+1])
		length := int(data[i+2])
		if dl == 0 {
			char += dc
		} else {
			line += dl
			char = dc
		}
		st := src.PositionToOffset(prt.Position{Line: prt.UInteger(line), Character: prt.UInteger(char)})
		en := src.PositionToOffset(prt.Position{Line: prt.UInteger(line), Character: prt.UInteger(char + length)})
		if en <= startOff || st >= endOff {
			continue
		}
		out = append(out, semToken{line: line, char: char, length: length, typ: int(data[i+3]), mods: int(data[i+4])})
	}
	tokens := make([]prt.UInteger, 0, len(out)*5)
	prevLine, prevChar := 0, 0
	for i, t := range out {
		dl := t.line - prevLine
		dc := t.char
		if i > 0 && dl == 0 {
			dc = t.char - prevChar
		}
		tokens = append(tokens, prt.UInteger(dl), prt.UInteger(dc), prt.UInteger(t.length), prt.UInteger(t.typ), prt.UInteger(t.mods))
		prevLine, prevChar = t.line, t.char
	}
	return &prt.SemanticTokens{Data: tokens}
}

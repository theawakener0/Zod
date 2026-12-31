package lsp

import (
	"strings"

	obj "github.com/theawakener0/Zod/object"
	prt "github.com/tliron/glsp/protocol_3_16"
)

// SignatureHelp returns the active call signature and parameter for the call
// containing pos, or nil when the cursor is not inside a call argument list.
func (s *Server) SignatureHelp(doc *Document, pos prt.Position) *prt.SignatureHelp {
	if doc == nil {
		return nil
	}
	a := s.ws.Analyze(doc)
	if a == nil {
		return nil
	}
	offset := doc.PositionToOffset(pos)
	var best *CallInfo
	for _, call := range a.Calls {
		if call == nil || call.Open < 0 || call.Close < call.Open {
			continue
		}
		if offset <= call.Open || offset > call.Close {
			continue
		}
		// The closing offset is just past ')': a cursor there is outside the
		// call, unless the parenthesised group was left unterminated.
		if offset == call.Close && call.Close > 0 && call.Close <= len(doc.Text) && doc.Text[call.Close-1] == ')' {
			continue
		}
		if best == nil || (call.Close-call.Open) < (best.Close-best.Open) {
			best = call
		}
	}
	if best == nil {
		return nil
	}
	sym := best.Callee
	if sym == nil && best.CalleeOcc != nil {
		sym = best.CalleeOcc.CanonicalSymbol()
	}
	if sym == nil {
		return nil
	}
	label, params, docs := signatureForSymbol(sym)
	if label == "" {
		return nil
	}
	active := countTopLevelCommas(doc.Text, best.Open+1, offset)
	if len(params) > 0 && active >= len(params) {
		active = len(params) - 1
	}
	if active < 0 {
		active = 0
	}

	paramInfos := make([]prt.ParameterInformation, 0, len(params))
	for _, p := range params {
		paramInfos = append(paramInfos, prt.ParameterInformation{Label: p})
	}
	sig := prt.SignatureInformation{
		Label:      label,
		Parameters: paramInfos,
	}
	if docs != "" {
		sig.Documentation = prt.MarkupContent{Kind: prt.MarkupKindMarkdown, Value: docs}
	}
	activeU := prt.UInteger(active)
	activeSig := prt.UInteger(0)
	help := &prt.SignatureHelp{
		Signatures:      []prt.SignatureInformation{sig},
		ActiveSignature: &activeSig,
	}
	if len(paramInfos) > 0 {
		help.ActiveParameter = &activeU
	}
	return help
}

func signatureForSymbol(sym *Symbol) (label string, params []string, docs string) {
	if sym == nil {
		return "", nil, ""
	}
	canon := sym.Canonical()
	if canon == nil {
		return "", nil, ""
	}
	if canon.Builtin || canon.Kind == SymBuiltin {
		if td, ok := obj.DocFor(canon.Name); ok {
			label = td.Signature
			if label == "" {
				label = canon.Name + "(...)"
			}
			params = parseSignatureParams(label)
			docs = topicMarkdown(td)
			return label, params, docs
		}
		return canon.Name + "(...)", nil, canon.Markdown()
	}
	p := canon.EffectiveParams()
	if p != nil {
		label = canon.Name + "(" + strings.Join(p, ", ") + ")"
		return label, p, canon.Markdown()
	}
	// A user function's detail may carry a signature even when Params was not
	// populated (for example a declaration parsed from another module).
	detail := canon.EffectiveDetail()
	if strings.HasPrefix(detail, "fn ") {
		label = strings.TrimPrefix(detail, "fn ")
		params = parseSignatureParams(label)
		return label, params, canon.Markdown()
	}
	if detail != "" {
		return detail, nil, canon.Markdown()
	}
	return canon.Name + "(...)", nil, canon.Markdown()
}

// parseSignatureParams extracts parameter labels from the first parenthesised
// group in a signature string.
func parseSignatureParams(sig string) []string {
	open := strings.IndexByte(sig, '(')
	if open < 0 {
		return nil
	}
	depth := 0
	end := -1
	for i := open; i < len(sig); i++ {
		switch sig[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				end = i
				i = len(sig)
			}
		}
	}
	if end <= open {
		return nil
	}
	inner := strings.TrimSpace(sig[open+1 : end])
	if inner == "" {
		return nil
	}
	var out []string
	start := 0
	depth = 0
	inString := false
	escaped := false
	for i := 0; i < len(inner); i++ {
		c := inner[i]
		if escaped {
			escaped = false
			continue
		}
		if c == '\\' && inString {
			escaped = true
			continue
		}
		if c == '"' {
			inString = !inString
			continue
		}
		if inString {
			continue
		}
		switch c {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				if p := strings.TrimSpace(inner[start:i]); p != "" {
					out = append(out, p)
				}
				start = i + 1
			}
		}
	}
	if p := strings.TrimSpace(inner[start:]); p != "" {
		out = append(out, p)
	}
	return out
}

// countTopLevelCommas counts commas between start and end that are not nested
// in brackets, braces, parentheses, strings or comments. This is the active
// argument index for signature help.
func countTopLevelCommas(text string, start, end int) int {
	if start < 0 {
		start = 0
	}
	if end > len(text) {
		end = len(text)
	}
	if end < start {
		return 0
	}
	depth := 0
	count := 0
	for i := start; i < end; {
		c := text[i]
		switch c {
		case '"':
			i = scanStringEnd(text, i)
			continue
		case '/':
			if i+1 < end && text[i+1] == '/' {
				i += 2
				for i < end && text[i] != '\n' {
					i++
				}
				continue
			}
			if i+1 < end && text[i+1] == '*' {
				i += 2
				for i+1 < end && !(text[i] == '*' && text[i+1] == '/') {
					i++
				}
				if i+1 < end {
					i += 2
				} else {
					i = end
				}
				continue
			}
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				count++
			}
		}
		i++
	}
	return count
}

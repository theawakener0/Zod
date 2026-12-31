package lsp

import (
	"sort"
	"strings"

	prt "github.com/tliron/glsp/protocol_3_16"
)

// CodeActions returns quick fixes overlapping the requested range (or the
// client-supplied diagnostics).
func (s *Server) CodeActions(doc *Document, r prt.Range, only []prt.CodeActionKind, contextDiagnostics []prt.Diagnostic) []prt.CodeAction {
	if doc == nil {
		return nil
	}
	if len(only) > 0 {
		wantQuickFix := false
		for _, k := range only {
			if k == prt.CodeActionKindQuickFix || strings.HasPrefix(k, string(prt.CodeActionKindQuickFix)+".") {
				wantQuickFix = true
				break
			}
		}
		if !wantQuickFix {
			return nil
		}
	}
	report := s.ws.Diagnostics(doc)
	if report == nil || len(report.Fixes) == 0 {
		return nil
	}
	var out []prt.CodeAction
	for _, fix := range report.Fixes {
		if fix == nil {
			continue
		}
		if !rangesOverlap(fix.Range, r) && !diagnosticMatches(fix.Diagnostic, contextDiagnostics) {
			continue
		}
		kind := prt.CodeActionKindQuickFix
		out = append(out, prt.CodeAction{
			Title:       fix.Title,
			Kind:        &kind,
			Diagnostics: []prt.Diagnostic{fix.Diagnostic},
			IsPreferred: ptr(fix.Preferred),
			Edit:        &prt.WorkspaceEdit{Changes: fix.Changes},
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		pi := out[i].IsPreferred != nil && *out[i].IsPreferred
		pj := out[j].IsPreferred != nil && *out[j].IsPreferred
		if pi != pj {
			return pi
		}
		return out[i].Title < out[j].Title
	})
	return out
}

func rangesOverlap(a, b prt.Range) bool {
	if a.End.Line < b.Start.Line || b.End.Line < a.Start.Line {
		return false
	}
	if a.End.Line == b.Start.Line && a.End.Character < b.Start.Character {
		return false
	}
	if b.End.Line == a.Start.Line && b.End.Character < a.Start.Character {
		return false
	}
	return true
}

func diagnosticMatches(d prt.Diagnostic, list []prt.Diagnostic) bool {
	for _, o := range list {
		if o.Message == d.Message && o.Range == d.Range {
			return true
		}
	}
	return false
}

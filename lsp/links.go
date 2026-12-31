package lsp

import (
	prt "github.com/tliron/glsp/protocol_3_16"
)

// DocumentLinks returns clickable links for resolved import paths.
func (s *Server) DocumentLinks(doc *Document) []prt.DocumentLink {
	if doc == nil {
		return nil
	}
	a := s.ws.Analyze(doc)
	if a == nil {
		return nil
	}
	var out []prt.DocumentLink
	for _, imp := range a.Imports {
		if imp == nil || imp.Path == "" {
			continue
		}
		r := imp.InnerRange
		if imp.InnerEnd <= imp.InnerStart {
			r = imp.PathRange
		}
		uri := prt.DocumentUri(moduleURI(imp.Path))
		tooltip := "Open " + imp.RawPath
		if imp.Module != nil && imp.Module.Path != "" {
			tooltip = "Open " + imp.Module.Path
		}
		out = append(out, prt.DocumentLink{
			Range:   r,
			Target:  &uri,
			Tooltip: &tooltip,
		})
	}
	return out
}

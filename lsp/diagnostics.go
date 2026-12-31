package lsp

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/theawakener0/Zod/compiler"
	zstdlib "github.com/theawakener0/Zod/stdlib"
	prt "github.com/tliron/glsp/protocol_3_16"
)

// QuickFix is a code action attached to a diagnostic. Changes are ready to
// apply as a WorkspaceEdit.
type QuickFix struct {
	Title      string
	Diagnostic prt.Diagnostic
	Range      prt.Range
	Changes    map[prt.DocumentUri][]prt.TextEdit
	Preferred  bool
}

// DiagnosticReport bundles diagnostics with the quick fixes discovered while
// producing them, so code actions agree with the published squiggles.
type DiagnosticReport struct {
	Diagnostics []prt.Diagnostic
	Fixes       []*QuickFix
}

func diagCode(code string) *prt.IntegerOrString {
	return &prt.IntegerOrString{Value: code}
}

func makeDiagnostic(r prt.Range, severity prt.DiagnosticSeverity, code, message string) prt.Diagnostic {
	return prt.Diagnostic{
		Range:    r,
		Severity: ptr(severity),
		Code:     diagCode(code),
		Source:   ptr("zod"),
		Message:  message,
	}
}

func clampRange(src *Source, start, end int) prt.Range {
	if src == nil {
		return prt.Range{}
	}
	if start < 0 {
		start = 0
	}
	if start > len(src.Text) {
		start = len(src.Text)
	}
	if end < start {
		end = start
	}
	if end > len(src.Text) {
		end = len(src.Text)
	}
	return src.RangeFromOffsets(start, end)
}

func inferTokenEnd(src *Source, start int) int {
	if src == nil {
		return start
	}
	text := src.Text
	if start < 0 {
		start = 0
	}
	if start >= len(text) {
		return len(text)
	}
	if isIdentByte(text[start]) {
		i := start + 1
		for i < len(text) && isIdentByte(text[i]) {
			i++
		}
		return i
	}
	return start + 1
}

func suggestMaxDist(word string) int {
	n := len([]rune(word))
	d := n/3 + 1
	if d < 2 {
		d = 2
	}
	if d > 6 {
		d = 6
	}
	return d
}

// Diagnostics returns the diagnostics and available quick fixes for doc.
func (w *Workspace) Diagnostics(doc *Document) *DiagnosticReport {
	report := &DiagnosticReport{}
	if doc == nil {
		return report
	}
	a := w.Analyze(doc)
	if a == nil || a.Source == nil {
		return report
	}
	src := a.Source
	add := func(d prt.Diagnostic) {
		report.Diagnostics = append(report.Diagnostics, d)
	}
	addFix := func(title string, d prt.Diagnostic, preferred bool, changes map[prt.DocumentUri][]prt.TextEdit) {
		report.Fixes = append(report.Fixes, &QuickFix{
			Title:      title,
			Diagnostic: d,
			Range:      d.Range,
			Changes:    changes,
			Preferred:  preferred,
		})
	}

	// 1. Parser diagnostics.
	for _, pe := range a.ParseErrors {
		start := pe.Start
		end := pe.End
		if start < 0 {
			start = 0
		}
		if end <= start {
			if start < len(src.Text) {
				end = start + 1
			} else {
				end = start
			}
		}
		d := makeDiagnostic(clampRange(src, start, end), prt.DiagnosticSeverityError, "parse", pe.Message)
		add(d)
	}

	// 2. First compiler error (identifier resolution, control flow, etc.).
	if a.CompileErr != nil {
		msg := a.CompileErr.Message
		start := 0
		if a.CompileErr.Pos.Valid() || a.CompileErr.Pos.Offset > 0 {
			start = a.CompileErr.Pos.Offset
		}
		end := inferTokenEnd(src, start)
		r := clampRange(src, start, end)
		var fix *QuickFix
		if name, ok := strings.CutPrefix(msg, "identifier not found: "); ok {
			name = strings.TrimSpace(name)
			var candidates []string
			for _, sym := range a.VisibleSymbols(start) {
				if sym != nil && sym.Name != "" {
					candidates = append(candidates, sym.Name)
				}
			}
			for _, b := range builtinNames(false) {
				candidates = append(candidates, b)
			}
			if sug := closest(name, candidates, suggestMaxDist(name)); sug != "" {
				msg = fmt.Sprintf("%s (did you mean %q?)", msg, sug)
				fix = &QuickFix{
					Title: fmt.Sprintf("Replace with %q", sug),
					Changes: map[prt.DocumentUri][]prt.TextEdit{
						prt.DocumentUri(doc.URI): {{Range: r, NewText: sug}},
					},
					Preferred: true,
				}
			}
		}
		d := makeDiagnostic(r, prt.DiagnosticSeverityError, "compile", msg)
		add(d)
		if fix != nil {
			fix.Diagnostic = d
			fix.Range = d.Range
			report.Fixes = append(report.Fixes, fix)
		}
	}

	// 3. Import diagnostics.
	baseDir := w.BaseDir(doc)
	for _, imp := range a.Imports {
		if imp == nil {
			continue
		}
		if imp.ResolveErr != nil {
			r := imp.InnerRange
			if imp.InnerEnd <= imp.InnerStart {
				r = imp.PathRange
			}
			msg := fmt.Sprintf("module not found: %s", imp.RawPath)
			cands := importPathCandidates(doc, baseDir, imp.RawPath)
			if sug := closest(imp.RawPath, cands, suggestMaxDist(imp.RawPath)); sug != "" {
				msg = fmt.Sprintf("%s (did you mean %q?)", msg, sug)
				d := makeDiagnostic(r, prt.DiagnosticSeverityError, "import-not-found", msg)
				add(d)
				addFix(fmt.Sprintf("Change import path to %q", sug), d, true, map[prt.DocumentUri][]prt.TextEdit{
					prt.DocumentUri(doc.URI): {{Range: r, NewText: sug}},
				})
			} else {
				add(makeDiagnostic(r, prt.DiagnosticSeverityError, "import-not-found", msg))
			}
			continue
		}
		if imp.Module == nil {
			continue
		}
		if imp.Module.Err != "" {
			r := imp.InnerRange
			if imp.InnerEnd <= imp.InnerStart {
				r = imp.PathRange
			}
			add(makeDiagnostic(r, prt.DiagnosticSeverityError, "import-error",
				fmt.Sprintf("cannot read module %s: %s", imp.RawPath, imp.Module.Err)))
			continue
		}
		if len(imp.Module.ParseErrors) > 0 {
			r := imp.InnerRange
			if imp.InnerEnd <= imp.InnerStart {
				r = imp.PathRange
			}
			add(makeDiagnostic(r, prt.DiagnosticSeverityError, "import-parse-error",
				fmt.Sprintf("module %s has syntax errors", imp.RawPath)))
			continue
		}
		for _, nameInfo := range imp.Names {
			if nameInfo == nil {
				continue
			}
			if nameInfo.Missing {
				msg := fmt.Sprintf("module %s has no export named %s", imp.RawPath, nameInfo.Name)
				fixBuilt := false
				if sug := closest(nameInfo.Name, imp.Module.ExportNames(), suggestMaxDist(nameInfo.Name)); sug != "" {
					msg = fmt.Sprintf("%s (did you mean %q?)", msg, sug)
					d := makeDiagnostic(nameInfo.Range, prt.DiagnosticSeverityError, "missing-export", msg)
					add(d)
					addFix(fmt.Sprintf("Import %q instead", sug), d, true, map[prt.DocumentUri][]prt.TextEdit{
						prt.DocumentUri(doc.URI): {{Range: nameInfo.Range, NewText: sug}},
					})
					fixBuilt = true
				}
				if !fixBuilt {
					add(makeDiagnostic(nameInfo.Range, prt.DiagnosticSeverityError, "missing-export", msg))
				}
			} else if nameInfo.Private {
				msg := fmt.Sprintf("module %s has no public export named %s (%s is private)", imp.RawPath, nameInfo.Name, nameInfo.Name)
				d := makeDiagnostic(nameInfo.Range, prt.DiagnosticSeverityError, "private-export", msg)
				add(d)
				if changes := makePublicChanges(imp.Module, nameInfo.Name); changes != nil {
					addFix(fmt.Sprintf("Make %q public in %s", nameInfo.Name, moduleDisplayName(imp.Module)), d, true, changes)
				}
				if sug := closest(nameInfo.Name, imp.Module.ExportNames(), suggestMaxDist(nameInfo.Name)); sug != "" {
					addFix(fmt.Sprintf("Import %q instead", sug), d, false, map[prt.DocumentUri][]prt.TextEdit{
						prt.DocumentUri(doc.URI): {{Range: nameInfo.Range, NewText: sug}},
					})
				}
			}
		}
	}

	// 4. Module member diagnostics.
	for _, occ := range a.Occurrences {
		if occ == nil || occ.Kind != OccProperty || occ.Module == nil || occ.Module.Source == nil {
			continue
		}
		if len(occ.Module.ParseErrors) > 0 {
			continue
		}
		modName := occ.ModuleName
		if modName == "" {
			modName = filepath.Base(occ.Module.Path)
			modName = strings.TrimSuffix(modName, ".zd")
		}
		if occ.Private {
			msg := fmt.Sprintf("undefined property %s on module %s (%s is private)", occ.Name, modName, occ.Name)
			d := makeDiagnostic(occ.Range, prt.DiagnosticSeverityError, "private-property", msg)
			add(d)
			if changes := makePublicChanges(occ.Module, occ.Name); changes != nil {
				addFix(fmt.Sprintf("Make %q public in %s", occ.Name, moduleDisplayName(occ.Module)), d, true, changes)
			}
			if sug := closest(occ.Name, occ.Module.ExportNames(), suggestMaxDist(occ.Name)); sug != "" {
				addFix(fmt.Sprintf("Use %q instead", sug), d, false, map[prt.DocumentUri][]prt.TextEdit{
					prt.DocumentUri(doc.URI): {{Range: occ.Range, NewText: sug}},
				})
			}
		} else if occ.Missing {
			msg := fmt.Sprintf("undefined property %s on module %s", occ.Name, modName)
			if sug := closest(occ.Name, occ.Module.ExportNames(), suggestMaxDist(occ.Name)); sug != "" {
				msg = fmt.Sprintf("%s (did you mean %q?)", msg, sug)
				d := makeDiagnostic(occ.Range, prt.DiagnosticSeverityError, "unknown-property", msg)
				add(d)
				addFix(fmt.Sprintf("Use %q instead", sug), d, true, map[prt.DocumentUri][]prt.TextEdit{
					prt.DocumentUri(doc.URI): {{Range: occ.Range, NewText: sug}},
				})
			} else {
				add(makeDiagnostic(occ.Range, prt.DiagnosticSeverityError, "unknown-property", msg))
			}
		}
	}

	sort.SliceStable(report.Diagnostics, func(i, j int) bool {
		a, b := report.Diagnostics[i].Range, report.Diagnostics[j].Range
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
	return report
}

func moduleDisplayName(mod *ModuleInfo) string {
	if mod == nil {
		return ""
	}
	if mod.Path != "" {
		base := filepath.Base(mod.Path)
		if base != "" && base != "." {
			return base
		}
	}
	return mod.URI
}

func makePublicChanges(mod *ModuleInfo, name string) map[prt.DocumentUri][]prt.TextEdit {
	if mod == nil || mod.Source == nil || name == "" {
		return nil
	}
	if strings.HasPrefix(mod.URI, "zod-stdlib:") || compiler.IsStdlibPath(mod.Path) {
		return nil
	}
	sym := mod.All[name]
	if sym == nil {
		return nil
	}
	off := sym.DeclStart
	if off < 0 {
		off = sym.DefStart
	}
	if off < 0 {
		off = 0
	}
	if off > len(mod.Source.Text) {
		off = len(mod.Source.Text)
	}
	r := mod.Source.RangeFromOffsets(off, off)
	return map[prt.DocumentUri][]prt.TextEdit{
		prt.DocumentUri(mod.URI): {{Range: r, NewText: "pub "}},
	}
}

func importPathCandidates(doc *Document, baseDir, raw string) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(s string) {
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	for _, name := range zstdlib.ModuleNames() {
		add("std/" + name)
		add("std/" + name + ".zd")
	}
	// Sibling .zd files in the importing file's directory.
	dir := baseDir
	if dir == "" && doc != nil && doc.Path != "" {
		dir = filepath.Dir(doc.Path)
	}
	if dir != "" {
		if entries, err := os.ReadDir(dir); err == nil {
			slashRaw := filepath.ToSlash(raw)
			for _, e := range entries {
				if e.IsDir() || !strings.HasSuffix(e.Name(), ".zd") {
					continue
				}
				base := strings.TrimSuffix(e.Name(), ".zd")
				add(base)
				add(e.Name())
				if strings.HasPrefix(slashRaw, "./") {
					add("./" + base)
					add("./" + e.Name())
				}
			}
		}
	}
	return out
}

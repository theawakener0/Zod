package lsp

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	obj "github.com/theawakener0/Zod/object"
	tk "github.com/theawakener0/Zod/token"
	prt "github.com/tliron/glsp/protocol_3_16"
)

// SymbolKind is the small semantic classification shared by hover,
// completion, semantic tokens and document symbols. Zod is dynamic, so this
// describes declarations (variable, function, parameter, module, builtin),
// never inferred types.
type SymbolKind int

const (
	SymVariable SymbolKind = iota
	SymFunction
	SymParameter
	SymModule
	SymBuiltin
	SymImported
)

func (k SymbolKind) String() string {
	switch k {
	case SymFunction:
		return "function"
	case SymParameter:
		return "parameter"
	case SymModule:
		return "module"
	case SymBuiltin:
		return "builtin"
	case SymImported:
		return "import"
	default:
		return "variable"
	}
}

// Symbol is a declaration (or a builtin/reference target) that editor
// features can point at, document, rename, and highlight.
type Symbol struct {
	Name       string
	Kind       SymbolKind
	Detail     string
	DefURI     string
	DefStart   int // byte offset of the declaration name
	DefEnd     int
	DeclStart  int // byte offset where a `pub ` modifier would be inserted
	DefRange   prt.Range
	FullRange  prt.Range
	Public     bool
	Params     []string
	ModulePath string // resolved path for SymModule
	RawPath    string // import path as written
	Module     *ModuleInfo
	Target     *Symbol // for from-import bindings
	Builtin    bool
	Renamable  bool
	Synthetic  bool // created implicitly (from "..." import *)
	Scope      *scope
}

// Key returns a stable identity for a symbol across cached module parses.
func (s *Symbol) Key() string {
	if s == nil {
		return ""
	}
	if s.Builtin {
		return "builtin:" + s.Name
	}
	return fmt.Sprintf("%s:%d:%s", s.DefURI, s.DefStart, s.Name)
}

func (s *Symbol) EffectiveKind() SymbolKind {
	if s == nil {
		return SymVariable
	}
	if s.Kind == SymImported && s.Target != nil {
		return s.Target.EffectiveKind()
	}
	return s.Kind
}

func (s *Symbol) EffectiveDetail() string {
	if s == nil {
		return ""
	}
	if s.Kind == SymImported && s.Target != nil {
		if d := s.Target.EffectiveDetail(); d != "" {
			return d
		}
	}
	if s.Detail != "" {
		return s.Detail
	}
	switch s.EffectiveKind() {
	case SymFunction:
		if len(s.Params) > 0 {
			return "fn " + s.Name + "(" + strings.Join(s.Params, ", ") + ")"
		}
		return "fn " + s.Name + "()"
	case SymModule:
		if s.RawPath != "" {
			return fmt.Sprintf("module %q", s.RawPath)
		}
		return "module " + s.Name
	case SymParameter:
		return "parameter " + s.Name
	case SymBuiltin:
		return "builtin " + s.Name
	case SymImported:
		return "imported " + s.Name
	default:
		if s.Public {
			return "pub variable " + s.Name
		}
		return "variable " + s.Name
	}
}

func (s *Symbol) EffectiveParams() []string {
	if s == nil {
		return nil
	}
	if s.Kind == SymImported && s.Target != nil {
		return s.Target.EffectiveParams()
	}
	return s.Params
}

func topicMarkdown(td obj.TopicDoc) string {
	var b strings.Builder
	if td.Signature != "" {
		b.WriteString("```zod\n")
		b.WriteString(td.Signature)
		b.WriteString("\n```")
	}
	if td.Summary != "" {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(td.Summary)
	}
	if td.Detail != "" {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(td.Detail)
	}
	if td.Example != "" {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString("```zod\n")
		b.WriteString(td.Example)
		b.WriteString("\n```")
	}
	if td.SeeAlso != "" {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString("*See also:* ")
		b.WriteString(td.SeeAlso)
	}
	return b.String()
}

// Markdown renders the hover/completion documentation for the symbol.
func (s *Symbol) Markdown() string {
	if s == nil {
		return ""
	}
	if s.Kind == SymImported && s.Target != nil {
		if md := s.Target.Markdown(); md != "" {
			return md
		}
	}
	if s.Kind == SymBuiltin {
		if td, ok := obj.DocFor(s.Name); ok {
			return topicMarkdown(td)
		}
		return fmt.Sprintf("```zod\n%s\n```\n\nBuilt-in function.", s.Name)
	}
	if s.Kind == SymModule {
		raw := s.RawPath
		if raw == "" && s.ModulePath != "" {
			raw = s.ModulePath
		}
		var b strings.Builder
		if raw != "" {
			fmt.Fprintf(&b, "```zod\nimport %q as %s\n```", raw, s.Name)
		}
		mod := s.Module
		if mod == nil && s.ModulePath != "" {
			// Caller can enrich; docs below are still useful.
			mod = nil
		}
		stdName := ""
		if strings.HasPrefix(raw, "std/") {
			stdName = strings.TrimPrefix(raw, "std/")
		} else if mod != nil {
			base := strings.TrimSuffix(filepath.Base(mod.Path), ".zd")
			if strings.Contains(mod.Path, "stdlib") || strings.HasPrefix(mod.Path, "zod-embedded/") {
				stdName = base
			}
		}
		if stdName != "" {
			if td, ok := obj.ModuleDoc(stdName); ok {
				if b.Len() > 0 {
					b.WriteString("\n\n")
				}
				b.WriteString(td.Summary)
			}
		}
		if mod != nil {
			names := mod.ExportNames()
			if len(names) > 0 {
				if b.Len() > 0 {
					b.WriteString("\n\n")
				}
				b.WriteString("**Exports:** ")
				b.WriteString(strings.Join(names, ", "))
			}
		}
		return b.String()
	}
	var b strings.Builder
	d := s.EffectiveDetail()
	if d != "" {
		b.WriteString("```zod\n")
		b.WriteString(d)
		b.WriteString("\n```")
	}
	loc := symbolLocationText(s)
	if loc != "" {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString("Defined in ")
		b.WriteString(loc)
		if s.Kind != SymParameter && s.Public && s.Kind != SymImported {
			b.WriteString(" (public)")
		}
	}
	if b.Len() == 0 {
		b.WriteString(s.Name)
	}
	return b.String()
}

func symbolLocationText(s *Symbol) string {
	if s == nil || s.DefURI == "" {
		return ""
	}
	name := s.DefURI
	if p, ok := uriToPath(s.DefURI); ok {
		name = filepath.Base(p)
	} else if strings.HasPrefix(s.DefURI, "zod-stdlib:/") {
		name = "std/" + strings.TrimPrefix(s.DefURI, "zod-stdlib:/")
	}
	line := int(s.DefRange.Start.Line) + 1
	if line > 0 {
		return fmt.Sprintf("`%s:%d`", name, line)
	}
	return "`" + name + "`"
}

func symbolKindForCompletion(s *Symbol) prt.CompletionItemKind {
	switch s.EffectiveKind() {
	case SymFunction, SymBuiltin:
		return prt.CompletionItemKindFunction
	case SymModule:
		return prt.CompletionItemKindModule
	case SymParameter:
		return prt.CompletionItemKindVariable
	default:
		return prt.CompletionItemKindVariable
	}
}

func symbolKindForLSP(s *Symbol) prt.SymbolKind {
	switch s.EffectiveKind() {
	case SymFunction:
		return prt.SymbolKindFunction
	case SymModule:
		return prt.SymbolKindNamespace
	case SymParameter:
		return prt.SymbolKindVariable
	default:
		return prt.SymbolKindVariable
	}
}

// Keyword metadata. The order is also the completion order.
var zodKeywords = []string{
	"let", "fn", "if", "elseif", "else", "for", "loop", "break", "continue",
	"return", "true", "false", "null", "import", "from", "pub", "try",
}

var keywordSet = func() map[string]bool {
	m := make(map[string]bool, len(zodKeywords))
	for _, k := range zodKeywords {
		m[k] = true
	}
	return m
}()

func keywordMarkdown(word string) string {
	if td, ok := obj.DocFor(word); ok {
		return topicMarkdown(td)
	}
	return fmt.Sprintf("```zod\n%s\n```\n\nKeyword.", word)
}

// builtinSymbols is the shared read-only registry of prelude bindings.
var builtinSymbols = buildBuiltinSymbols()

func buildBuiltinSymbols() map[string]*Symbol {
	m := make(map[string]*Symbol, len(obj.Builtins)+2)
	for _, b := range obj.Builtins {
		if b.Name == "" {
			continue
		}
		detail := "builtin function"
		if td, ok := obj.DocFor(b.Name); ok && td.Signature != "" {
			detail = td.Signature
		}
		m[b.Name] = &Symbol{
			Name:     b.Name,
			Kind:     SymBuiltin,
			Detail:   detail,
			DefURI:   "builtin:" + b.Name,
			DefStart: -1,
			Builtin:  true,
		}
	}
	if _, ok := m["try"]; !ok {
		detail := "try(expr) -> [ok, value]"
		if td, ok := obj.DocFor("try"); ok && td.Signature != "" {
			detail = td.Signature
		}
		m["try"] = &Symbol{
			Name:     "try",
			Kind:     SymBuiltin,
			Detail:   detail,
			DefURI:   "builtin:try",
			DefStart: -1,
			Builtin:  true,
		}
	}
	return m
}

func builtinNames(includeInternal bool) []string {
	names := make([]string, 0, len(builtinSymbols))
	for name := range builtinSymbols {
		if !includeInternal && strings.HasPrefix(name, "__") {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// validIdentifier reports whether name is a legal Zod identifier (and not a
// keyword).
func validIdentifier(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if i == 0 {
			if !(c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
				return false
			}
		} else if !isIdentByte(c) {
			return false
		}
	}
	return tk.LookupIdent(name) == tk.IDENT
}

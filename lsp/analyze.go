package lsp

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/theawakener0/Zod/ast"
	"github.com/theawakener0/Zod/compiler"
	ps "github.com/theawakener0/Zod/parser"
	prt "github.com/tliron/glsp/protocol_3_16"
)

type scopeKind int

const (
	scopeRoot scopeKind = iota
	scopeFunction
	scopeBlock
	scopeLoop
)

// scope mirrors the compiler's lexical scopes closely enough for editor
// features: top-level bindings are predeclared, functions and blocks introduce
// scopes, and `:=` defines only when the name is absent from the current
// scope.
type scope struct {
	parent   *scope
	children []*scope
	names    map[string]*Symbol
	order    []*Symbol
	kind     scopeKind
	start    int
	end      int
	depth    int
}

func newScope(parent *scope, kind scopeKind, start, end int) *scope {
	if start < 0 {
		start = 0
	}
	if end < start {
		end = start
	}
	s := &scope{
		parent: parent,
		names:  make(map[string]*Symbol),
		kind:   kind,
		start:  start,
		end:    end,
		depth:  1,
	}
	if parent != nil {
		s.depth = parent.depth + 1
		parent.children = append(parent.children, s)
	}
	return s
}

func (s *scope) define(name string, sym *Symbol) *Symbol {
	if s == nil || sym == nil || name == "" {
		return sym
	}
	if old, exists := s.names[name]; exists {
		for i, existing := range s.order {
			if existing == old {
				s.order[i] = sym
				break
			}
		}
	} else {
		s.order = append(s.order, sym)
	}
	s.names[name] = sym
	sym.Scope = s
	return sym
}

func (s *scope) lookup(name string) *Symbol {
	for cur := s; cur != nil; cur = cur.parent {
		if sym, ok := cur.names[name]; ok {
			return sym
		}
	}
	return nil
}

func (s *scope) contains(offset int) bool {
	return s != nil && offset >= s.start && offset < s.end
}

type OccKind int

const (
	OccReference OccKind = iota
	OccDeclaration
	OccImportPath
	OccImportAlias
	OccImportName
	OccProperty
)

// Occurrence is one identifier (or import path/member) in a document together
// with its resolved declaration. For imported bindings Symbol is the local
// binding and canonical matching follows Symbol.Target.
type Occurrence struct {
	Name       string
	Start      int
	End        int
	Range      prt.Range
	Kind       OccKind
	Symbol     *Symbol
	Import     *ImportInfo
	Module     *ModuleInfo
	ModuleName string
	IsWrite    bool
	Private    bool
	Missing    bool
	Dynamic    bool // property on a value that is not a known module
}

type ImportName struct {
	Name    string
	Start   int
	End     int
	Range   prt.Range
	Symbol  *Symbol
	Target  *Symbol
	Private bool
	Missing bool
	Ident   *ast.Identifier
}

type ImportInfo struct {
	Stmt          *ast.ImportStatement
	RawPath       string
	Path          string
	ResolveErr    error
	Module        *ModuleInfo
	PathStart     int // opening quote
	PathEnd       int // just past closing quote
	InnerStart    int
	InnerEnd      int
	PathRange     prt.Range
	InnerRange    prt.Range
	Alias         string
	AliasStart    int
	AliasEnd      int
	AliasRange    prt.Range
	AliasSymbol   *Symbol
	Whence        bool // from-import
	Star          bool
	Names         []*ImportName
	ImplicitAlias bool
	StmtStart     int
	StmtEnd       int
	StmtRange     prt.Range
}

type CallInfo struct {
	Function  ast.Expression
	Callee    *Symbol
	CalleeOcc *Occurrence
	Open      int
	Close     int
}

// Analysis is the immutable semantic snapshot of one open document.
type Analysis struct {
	Doc         *Document
	Source      *Source
	Program     *ast.Program
	ParseErrors []ps.Error
	CompileErr  *compiler.Error

	Root        *scope
	Scopes      []*scope
	Symbols     []*Symbol
	Occurrences []*Occurrence
	Imports     []*ImportInfo
	Calls       []*CallInfo
}

func analyzeDocument(w *Workspace, doc *Document) *Analysis {
	if doc == nil {
		return nil
	}
	src := doc.Source
	a := &Analysis{
		Doc:    doc,
		Source: src,
	}
	if src == nil {
		return a
	}
	prog, perrs, _ := parseText(src.Text)
	a.Program = prog
	a.ParseErrors = perrs

	an := &analyzer{
		w:           w,
		doc:         doc,
		src:         src,
		a:           a,
		predeclared: make(map[ast.Node]*Symbol),
	}
	a.Root = newScope(nil, scopeRoot, 0, len(src.Text))
	a.Scopes = append(a.Scopes, a.Root)
	an.scopes = a.Scopes
	// Note: an.scopes is updated when scopes are created through a.Scopes
	// directly; keep the slice header in sync via helper below.
	an.root = a.Root

	if prog != nil {
		an.predeclareTopLevel(prog)
		for _, stmt := range prog.Statements {
			an.walkStatement(stmt, a.Root)
		}
	}

	if len(perrs) == 0 && prog != nil {
		a.CompileErr = compileDocument(w, doc, prog)
	}

	sort.SliceStable(a.Occurrences, func(i, j int) bool {
		if a.Occurrences[i].Start != a.Occurrences[j].Start {
			return a.Occurrences[i].Start < a.Occurrences[j].Start
		}
		return a.Occurrences[i].End < a.Occurrences[j].End
	})
	a.Occurrences = append([]*Occurrence(nil), a.Occurrences...)
	a.Symbols = append([]*Symbol(nil), a.Symbols...)
	a.Imports = append([]*ImportInfo(nil), a.Imports...)
	a.Calls = append([]*CallInfo(nil), a.Calls...)
	return a
}

func compileDocument(w *Workspace, doc *Document, prog *ast.Program) (out *compiler.Error) {
	defer func() {
		if r := recover(); r != nil {
			out = &compiler.Error{Message: "internal compiler error"}
		}
	}()
	c := compiler.New()
	if w != nil {
		c.BaseDir = w.BaseDir(doc)
		// Compile against the same module view as editor features, including
		// unsaved buffers opened for imported modules.
		c.ResolveModule = w.ResolveImport
		c.ModuleExports = func(path string) ([]string, []string, error) {
			mod := w.Module(path)
			if mod == nil {
				return nil, nil, fmt.Errorf("module not found")
			}
			if mod.Err != "" {
				return nil, nil, fmt.Errorf("%s", mod.Err)
			}
			return mod.ExportNames(), mod.AllNames(), nil
		}
	}
	err := c.Compile(prog)
	if err == nil {
		return nil
	}
	if e, ok := err.(*compiler.Error); ok {
		return e
	}
	return &compiler.Error{Message: err.Error()}
}

type analyzer struct {
	w           *Workspace
	doc         *Document
	src         *Source
	a           *Analysis
	root        *scope
	scopes      []*scope
	predeclared map[ast.Node]*Symbol
}

func (an *analyzer) newScope(parent *scope, kind scopeKind, start, end int) *scope {
	s := newScope(parent, kind, start, end)
	an.a.Scopes = append(an.a.Scopes, s)
	an.scopes = an.a.Scopes
	return s
}

func (an *analyzer) addSymbol(sym *Symbol) *Symbol {
	if sym == nil {
		return nil
	}
	an.a.Symbols = append(an.a.Symbols, sym)
	return sym
}

func (an *analyzer) addOccurrence(name string, start, end int, kind OccKind, sym *Symbol) *Occurrence {
	if start < 0 {
		start = 0
	}
	if start > len(an.src.Text) {
		start = len(an.src.Text)
	}
	if end < start {
		end = start
	}
	if end > len(an.src.Text) {
		end = len(an.src.Text)
	}
	occ := &Occurrence{
		Name:   name,
		Start:  start,
		End:    end,
		Range:  an.src.RangeFromOffsets(start, end),
		Kind:   kind,
		Symbol: sym,
	}
	an.a.Occurrences = append(an.a.Occurrences, occ)
	return occ
}

func (an *analyzer) identSpan(id *ast.Identifier) (int, int) {
	if id == nil {
		return 0, 0
	}
	start := id.Token.Pos.Offset
	if start < 0 {
		start = 0
	}
	if start > len(an.src.Text) {
		start = len(an.src.Text)
	}
	end := start + len(id.Value)
	if end > len(an.src.Text) {
		end = len(an.src.Text)
	}
	if end < start {
		end = start
	}
	return start, end
}

func (an *analyzer) predeclareTopLevel(prog *ast.Program) {
	for _, stmt := range prog.Statements {
		switch node := stmt.(type) {
		case *ast.LetStatement:
			if node == nil || node.Name == nil {
				continue
			}
			sym, ok := an.root.names[node.Name.Value]
			if !ok {
				sym = makeDeclSymbol(an.doc.URI, an.src, node.Name, node.Token.Pos.Offset, node.Value, node.Public, "let")
				an.root.define(sym.Name, sym)
				an.addSymbol(sym)
			}
			an.predeclared[node] = sym
		case *ast.AssignStatement:
			if node == nil || node.Token.Literal != ":=" {
				continue
			}
			ident, ok := node.Left.(*ast.Identifier)
			if !ok || ident == nil {
				continue
			}
			sym, exists := an.root.names[ident.Value]
			if !exists {
				sym = makeDeclSymbol(an.doc.URI, an.src, ident, ident.Token.Pos.Offset, node.Value, node.Public, ":=")
				an.root.define(sym.Name, sym)
				an.addSymbol(sym)
			}
			an.predeclared[node] = sym
		}
	}
}

func (an *analyzer) walkStatement(stmt ast.Statement, sc *scope) {
	if stmt == nil {
		return
	}
	switch node := stmt.(type) {
	case *ast.LetStatement:
		an.walkLet(node, sc)
	case *ast.AssignStatement:
		an.walkAssign(node, sc)
	case *ast.ExpressionStatement:
		if node != nil {
			an.walkExpression(node.Expression, sc)
		}
	case *ast.ReturnStatement:
		if node != nil && node.ReturnValue != nil {
			an.walkExpression(node.ReturnValue, sc)
		}
	case *ast.BreakStatement, *ast.ContinueStatement:
		// No identifiers to resolve.
	case *ast.ImportStatement:
		an.walkImport(node, sc)
	case *ast.BlockStatement:
		an.walkBlock(node, sc, scopeBlock)
	}
}

func (an *analyzer) walkBlock(block *ast.BlockStatement, parent *scope, kind scopeKind) {
	if block == nil {
		return
	}
	start := block.Token.Pos.Offset
	end := len(an.src.Text)
	if start >= 0 && start < len(an.src.Text) {
		end = matchingBraceEnd(an.src.Text, start)
	}
	bs := an.newScope(parent, kind, start, end)
	for _, stmt := range block.Statements {
		an.walkStatement(stmt, bs)
	}
}

func (an *analyzer) walkLet(node *ast.LetStatement, sc *scope) {
	if node == nil || node.Name == nil {
		if node != nil && node.Value != nil {
			an.walkExpression(node.Value, sc)
		}
		return
	}
	sym := an.predeclared[node]
	if sym == nil {
		if existing := sc.names[node.Name.Value]; existing != nil && sc == an.root {
			sym = existing
		} else {
			sym = makeDeclSymbol(an.doc.URI, an.src, node.Name, node.Token.Pos.Offset, node.Value, node.Public, "let")
			sc.define(sym.Name, sym)
			an.addSymbol(sym)
		}
	} else {
		sc.define(sym.Name, sym)
	}
	start, end := an.identSpan(node.Name)
	an.addOccurrence(node.Name.Value, start, end, OccDeclaration, sym)
	if node.Value != nil {
		an.walkExpression(node.Value, sc)
	}
}

func (an *analyzer) walkAssign(node *ast.AssignStatement, sc *scope) {
	if node == nil {
		return
	}
	switch left := node.Left.(type) {
	case *ast.Identifier:
		if node.Token.Literal == ":=" {
			sym := an.predeclared[node]
			if sym == nil {
				if existing, ok := sc.names[left.Value]; ok {
					sym = existing
				} else {
					sym = makeDeclSymbol(an.doc.URI, an.src, left, left.Token.Pos.Offset, node.Value, node.Public, ":=")
					sc.define(sym.Name, sym)
					an.addSymbol(sym)
				}
			} else {
				sc.define(sym.Name, sym)
			}
			start, end := an.identSpan(left)
			an.addOccurrence(left.Value, start, end, OccDeclaration, sym)
		} else {
			sym := an.resolveIdentifier(left, sc)
			start, end := an.identSpan(left)
			occ := an.addOccurrence(left.Value, start, end, OccReference, sym)
			occ.IsWrite = true
		}
	case *ast.IndexExpression:
		an.walkIndexTarget(left, sc)
	default:
		if node.Left != nil {
			an.walkExpression(node.Left, sc)
		}
	}
	if node.Value != nil {
		an.walkExpression(node.Value, sc)
	}
}

func (an *analyzer) walkIndexTarget(idx *ast.IndexExpression, sc *scope) {
	if idx == nil {
		return
	}
	// The left side may itself be a nested index/matrix expression.
	an.walkExpression(idx.Left, sc)
	if idx.Index != nil {
		an.walkExpression(idx.Index, sc)
	}
}

func (an *analyzer) resolveIdentifier(id *ast.Identifier, sc *scope) *Symbol {
	if id == nil {
		return nil
	}
	if sym := sc.lookup(id.Value); sym != nil {
		return sym
	}
	if sym, ok := builtinSymbols[id.Value]; ok {
		return sym
	}
	return nil
}

func (an *analyzer) walkExpression(expr ast.Expression, sc *scope) *Symbol {
	if expr == nil {
		return nil
	}
	switch node := expr.(type) {
	case *ast.Identifier:
		sym := an.resolveIdentifier(node, sc)
		start, end := an.identSpan(node)
		an.addOccurrence(node.Value, start, end, OccReference, sym)
		return sym
	case *ast.PropertyExpression:
		return an.walkProperty(node, sc)
	case *ast.InfixExpression:
		an.walkExpression(node.Left, sc)
		an.walkExpression(node.Right, sc)
	case *ast.PrefixExpression:
		an.walkExpression(node.Right, sc)
	case *ast.PostfixExpression:
		an.walkExpression(node.Left, sc)
	case *ast.CallExpression:
		return an.walkCall(node, sc)
	case *ast.IfExpression:
		an.walkIf(node, sc)
	case *ast.FunctionLiteral:
		an.walkFunction(node, sc)
	case *ast.ForExpression:
		an.walkFor(node, sc)
	case *ast.LoopExpression:
		an.walkLoop(node, sc)
	case *ast.ArrayLiteral:
		for _, el := range node.Elements {
			an.walkExpression(el, sc)
		}
	case *ast.HashLiteral:
		for _, pair := range node.Pairs {
			an.walkExpression(pair.Key, sc)
			an.walkExpression(pair.Value, sc)
		}
	case *ast.IndexExpression:
		an.walkExpression(node.Left, sc)
		an.walkExpression(node.Index, sc)
	case *ast.StringLiteral, *ast.IntegerLiteral, *ast.FloatLiteral, *ast.Boolean, *ast.NullLiteral:
		// Literals have no references.
	}
	return nil
}

func (an *analyzer) walkProperty(pe *ast.PropertyExpression, sc *scope) *Symbol {
	if pe == nil {
		return nil
	}
	objSym := an.walkExpression(pe.Object, sc)
	prop := pe.Property
	if prop == nil {
		return nil
	}
	start, end := an.identSpan(prop)
	occ := an.addOccurrence(prop.Value, start, end, OccProperty, nil)
	if objSym == nil {
		occ.Dynamic = true
		return nil
	}
	modSym := objSym
	occ.ModuleName = objSym.Name
	if modSym.Kind == SymImported && modSym.Target != nil {
		modSym = modSym.Target
	}
	if modSym.Kind != SymModule {
		occ.Dynamic = true
		return nil
	}
	mod := modSym.Module
	if mod == nil && modSym.ModulePath != "" && an.w != nil {
		mod = an.w.Module(modSym.ModulePath)
	}
	occ.Module = mod
	if mod == nil || mod.Source == nil {
		return nil
	}
	if target, ok := mod.Exports[prop.Value]; ok {
		occ.Symbol = target
		return target
	}
	if _, ok := mod.All[prop.Value]; ok {
		occ.Private = true
		return nil
	}
	occ.Missing = true
	return nil
}

func (an *analyzer) walkCall(call *ast.CallExpression, sc *scope) *Symbol {
	if call == nil {
		return nil
	}
	callee := an.walkExpression(call.Function, sc)
	var calleeOcc *Occurrence
	if funcID, ok := call.Function.(*ast.Identifier); ok {
		fstart, fend := an.identSpan(funcID)
		calleeOcc = an.occurrenceAtRange(fstart, fend)
	} else if pe, ok := call.Function.(*ast.PropertyExpression); ok && pe.Property != nil {
		pstart, pend := an.identSpan(pe.Property)
		calleeOcc = an.occurrenceAtRange(pstart, pend)
	} else {
		// A call on the result of another expression is dynamically
		// dispatched, so there is no statically known signature.
		callee = nil
	}
	for _, arg := range call.Arguments {
		an.walkExpression(arg, sc)
	}
	open := call.Token.Pos.Offset
	if open < 0 {
		open = 0
	}
	closeOff := matchingParenEnd(an.src.Text, open)
	end := closeOff
	if end < open {
		end = open
	}
	info := &CallInfo{
		Function:  call.Function,
		Callee:    callee,
		CalleeOcc: calleeOcc,
		Open:      open,
		Close:     closeOff,
	}
	an.a.Calls = append(an.a.Calls, info)
	return callee
}

func (an *analyzer) occurrenceAtRange(start, end int) *Occurrence {
	for i := len(an.a.Occurrences) - 1; i >= 0; i-- {
		o := an.a.Occurrences[i]
		if o.Start == start && o.End == end {
			return o
		}
	}
	return nil
}

func (an *analyzer) walkIf(node *ast.IfExpression, sc *scope) {
	if node == nil {
		return
	}
	an.walkExpression(node.Condition, sc)
	an.walkBlock(node.Consequence, sc, scopeBlock)
	if node.ElseIf != nil {
		an.walkIf(node.ElseIf, sc)
	}
	if node.Alternative != nil {
		an.walkBlock(node.Alternative, sc, scopeBlock)
	}
}

func (an *analyzer) walkFunction(fn *ast.FunctionLiteral, parent *scope) {
	if fn == nil {
		return
	}
	start := fn.Token.Pos.Offset
	end := len(an.src.Text)
	if fn.Body != nil {
		brace := fn.Body.Token.Pos.Offset
		if brace >= 0 && brace < len(an.src.Text) {
			end = matchingBraceEnd(an.src.Text, brace)
		}
	}
	fnScope := an.newScope(parent, scopeFunction, start, end)
	for _, param := range fn.Parameters {
		if param == nil {
			continue
		}
		ps, pe := an.identSpan(param)
		sym := &Symbol{
			Name:      param.Value,
			Kind:      SymParameter,
			Detail:    "parameter " + param.Value,
			DefURI:    an.doc.URI,
			DefStart:  ps,
			DefEnd:    pe,
			DeclStart: ps,
			DefRange:  an.src.RangeFromOffsets(ps, pe),
			FullRange: an.src.RangeFromOffsets(ps, pe),
			Renamable: true,
		}
		fnScope.define(sym.Name, sym)
		an.addSymbol(sym)
		an.addOccurrence(param.Value, ps, pe, OccDeclaration, sym)
	}
	if fn.Body != nil {
		an.walkBlock(fn.Body, fnScope, scopeBlock)
	}
}

func (an *analyzer) walkFor(node *ast.ForExpression, parent *scope) {
	if node == nil {
		return
	}
	start := node.Token.Pos.Offset
	end := len(an.src.Text)
	if node.Body != nil {
		brace := node.Body.Token.Pos.Offset
		if brace >= 0 && brace < len(an.src.Text) {
			end = matchingBraceEnd(an.src.Text, brace)
		}
	}
	outer := an.newScope(parent, scopeBlock, start, end)
	if node.Init != nil {
		an.walkStatement(node.Init, outer)
	}
	if node.Condition != nil {
		an.walkExpression(node.Condition, outer)
	}
	if node.Body != nil {
		an.walkBlock(node.Body, outer, scopeBlock)
	}
	if node.Update != nil {
		an.walkStatement(node.Update, outer)
	}
}

func (an *analyzer) walkLoop(node *ast.LoopExpression, parent *scope) {
	if node == nil {
		return
	}
	start := node.Token.Pos.Offset
	end := len(an.src.Text)
	if node.Body != nil {
		brace := node.Body.Token.Pos.Offset
		if brace >= 0 && brace < len(an.src.Text) {
			end = matchingBraceEnd(an.src.Text, brace)
		}
	}
	outer := an.newScope(parent, scopeLoop, start, end)
	if node.Body != nil {
		an.walkBlock(node.Body, outer, scopeBlock)
	}
}

func (an *analyzer) stringSpan(sl *ast.StringLiteral) (start, end, innerStart, innerEnd int) {
	if sl == nil {
		return 0, 0, 0, 0
	}
	start = sl.Token.Pos.Offset
	if start < 0 {
		start = 0
	}
	if start > len(an.src.Text) {
		start = len(an.src.Text)
	}
	if start < len(an.src.Text) && an.src.Text[start] == '"' {
		end = scanStringEnd(an.src.Text, start)
	} else {
		end = start + len(sl.Token.Literal)
	}
	if end > len(an.src.Text) {
		end = len(an.src.Text)
	}
	innerStart = start + 1
	innerEnd = end
	if innerEnd > innerStart && innerEnd-1 < len(an.src.Text) && an.src.Text[innerEnd-1] == '"' {
		innerEnd--
	}
	if innerStart > innerEnd {
		innerStart = innerEnd
	}
	return
}

func (an *analyzer) walkImport(node *ast.ImportStatement, sc *scope) {
	if node == nil {
		return
	}
	info := &ImportInfo{
		Stmt:       node,
		Whence:     node.IsFrom,
		Star:       node.IsStar,
		AliasStart: -1,
		AliasEnd:   -1,
	}
	stmtStart := prevPubStart(an.src, node.Token.Pos.Offset)
	stmtEnd := scanStatementEnd(an.src, stmtStart)
	if stmtEnd < stmtStart {
		stmtEnd = stmtStart
	}
	info.StmtStart = stmtStart
	info.StmtEnd = stmtEnd
	info.StmtRange = an.src.RangeFromOffsets(stmtStart, stmtEnd)

	if node.Path != nil {
		info.RawPath = node.Path.Value
		start, end, innerStart, innerEnd := an.stringSpan(node.Path)
		info.PathStart, info.PathEnd = start, end
		info.InnerStart, info.InnerEnd = innerStart, innerEnd
		info.PathRange = an.src.RangeFromOffsets(start, end)
		info.InnerRange = an.src.RangeFromOffsets(innerStart, innerEnd)
		if an.w != nil {
			baseDir := an.w.BaseDir(an.doc)
			abs, err := an.w.ResolveImport(baseDir, info.RawPath)
			if err != nil {
				info.ResolveErr = err
			} else {
				info.Path = abs
				info.Module = an.w.Module(abs)
			}
		}
	}
	an.a.Imports = append(an.a.Imports, info)

	// Path itself is hoverable/clickable.
	if node.Path != nil {
		occ := an.addOccurrence(info.RawPath, info.InnerStart, info.InnerEnd, OccImportPath, nil)
		occ.Import = info
	}

	if !node.IsFrom {
		alias := ""
		if node.Alias != nil {
			alias = node.Alias.Value
		} else {
			base := filepath.Base(info.RawPath)
			alias = strings.TrimSuffix(base, ".zd")
			if alias == "" {
				alias = info.RawPath
			}
		}
		info.Alias = alias
		info.ImplicitAlias = node.Alias == nil
		var aliasStart, aliasEnd int
		if node.Alias != nil {
			aliasStart, aliasEnd = an.identSpan(node.Alias)
			info.AliasStart, info.AliasEnd = aliasStart, aliasEnd
			info.AliasRange = an.src.RangeFromOffsets(aliasStart, aliasEnd)
		} else {
			aliasStart = info.PathStart
			aliasEnd = info.PathStart
			info.AliasStart, info.AliasEnd = aliasStart, aliasEnd
			info.AliasRange = info.PathRange
		}
		sym := &Symbol{
			Name:       alias,
			Kind:       SymModule,
			Detail:     "module " + info.RawPath,
			DefURI:     an.doc.URI,
			DefStart:   aliasStart,
			DefEnd:     aliasEnd,
			DeclStart:  info.StmtStart,
			DefRange:   info.AliasRange,
			FullRange:  info.StmtRange,
			ModulePath: info.Path,
			RawPath:    info.RawPath,
			Module:     info.Module,
			Synthetic:  node.Alias == nil,
			Renamable:  node.Alias != nil,
			Public:     false,
		}
		info.AliasSymbol = sym
		sc.define(alias, sym)
		an.addSymbol(sym)
		if node.Alias != nil {
			occ := an.addOccurrence(alias, aliasStart, aliasEnd, OccImportAlias, sym)
			occ.Import = info
		}
		return
	}

	// from "path" import ...
	if node.IsStar {
		if info.Module != nil {
			names := info.Module.ExportNames()
			for _, name := range names {
				target := info.Module.Exports[name]
				if target == nil {
					continue
				}
				sym := &Symbol{
					Name:      name,
					Kind:      SymImported,
					DefURI:    target.DefURI,
					DefStart:  target.DefStart,
					DefEnd:    target.DefEnd,
					DeclStart: info.StmtStart,
					DefRange:  target.DefRange,
					FullRange: target.DefRange,
					Target:    target,
					Synthetic: true,
					Renamable: false,
				}
				sc.define(name, sym)
				an.addSymbol(sym)
			}
		}
		return
	}
	for _, ident := range node.Names {
		if ident == nil {
			continue
		}
		start, end := an.identSpan(ident)
		nameInfo := &ImportName{
			Name:  ident.Value,
			Start: start,
			End:   end,
			Range: an.src.RangeFromOffsets(start, end),
			Ident: ident,
		}
		var target *Symbol
		if info.Module != nil && info.Module.Source != nil {
			target = info.Module.Exports[ident.Value]
			if target == nil {
				if _, ok := info.Module.All[ident.Value]; ok {
					nameInfo.Private = true
				} else {
					nameInfo.Missing = true
				}
			}
		}
		sym := &Symbol{
			Name:      ident.Value,
			Kind:      SymImported,
			Detail:    "import " + ident.Value,
			DefURI:    an.doc.URI,
			DefStart:  start,
			DefEnd:    end,
			DeclStart: info.StmtStart,
			DefRange:  nameInfo.Range,
			FullRange: nameInfo.Range,
			Target:    target,
			Renamable: false,
		}
		if target != nil {
			sym.Detail = target.EffectiveDetail()
		}
		nameInfo.Symbol = sym
		nameInfo.Target = target
		sc.define(ident.Value, sym)
		an.addSymbol(sym)
		occ := an.addOccurrence(ident.Value, start, end, OccImportName, sym)
		occ.Import = info
		info.Names = append(info.Names, nameInfo)
	}
}

// === Analysis queries ===

// Canonical follows imported bindings to the declaration they refer to so
// references and rename work across modules.
func (s *Symbol) Canonical() *Symbol {
	for s != nil && s.Kind == SymImported && s.Target != nil {
		s = s.Target
	}
	return s
}

func (o *Occurrence) CanonicalSymbol() *Symbol {
	if o == nil || o.Symbol == nil {
		return nil
	}
	return o.Symbol.Canonical()
}

func (o *Occurrence) CanonicalKey() string {
	if o == nil {
		return ""
	}
	if sym := o.CanonicalSymbol(); sym != nil {
		return sym.Key()
	}
	return ""
}

func (o *Occurrence) IsDeclaration() bool {
	if o == nil {
		return false
	}
	switch o.Kind {
	case OccDeclaration, OccImportAlias, OccImportName:
		return true
	default:
		return false
	}
}

func (a *Analysis) ScopeAt(offset int) *scope {
	if a == nil || a.Root == nil {
		return nil
	}
	var best *scope
	for _, s := range a.Scopes {
		if !s.contains(offset) {
			continue
		}
		if best == nil || s.depth > best.depth || (s.depth == best.depth && (s.end-s.start) < (best.end-best.start)) {
			best = s
		}
	}
	if best == nil {
		return a.Root
	}
	return best
}

func (a *Analysis) OccurrenceAt(offset int) *Occurrence {
	if a == nil {
		return nil
	}
	var best *Occurrence
	for _, o := range a.Occurrences {
		if o == nil {
			continue
		}
		if offset < o.Start || offset > o.End {
			continue
		}
		// Prefer a containing token to a token whose end merely touches the
		// cursor, and prefer the narrower token when ranges touch.
		if best == nil {
			best = o
			continue
		}
		strictNew := offset < o.End
		strictOld := offset < best.End
		if strictNew && !strictOld {
			best = o
		} else if strictNew == strictOld && (o.End-o.Start) < (best.End-best.Start) {
			best = o
		} else if strictNew == strictOld && (o.End-o.Start) == (best.End-best.Start) && o.Start > best.Start {
			best = o
		}
	}
	if best != nil {
		return best
	}
	// Also accept an occurrence that ends exactly at the cursor (the cursor
	// places hover requests at word boundaries in several editors).
	for _, o := range a.Occurrences {
		if o != nil && offset == o.End {
			if best == nil || (o.End-o.Start) < (best.End-best.Start) {
				best = o
			}
		}
	}
	return best
}

func (a *Analysis) OccurrenceAtPosition(pos prt.Position) *Occurrence {
	if a == nil || a.Source == nil {
		return nil
	}
	return a.OccurrenceAt(a.Source.PositionToOffset(pos))
}

// VisibleSymbols returns the names in scope at offset, innermost first
// (shadowed bindings are suppressed).
func (a *Analysis) VisibleSymbols(offset int) []*Symbol {
	if a == nil {
		return nil
	}
	sc := a.ScopeAt(offset)
	seen := make(map[string]bool)
	var out []*Symbol
	for cur := sc; cur != nil; cur = cur.parent {
		for _, sym := range cur.order {
			if sym == nil || sym.Name == "" || seen[sym.Name] {
				continue
			}
			seen[sym.Name] = true
			out = append(out, sym)
		}
	}
	return out
}

func (a *Analysis) ImportByName(raw string) *ImportInfo {
	for _, imp := range a.Imports {
		if imp != nil && imp.RawPath == raw {
			return imp
		}
	}
	return nil
}

// ImportAt returns the import whose path or statement contains offset.
func (a *Analysis) ImportAt(offset int) *ImportInfo {
	for _, imp := range a.Imports {
		if imp == nil {
			continue
		}
		if offset >= imp.StmtStart && offset <= imp.StmtEnd {
			return imp
		}
	}
	return nil
}

// DeclarationsInRange returns non-synthetic declarations in a source range.
func (a *Analysis) DeclarationsInRange(start, end int) []*Symbol {
	var out []*Symbol
	for _, sym := range a.Symbols {
		if sym == nil || sym.Synthetic {
			continue
		}
		if sym.DefStart >= start && sym.DefStart <= end {
			out = append(out, sym)
		}
	}
	return out
}

package lsp

import (
	"strconv"
	"strings"

	lx "github.com/theawakener0/Zod/lexer"
	ps "github.com/theawakener0/Zod/parser"
	prt "github.com/tliron/glsp/protocol_3_16"
)

func Analyze(uri, source string) []prt.Diagnostic {
	l := lx.New(source)
	p := ps.New(l)
	_ = p.ParseProgram()

	var diags []prt.Diagnostic
	for _, msg := range p.Errors() {
		line, col, text := parseErrorPos(msg)
		if line < 1 {
			line = 1
		}
		if col < 1 {
			col = 1
		}

		start := prt.Position{Line: uint32(line - 1), Character: uint32(col - 1)}
		end := prt.Position{Line: uint32(line - 1), Character: uint32(col)}

		diags = append(diags, prt.Diagnostic{
			Range: prt.Range{Start: start, End: end},
			Severity: severityPtr(prt.DiagnosticSeverityError),
			Source: strPtr("zod"),
			Message: text,
		})
	}
	return diags
}

func parseErrorPos(msg string) (line, col int, text string) {
	parts := strings.SplitN(msg, ":", 2)
	if len(parts) != 2 {
		return 0, 0, msg
	}

	loc := strings.SplitN(parts[0], ":", 2)
	if len(loc) != 2 {
		return 0, 0, msg
	}
	
	line, _ = strconv.Atoi(loc[0])
	col, _ = strconv.Atoi(loc[1])

	return line, col, parts[1]
}

func severityPtr(s prt.DiagnosticSeverity) *prt.DiagnosticSeverity { return &s }
func strPtr(s string) *string { return &s }



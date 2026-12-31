package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    cliOptions
		wantErr string
	}{
		{name: "no args starts REPL", args: nil, want: cliOptions{}},
		{name: "help flag", args: []string{"--help"}, want: cliOptions{showHelp: true}},
		{name: "h flag", args: []string{"-h"}, want: cliOptions{showHelp: true}},
		{name: "help command", args: []string{"help"}, want: cliOptions{showHelp: true}},
		{name: "help topic", args: []string{"help", "len"}, want: cliOptions{showHelp: true, helpTopic: "len"}},
		{name: "version long", args: []string{"--version"}, want: cliOptions{showVersion: true}},
		{name: "version short", args: []string{"-v"}, want: cliOptions{showVersion: true}},
		{name: "check file", args: []string{"check", "a.zd"}, want: cliOptions{file: "a.zd", check: true}},
		{name: "check without file", args: []string{"check"}, wantErr: "check requires a file argument"},
		{name: "lsp command", args: []string{"lsp"}, want: cliOptions{runLSP: true}},
		{name: "run file", args: []string{"a.zd"}, want: cliOptions{file: "a.zd"}},
		{
			name: "run file with args",
			args: []string{"a.zd", "x", "y"},
			want: cliOptions{file: "a.zd", scriptArgs: []string{"x", "y"}},
		},
		{
			name: "run file with dashdash args",
			args: []string{"a.zd", "--", "-flag", "x"},
			want: cliOptions{file: "a.zd", scriptArgs: []string{"-flag", "x"}},
		},
		{
			name: "leading dashdash",
			args: []string{"--", "a.zd", "x"},
			want: cliOptions{file: "a.zd", scriptArgs: []string{"x"}},
		},
		{name: "dashdash without file", args: []string{"--"}, wantErr: "missing file argument"},
		{
			name: "eng vm compat",
			args: []string{"--eng=vm", "a.zd", "x"},
			want: cliOptions{file: "a.zd", scriptArgs: []string{"x"}},
		},
		{name: "eng eval removed", args: []string{"--eng=eval", "a.zd"}, wantErr: "eval engine was removed"},
		{name: "eng unknown", args: []string{"--eng=nope"}, wantErr: "unknown engine"},
		{name: "unknown option", args: []string{"--bogus"}, wantErr: "unknown option --bogus"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseArgs(tt.args)
			if tt.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error containing %q, got nil (opts=%+v)", tt.wantErr, got)
				}
				if !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error = %q, want to contain %q", err.Error(), tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("opts = %+v, want %+v", got, tt.want)
			}
		})
	}
}

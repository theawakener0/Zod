package main

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strings"

	"github.com/theawakener0/Zod/lsp"
	obj "github.com/theawakener0/Zod/object"
	"github.com/theawakener0/Zod/repl"
)

const Banner = ` 
                                                 
▄▄▄▄▄▄▄▄▄          ▄▄ ▄▄▄                        
▀▀▀▀▀████          ██ ███                        
   ▄███▀  ▄███▄ ▄████ ███       ▀▀█▄ ████▄ ▄████ 
 ▄███▀    ██ ██ ██ ██ ███      ▄█▀██ ██ ██ ██ ██ 
█████████ ▀███▀ ▀████ ████████ ▀█▄██ ██ ██ ▀████ 
                                              ██ 
                                            ▀▀▀  
`

var version = "v0.8.0"

const usageText = `Zod - a friendly scripting language

Usage:
  zod [file] [args...]     Run a script, or start the REPL when no file is given
  zod check <file>         Parse and compile a file without running it
  zod lsp                  Run the built-in language server over stdio
  zod help [topic]         Show help for a topic (Zodox, the built-in manual)

Options:
  -h, --help               Show this help
  -v, --version            Show version

Script arguments after the file (optionally after --) are available to the
script via std/os args().
`

type cliOptions struct {
	file        string
	scriptArgs  []string
	showVersion bool
	showHelp    bool
	helpTopic   string
	check       bool
	runLSP      bool
}

func runOptions(file string, rest []string) cliOptions {
	if len(rest) > 0 && rest[0] == "--" {
		rest = rest[1:]
	}
	if len(rest) == 0 {
		rest = nil
	}
	return cliOptions{file: file, scriptArgs: rest}
}

func parseArgs(args []string) (cliOptions, error) {
	// Compatibility: --eng=vm used to be accepted before the file name.
	if len(args) > 0 && args[0] == "--eng=vm" {
		args = args[1:]
	}
	if len(args) == 0 {
		return cliOptions{}, nil
	}

	first := args[0]
	switch {
	case first == "-v" || first == "--version":
		return cliOptions{showVersion: true}, nil
	case first == "-h" || first == "--help":
		return cliOptions{showHelp: true}, nil
	case first == "--eng=eval":
		return cliOptions{}, fmt.Errorf("the eval engine was removed in %s; use the VM (default) or --eng=vm", version)
	case strings.HasPrefix(first, "--eng="):
		return cliOptions{}, fmt.Errorf("unknown engine %s (expected --eng=vm)", first)
	case first == "help":
		opts := cliOptions{showHelp: true}
		if len(args) > 1 {
			opts.helpTopic = args[1]
		}
		return opts, nil
	case first == "check":
		if len(args) < 2 {
			return cliOptions{}, fmt.Errorf("check requires a file argument\nusage: zod check <file>")
		}
		return cliOptions{file: args[1], check: true}, nil
	case first == "lsp":
		return cliOptions{runLSP: true}, nil
	case first == "--":
		if len(args) < 2 {
			return cliOptions{}, fmt.Errorf("missing file argument after --")
		}
		return runOptions(args[1], args[2:]), nil
	case strings.HasPrefix(first, "-") && first != "-":
		return cliOptions{}, fmt.Errorf("unknown option %s\nrun 'zod --help' for usage", first)
	default:
		return runOptions(first, args[1:]), nil
	}
}

func main() {
	installSignalCleanup()
	os.Exit(run())
}

func run() int {
	opts, err := parseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if opts.showVersion {
		fmt.Printf("zod %s\n", version)
		return 0
	}
	if opts.runLSP {
		if err := lsp.RunStdio(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}
	if opts.showHelp {
		if opts.helpTopic != "" {
			text, ok := obj.HelpText(opts.helpTopic)
			if !ok {
				fmt.Fprintf(os.Stderr, "zod help: no documentation for %q\n", opts.helpTopic)
				if suggestion := obj.HelpSuggestion(opts.helpTopic); suggestion != "" {
					fmt.Fprintf(os.Stderr, "did you mean %q? try: zod help %s\n", suggestion, suggestion)
				}
				return 1
			}
			fmt.Println(text)
			return 0
		}
		fmt.Print(usageText)
		return 0
	}

	defer obj.TermCleanup()

	if opts.file != "" {
		source, err := os.ReadFile(opts.file)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		if opts.check {
			if err := repl.Check(string(source), filepath.Dir(opts.file)); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			return 0
		}
		obj.ScriptArgs = opts.scriptArgs
		err = repl.Execute(string(source), os.Stdout, filepath.Dir(opts.file))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	}

	printWelcome()
	repl.Start(os.Stdin, os.Stdout)
	return 0
}

func printWelcome() {
	current, err := user.Current()
	if err != nil {
		panic(err)
	}

	fmt.Printf("\x1b[0;34m%s\x1b[0m\n", Banner)
	fmt.Printf("\nHello %s! Type the command here.\n", current.Username)
}

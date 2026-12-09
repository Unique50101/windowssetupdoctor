package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"

	"github.com/Unique50101/windowssetupdoctor/internal/doctor"
)

var version = "dev"

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr, os.Getenv)) }

func run(args []string, stdout, stderr io.Writer, env func(string) string) int {
	if len(args) > 0 {
		switch args[0] {
		case "--version", "version":
			fmt.Fprintln(stdout, "Windows Setup Doctor", version)
			return 0
		case "--help", "-h", "help":
			usage(stdout)
			return 0
		case "scan":
			args = args[1:]
		default:
			fmt.Fprintln(stderr, "Expected scan, --version, or --help.")
			return 2
		}
	}
	flags := flag.NewFlagSet("scan", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { usage(stderr); flags.PrintDefaults() }
	root := flags.String("workspace", ".", "existing workspace directory")
	format := flags.String("format", "text", "report format: text or json")
	editor := flags.String("editor-python", "", "absolute path reported by the editor")
	source := flags.String("source", "current-process", "PATH source label (current-process or vscode-extension-host)")
	redact := flags.Bool("redact", false, "omit raw paths and project configuration in the report")
	fail := flags.String("fail-on", "", "exit with status 1 if a finding meets this level: warning or error")
	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 || *format != "text" && *format != "json" ||
		*fail != "" && *fail != "warning" && *fail != "error" ||
		*source != "current-process" && *source != "vscode-extension-host" {
		fmt.Fprintln(stderr, "Invalid scan options; see --help.")
		return 2
	}
	r, err := doctor.Scan(doctor.Options{Workspace: *root, EditorPython: *editor, Path: env("PATH"),
		VirtualEnv: env("VIRTUAL_ENV"), CondaPrefix: env("CONDA_PREFIX"), Source: *source})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if *redact {
		r = r.Redacted()
	}
	if *format == "json" {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(r); err != nil {
			fmt.Fprintln(stderr, "Could not encode diagnostic output.")
			return 2
		}
	} else {
		writeText(stdout, r)
	}
	if *fail != "" {
		for _, f := range r.Findings {
			if doctor.Severity(f.Severity) >= doctor.Severity(*fail) {
				return 1
			}
		}
	}
	return 0
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "Windows Setup Doctor: read-only Python and Node setup diagnostics")
	fmt.Fprintln(w, "Usage: windowssetupdoctor scan [--workspace PATH] [--format text|json] [--redact]")
	fmt.Fprintln(w, "       windowssetupdoctor --version")
	fmt.Fprintln(w, "Exit status: 0 report produced, 1 finding meets --fail-on, 2 usage or scan error.")
}

func writeText(w io.Writer, r doctor.Report) {
	fmt.Fprintf(w, "Windows Setup Doctor (%s)\nWorkspace: %s\nPATH source: %s\n\n", safe(r.Platform), safe(r.Workspace), safe(r.Source))
	for _, t := range r.Tools {
		p := t.Path
		if p == "" {
			p = "not found"
		}
		if t.Version != "" {
			p += " (" + t.Version + "; " + t.Evidence + ")"
		}
		fmt.Fprintf(w, "%-14s %s\n", safe(t.Name)+":", safe(p))
	}
	if len(r.Findings) == 0 {
		fmt.Fprintln(w, "\nNo findings in the checks performed.")
		return
	}
	for _, f := range r.Findings {
		fmt.Fprintf(w, "\n[%s] %s (%s)\n%s\nNext: %s\n", strings.ToUpper(safe(f.Severity)), safe(f.Title), safe(f.Code), safe(f.Detail), safe(f.Fix))
	}
}

func safe(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return '�'
		}
		return r
	}, s)
}

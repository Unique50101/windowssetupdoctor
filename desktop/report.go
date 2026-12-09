// Package main displays reports produced by the Windows Setup Doctor CLI.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxOutput = 1024 * 1024

var errOutputLimit = errors.New("diagnostic report exceeded the size limit")

// limitedBuffer implements io.Writer so exec.Command can stop oversized output
// without ever retaining more than its configured limit.
type limitedBuffer struct {
	data bytes.Buffer
	max  int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if len(p) > b.max-b.data.Len() {
		return 0, errOutputLimit
	}
	return b.data.Write(p)
}

func (b *limitedBuffer) Bytes() []byte { return b.data.Bytes() }

type finding struct {
	Code     string
	Severity string
	Title    string
	Detail   string
	Fix      string
}

type report struct {
	SchemaVersion int
	Platform      string
	Source        string
	Findings      []finding
	Tools         []struct {
		Name, Path, Version, Evidence string
	}
}

func decode(data []byte) (report, error) {
	var item report
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if len(data) > maxOutput || !utf8.Valid(data) || json.Unmarshal(data, &item) != nil ||
		item.SchemaVersion != 1 || item.Platform != "windows" ||
		item.Findings == nil || len(item.Findings) > 256 || len(item.Tools) > 64 {
		return report{}, errors.New("the scanner returned an unsupported diagnostic report")
	}
	return item, nil
}

func clean(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			switch r {
			case '\n', '\r', '\t':
				b.WriteByte(' ')
			default:
				b.WriteRune('�')
			}
		} else {
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

func render(item report, redact bool) string {
	var b strings.Builder
	line := func(s string) { b.WriteString(s); b.WriteString("\r\n") }
	line("SETUP REPORT")
	line("Environment: Windows desktop app")
	if redact {
		line("Private paths are hidden; review the report before sharing.")
	}
	line("")
	if len(item.Findings) == 0 {
		line("No findings in the checks performed.")
	}
	for _, entry := range item.Findings {
		line(fmt.Sprintf("[%s] %s", strings.ToUpper(clean(entry.Severity)), clean(entry.Title)))
		if detail := clean(entry.Detail); detail != "" {
			line(detail)
		}
		if fix := clean(entry.Fix); fix != "" {
			line("Next: " + fix)
		}
		if code := clean(entry.Code); code != "" {
			line("Check: " + code)
		}
		line("")
	}
	if len(item.Tools) > 0 {
		line("TOOLS")
		for _, tool := range item.Tools {
			summary := clean(tool.Name)
			if version := clean(tool.Version); version != "" {
				summary += "   " + version
			}
			if path := clean(tool.Path); !redact && path != "" {
				summary += "   " + path
			}
			line(summary)
		}
	}
	return b.String()
}

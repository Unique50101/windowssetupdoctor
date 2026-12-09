package main

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

const exampleReport = `{"schemaVersion":1,"platform":"windows","source":"[redacted]","findings":[{"code":"PYTHON_PATH_MISMATCH","severity":"warning","title":"Different Python","detail":"[redacted]","fix":"Select your intended interpreter."}],"tools":[{"name":"Python","path":"C:\\Users\\Example\\python.exe","version":"3.12.4"}]}`

func TestDecodeAndRender(t *testing.T) {
	value, err := decode([]byte(exampleReport))
	if err != nil {
		t.Fatal(err)
	}
	raw := render(value, false)
	for _, expected := range []string{"[WARNING] Different Python", "3.12.4", "Example", "PYTHON_PATH_MISMATCH", "Next: Select your intended interpreter."} {
		if !strings.Contains(raw, expected) {
			t.Errorf("report doesn't contain %q", expected)
		}
	}
	private := render(value, true)
	if strings.Contains(private, "Example") || !strings.Contains(private, "Private paths are hidden") {
		t.Fatalf("private render retained a path: %s", private)
	}
}

func TestDecodeLimits(t *testing.T) {
	inputs := []string{
		`{"schemaVersion":2,"platform":"windows","findings":[]}`,
		`{"schemaVersion":1,"platform":"linux","findings":[]}`,
		`{"schemaVersion":1,"platform":"windows","findings":null}`,
		exampleReport + "{}",
		strings.Repeat(" ", maxOutput+1) + exampleReport,
	}
	for i, input := range inputs {
		if _, err := decode([]byte(input)); err == nil {
			t.Errorf("invalid input %d was accepted", i)
		}
	}
	if _, err := decode(append([]byte{0xef, 0xbb, 0xbf}, []byte(exampleReport)...)); err != nil {
		t.Fatalf("valid BOM-prefixed report rejected: %v", err)
	}
}

func TestLimitedBufferWithIOCopy(t *testing.T) {
	w := limitedBuffer{max: 16}
	if _, err := io.Copy(&w, strings.NewReader("valid")); err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(&w, bytes.NewReader(make([]byte, 32))); !errors.Is(err, errOutputLimit) {
		t.Fatalf("copy didn't enforce cap: %v", err)
	}
	if got := string(w.Bytes()); got != "valid" {
		t.Fatalf("bad retained output: %q", got)
	}
}

func TestControlCharactersAreNotPassedToWindowsControls(t *testing.T) {
	got := clean("a\x00b\n\u202ec\td")
	if got != "a�b �c d" {
		t.Fatalf("unexpected sanitization: %q", got)
	}
}

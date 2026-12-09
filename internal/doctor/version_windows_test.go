//go:build windows

package doctor

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadsWindowsVersionMetadataWithoutExecuting(t *testing.T) {
	path := filepath.Join(os.Getenv("SystemRoot"), "System32", "kernel32.dll")
	if !filepath.IsAbs(path) {
		t.Fatal("Windows SystemRoot is unavailable")
	}
	if !platformLocalPath(path) {
		t.Fatalf("expected a local Windows system folder: %s", path)
	}
	v, source := platformVersion(path)
	if v == "" || source != "windows-file-version" {
		t.Fatalf("could not read Windows file metadata: %q %q", v, source)
	}
}

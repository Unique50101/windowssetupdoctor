//go:build windows

package doctor

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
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

func TestWindowsShortAndLongPathsDoNotCreateSetupMismatches(t *testing.T) {
	root := filepath.Join(t.TempDir(), "project with spaces")
	makeFile(t, root, filepath.Join(".venv", "pyvenv.cfg"), "version = 3.12")
	p := makeFile(t, root, filepath.Join(".venv", "Scripts", "python.exe"), "no executable code")
	makeFile(t, root, filepath.Join(".venv", "Scripts", "pip.exe"), "no executable code")
	longPath, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	input, err := syscall.UTF16PtrFromString(longPath)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]uint16, 32768)
	n, err := syscall.GetShortPathName(input, &buf[0], uint32(len(buf)))
	if err != nil || n == 0 || n >= uint32(len(buf)) {
		t.Skipf("8.3 names unavailable on the fixture volume: %v", err)
	}
	shortPath := syscall.UTF16ToString(buf[:n])
	if strings.EqualFold(shortPath, longPath) || !strings.ContainsRune(shortPath, '~') {
		t.Skip("8.3 names unavailable on the fixture volume")
	}
	if !samePath(shortPath, longPath, true) {
		t.Fatalf("the same local Python has two spellings: %q, %q", shortPath, longPath)
	}
	if !containsInstallPath(filepath.Dir(filepath.Dir(longPath)), shortPath, true) {
		t.Fatal("8.3 name made the venv look inactive")
	}
	path := filepath.Dir(shortPath) + ";" + filepath.Dir(longPath)
	r, err := mockWindows().scan(Options{Workspace: root, EditorPython: longPath, VirtualEnv: filepath.Dir(filepath.Dir(longPath)), Path: path})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Findings) != 0 {
		t.Fatalf("a spelling difference is not a setup mismatch: %+v", r.Findings)
	}
}

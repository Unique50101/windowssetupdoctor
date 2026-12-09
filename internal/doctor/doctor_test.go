package doctor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	// Deliberately not runnable content: diagnosis must work without exec.
	if err := os.WriteFile(p, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return p
}

func mockWindows() scanner {
	return scanner{goos: "windows", stat: os.Stat, ver: func(p string) (string, string) {
		if filepath.Base(p) == "node.exe" {
			return "20.11.0", "windows-file-version"
		}
		return "", ""
	}}
}

func hasCode(r Report, code string) bool {
	for _, f := range r.Findings {
		if f.Code == code {
			return true
		}
	}
	return false
}

func requireCodes(t *testing.T, r Report, codes ...string) {
	t.Helper()
	for _, c := range codes {
		if !hasCode(r, c) {
			t.Errorf("expected %s, observed %+v", c, r.Findings)
		}
	}
}

func TestDiagnosesWorkspaceEditorAndPathTogether(t *testing.T) {
	root := t.TempDir()
	makeFile(t, root, "package.json", `{"engines":{"node":">=22 <24"}}`)
	makeFile(t, root, ".nvmrc", "22")
	makeFile(t, root, ".node-version", "20.11.0")
	makeFile(t, root, "requirements.txt", "pytest")
	makeFile(t, root, filepath.Join(".venv", "pyvenv.cfg"), "version = 3.12")
	ep := makeFile(t, root, filepath.Join(".venv", "Scripts", "python.exe"), "not an executable")
	python := makeFile(t, root, filepath.Join("testing only", "python.exe"), "not an executable")
	makeFile(t, root, filepath.Join("second", "python.exe"), "not an executable")
	pip := makeFile(t, root, filepath.Join("pip-tools", "pip.exe"), "not an executable")
	node := makeFile(t, root, filepath.Join("node", "node.exe"), "not an executable")
	npm := makeFile(t, root, filepath.Join("npm", "npm.cmd"), "not an executable")
	path := strings.Join([]string{"relative-path", filepath.Dir(python), filepath.Dir(python), filepath.Dir(pip), filepath.Dir(node), filepath.Dir(npm), filepath.Join(root, "second")}, ";")
	r, err := mockWindows().scan(Options{Workspace: root, EditorPython: ep, Path: path, VirtualEnv: filepath.Join(root, ".venv"), Source: "vscode-extension-host"})
	if err != nil {
		t.Fatal(err)
	}
	if r.SchemaVersion != 1 || len(r.Tools) != 5 || r.Tools[0].Path != python || len(r.Tools[0].Candidates) != 2 || r.Source != "vscode-extension-host" {
		t.Fatalf("incorrect report: %+v", r)
	}
	requireCodes(t, r, "PYTHON_EDITOR_MISMATCH", "PYTHON_MULTIPLE_PATHS", "PYTHON_ENV_PATH_MISMATCH", "PYTHON_PROJECT_VENV_NOT_ACTIVE", "PIP_PATH_MISMATCH", "NODE_PINS_CONFLICT", "NODE_ENGINE_MISMATCH", "NODE_PIN_MISMATCH", "NPM_PATH_MISMATCH")
}

func TestMatchingVenvAndNodeAreNotFlagged(t *testing.T) {
	root := t.TempDir()
	makeFile(t, root, "package.json", `{"engines":{"node":"^20.9 || >=22"}}`)
	makeFile(t, root, ".node-version", "20.x.x")
	makeFile(t, root, filepath.Join(".venv", "pyvenv.cfg"), "version = 3.12")
	ep := makeFile(t, root, filepath.Join(".venv", "Scripts", "python.exe"), "not an executable")
	makeFile(t, root, filepath.Join(".venv", "Scripts", "pip.exe"), "not an executable")
	node := makeFile(t, root, filepath.Join("node", "node.exe"), "not an executable")
	makeFile(t, root, filepath.Join("node", "npm.cmd"), "not an executable")
	path := strings.Join([]string{filepath.Dir(ep), filepath.Dir(node)}, ";")
	r, err := mockWindows().scan(Options{Workspace: root, EditorPython: ep, Path: path, VirtualEnv: filepath.Join(root, ".venv")})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Findings) != 0 {
		t.Fatalf("unexpected findings: %+v", r.Findings)
	}
	data, err := json.Marshal(r)
	if err != nil || !strings.Contains(string(data), `"findings":[]`) {
		t.Fatalf("schema: %s, %v", data, err)
	}
}

func TestWindowsAppsEntryIsNotProbed(t *testing.T) {
	root := t.TempDir()
	alias := makeFile(t, root, filepath.Join("WindowsApps", "python.exe"), "no exec")
	bin := makeFile(t, root, filepath.Join("real", "python.exe"), "no exec")
	probed := false
	s := mockWindows()
	s.ver = func(p string) (string, string) { probed = true; return "", "" }
	r, err := s.scan(Options{Workspace: root, Path: filepath.Dir(alias) + ";" + filepath.Dir(bin)})
	if err != nil {
		t.Fatal(err)
	}
	if probed {
		t.Fatal("alias version metadata should not be inspected")
	}
	requireCodes(t, r, "PYTHON_WINDOWS_APPS_ALIAS", "PYTHON_MULTIPLE_PATHS")
}

func TestRedactionRemovesPathsAndRawProjectText(t *testing.T) {
	root := t.TempDir()
	unique := "PRIVATETESTFIELD"
	makeFile(t, root, "package.json", `{"engines":{"node":">=22"}}`)
	makeFile(t, root, ".nvmrc", "lts/"+unique)
	p := makeFile(t, root, filepath.Join(unique, "node.exe"), "not exec")
	r, err := mockWindows().scan(Options{Workspace: root, Path: filepath.Dir(p)})
	if err != nil {
		t.Fatal(err)
	}
	redacted := r.Redacted()
	data, err := json.Marshal(redacted)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{unique, "22"} {
		if strings.Contains(string(data), private) {
			t.Fatalf("private input retained in report: %s", data)
		}
	}
	if redacted.Tools[2].Path != "[redacted]" || r.Tools[2].Path != p || r.Node.NVMRC == "" {
		t.Fatalf("redaction mutated original or missed path: %+v %+v", redacted, r)
	}
}

func TestExternalLinkedConfigIsNotRead(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	p := makeFile(t, outside, "outside.json", `{"engines":{"node":"999"}}`)
	if err := os.Symlink(p, filepath.Join(root, "package.json")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	r, err := mockWindows().scan(Options{Workspace: root})
	if err != nil {
		t.Fatal(err)
	}
	requireCodes(t, r, "PACKAGE_JSON_SKIPPED")
	if r.Node.Engines != "" {
		t.Fatal("read a config outside the workspace")
	}
}

func TestOversizedConfigNotRead(t *testing.T) {
	root := t.TempDir()
	makeFile(t, root, "package.json", strings.Repeat(" ", maxConfig+1))
	r, err := mockWindows().scan(Options{Workspace: root})
	if err != nil {
		t.Fatal(err)
	}
	requireCodes(t, r, "PACKAGE_JSON_SKIPPED")
}

func TestInvalidManifestDoesNotStopReport(t *testing.T) {
	root := t.TempDir()
	makeFile(t, root, "package.json", "{bad json")
	makeFile(t, root, "requirements.txt", "pytest")
	r, err := mockWindows().scan(Options{Workspace: root})
	if err != nil {
		t.Fatal(err)
	}
	requireCodes(t, r, "PACKAGE_JSON_INVALID", "NODE_NOT_FOUND", "PYTHON_NOT_FOUND")
}

func TestPathLimitAndRelativeEntries(t *testing.T) {
	d := t.TempDir()
	dirs, limited := parsePath(strings.Repeat("relative;", maxPathEntries)+d, true)
	if !limited || len(dirs) != 0 {
		t.Fatalf("unexpected PATH resolution: %v limit %t", dirs, limited)
	}
	dirs, limited = parsePath(";relative;\""+d+"\";"+d, true)
	if limited || len(dirs) != 1 || dirs[0] != d {
		t.Fatalf("unexpected PATH resolution: %v limit %t", dirs, limited)
	}
}

func TestStableNodeRangeChecks(t *testing.T) {
	cases := []struct {
		installed, spec string
		match, known    bool
	}{
		{"22.4.1", ">=20 <23", true, true},
		{"23.0.0", ">=20 <23", false, true},
		{"22.4.1", ">= 22.2.0", true, true},
		{"20.4.1", "^18 || ^20.0", true, true},
		{"19.4.1", "^18 || ^20.0", false, true},
		{"22.4.1", "22.4.x", true, true},
		{"22.5.1", "~22.4.0", false, true},
		{"0.3.4", "^0.3.0", true, true},
		{"0.4.0", "^0.3.0", false, true},
		{"0.0.5", "^0.0.4", false, true},
		{"0.9.8", "^0", true, true},
		{"20.5.0", "<=20", true, true},
		{"20.9.9", ">20", false, true},
		{"20.8.1", "18.1.0 - 22.1.0", false, false},
		{"20.8.1", "lts/*", false, false},
		{"22.4.1", ">=22 || >=28.0.0-pre.1", true, true},
		{"20.8.1", ">=22 || >=28.0.0-pre.1", false, false},
		{"22.4.1", "22.x.1", false, false},
	}
	for _, c := range cases {
		t.Run(c.installed+"/"+c.spec, func(t *testing.T) {
			v, _, ok := parseVersion(c.installed, false)
			if !ok {
				t.Fatalf("test invalid")
			}
			got, known := satisfies(v, c.spec)
			if got != c.match || known != c.known {
				t.Fatalf("match %t equal to %t, known %t equal to %t", got, c.match, known, c.known)
			}
		})
	}
}

func TestUnverifiedNodeMetadataDoesNotClaimVersionConflict(t *testing.T) {
	root := t.TempDir()
	makeFile(t, root, "package.json", `{"engines":{"node":">=22"}}`)
	node := makeFile(t, root, filepath.Join("node", "node.exe"), "no metadata")
	s := mockWindows()
	s.ver = func(string) (string, string) { return "", "" }
	r, err := s.scan(Options{Workspace: root, Path: filepath.Dir(node)})
	if err != nil {
		t.Fatal(err)
	}
	requireCodes(t, r, "NODE_VERSION_UNVERIFIED")
	if hasCode(r, "NODE_ENGINE_MISMATCH") {
		t.Fatal("claimed mismatch without usable metadata")
	}
}

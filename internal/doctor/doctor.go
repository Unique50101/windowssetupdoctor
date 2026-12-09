// Package doctor diagnoses setup issues without invoking discovered executables.
package doctor

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

const (
	maxConfig      = 1 << 20
	maxPathEntries = 512
	maxCandidates  = 12
)

type Options struct {
	Workspace    string
	EditorPython string
	Path         string
	VirtualEnv   string
	CondaPrefix  string
	Source       string
}

type Report struct {
	SchemaVersion int         `json:"schemaVersion"`
	Platform      string      `json:"platform"`
	Architecture  string      `json:"architecture"`
	Workspace     string      `json:"workspace"`
	Source        string      `json:"source"`
	Findings      []Finding   `json:"findings"`
	Tools         []Tool      `json:"tools"`
	Node          ProjectNode `json:"projectNode"`
}

type Finding struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Title    string `json:"title"`
	Detail   string `json:"detail"`
	Fix      string `json:"fix"`
}

type Tool struct {
	Name       string   `json:"name"`
	Path       string   `json:"path,omitempty"`
	Version    string   `json:"version,omitempty"`
	Evidence   string   `json:"evidence,omitempty"`
	Candidates []string `json:"candidates,omitempty"`
}

type ProjectNode struct {
	Engines     string `json:"engines,omitempty"`
	NVMRC       string `json:"nvmrc,omitempty"`
	NodeVersion string `json:"nodeVersion,omitempty"`
}

type scanner struct {
	goos string
	stat func(string) (os.FileInfo, error)
	ver  func(string) (string, string)
}

func Scan(o Options) (Report, error) {
	return scanner{runtime.GOOS, os.Stat, platformVersion}.scan(o)
}

func (s scanner) scan(o Options) (Report, error) {
	root, err := filepath.Abs(o.Workspace)
	if err != nil {
		return Report{}, errors.New("could not resolve workspace")
	}
	if !platformLocalPath(root) {
		return Report{}, errors.New("workspace must be on a local Windows drive")
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return Report{}, errors.New("could not open workspace directory")
	}
	if !platformLocalPath(realRoot) {
		return Report{}, errors.New("workspace must resolve to a local Windows drive")
	}
	fi, err := os.Stat(realRoot)
	if err != nil || !fi.IsDir() {
		return Report{}, errors.New("workspace must be an existing directory")
	}
	if o.EditorPython != "" && (!filepath.IsAbs(o.EditorPython) || !platformLocalPath(o.EditorPython)) {
		return Report{}, errors.New("editor Python must be an absolute local path")
	}
	if o.Source == "" {
		o.Source = "current-process"
	}
	r := Report{SchemaVersion: 1, Platform: s.goos, Architecture: runtime.GOARCH, Workspace: root,
		Source: o.Source, Findings: []Finding{}, Tools: []Tool{}}
	add := func(code, severity, title, detail, fix string) {
		r.Findings = append(r.Findings, Finding{code, severity, title, detail, fix})
	}
	win := s.goos == "windows"
	if !win {
		add("WINDOWS_ONLY", "info", "Windows-specific checks are unavailable on this OS",
			"Project requirements and process PATH can be inspected; Windows file versions cannot.", "Run the Windows build in the shell where the problem occurs.")
	}
	dirs, limited := parsePath(o.Path, win)
	if limited {
		add("PATH_LIMIT", "info", "PATH scan reached its entry limit",
			"Later search directories may not have been inspected.", "Review the current session's PATH for repeated or unnecessary entries.")
	}
	opts := [4][]string{
		{"python", "python3"}, {"pip", "pip3"}, {"node"}, {"npm"},
	}
	if win {
		opts = [4][]string{{"python.exe"}, {"pip.exe", "pip.cmd"}, {"node.exe"}, {"npm.exe", "npm.cmd", "npm.ps1"}}
	}

	for i, name := range []string{"python", "pip", "node", "npm"} {
		tool := s.lookup(name, opts[i], dirs, win)
		if tool.Path != "" && !isStoreAlias(tool.Path, win) && (name == "python" || name == "node") {
			tool.Version, tool.Evidence = s.ver(tool.Path)
		}
		r.Tools = append(r.Tools, tool)
	}
	python, pip, node, npm := r.Tools[0], r.Tools[1], r.Tools[2], r.Tools[3]
	if o.EditorPython != "" {
		editor := Tool{Name: "editor-python", Path: o.EditorPython}
		if present(s.stat, editor.Path) {
			editor.Version, editor.Evidence = s.ver(editor.Path)
		} else {
			add("EDITOR_PYTHON_MISSING", "warning", "The editor's selected Python could not be found",
				o.EditorPython, "Use Python: Select Interpreter and reselect a Python executable that still exists.")
		}
		if python.Path != "" && present(s.stat, editor.Path) && !samePath(editor.Path, python.Path, win) {
			add("PYTHON_EDITOR_MISMATCH", "warning", "Editor Python and process PATH point to different executables",
				"Editor: "+o.EditorPython+"; process PATH: "+python.Path, "Select the intended interpreter in the editor, then open a new terminal and compare with the CLI.")
		}
		r.Tools = append(r.Tools, editor)
	}

	pyProject := existsConfig(realRoot, "pyproject.toml") || existsConfig(realRoot, "requirements.txt") ||
		existsConfig(realRoot, ".python-version") || o.EditorPython != "" || o.VirtualEnv != "" || o.CondaPrefix != ""
	rootVenvFound := existsConfig(realRoot, filepath.Join(".venv", "pyvenv.cfg")) || existsConfig(realRoot, filepath.Join("venv", "pyvenv.cfg"))
	pyProject = pyProject || rootVenvFound
	if python.Path == "" && pyProject {
		add("PYTHON_NOT_FOUND", "warning", "Python was not found on this process's PATH",
			"No matching executable was found in the inspected absolute PATH entries.", "Select or install the project's Python and open a new terminal; if the project uses a virtual environment, activate it there.")
	} else if isStoreAlias(python.Path, win) {
		add("PYTHON_WINDOWS_APPS_ALIAS", "warning", "PATH finds a WindowsApps Python entry first",
			python.Path+" may be a Microsoft Store alias; it was not executed.", "Check which Python should run. If the entry redirects to the Store rather than your intended install, use Manage App Execution Aliases or adjust the order of your user PATH.")
	}
	if len(python.Candidates) > 1 {
		add("PYTHON_MULTIPLE_PATHS", "info", "Multiple Python installations appear on PATH",
			strings.Join(python.Candidates, "; "), "Check the first path against your editor's selected interpreter before installing dependencies.")
	}
	activePrefix, kind := o.VirtualEnv, "virtual environment"
	if activePrefix == "" {
		activePrefix, kind = o.CondaPrefix, "Conda environment"
	}
	if activePrefix != "" && filepath.IsAbs(activePrefix) && (python.Path == "" || !containsInstallPath(activePrefix, python.Path, win)) {
		add("PYTHON_ENV_PATH_MISMATCH", "warning", "The active environment and PATH do not agree",
			"The "+kind+" variable points to "+activePrefix+"; PATH Python is "+showPath(python.Path)+".", "Reactivate the intended environment and rerun the check in the same terminal.")
	}
	if rootVenvFound && python.Path != "" && !containsInstallPath(filepath.Join(realRoot, ".venv"), python.Path, win) &&
		!containsInstallPath(filepath.Join(realRoot, "venv"), python.Path, win) {
		add("PYTHON_PROJECT_VENV_NOT_ACTIVE", "info", "A project virtual environment is not first on process PATH",
			"A workspace venv has pyvenv.cfg; PATH Python is "+python.Path+".", "If the project intends to use that environment, select or activate it rather than installing into the global Python.")
	}
	if python.Path != "" && pip.Path != "" && !isStoreAlias(python.Path, win) && !likelySamePythonPrefix(python.Path, pip.Path, win) {
		add("PIP_PATH_MISMATCH", "warning", "pip and Python appear to come from different locations",
			"Python: "+python.Path+"; pip: "+pip.Path+". This is a path-based finding, not proof of a broken shim.", "Use the intended Python interpreter with -m pip instead of running a bare pip command.")
	}

	nodeProject := existsConfig(realRoot, "package.json") || existsConfig(realRoot, ".nvmrc") || existsConfig(realRoot, ".node-version")
	r.Node = loadNodeProject(realRoot, add)
	if node.Path == "" && nodeProject {
		add("NODE_NOT_FOUND", "warning", "Node.js was not found on this process's PATH",
			"No matching executable was found in the inspected absolute PATH entries.", "Use the Node version declared by the project, then reopen your editor or terminal.")
	}
	if node.Path != "" && npm.Path == "" && nodeProject {
		add("NPM_NOT_FOUND", "info", "An npm launcher was not found on PATH",
			"Node exists on PATH but no matching npm launcher was found. The project may use a different package manager.", "Check the project's package manager and your PATH; don't reinstall until you've chosen the intended toolchain.")
	}
	if len(node.Candidates) > 1 {
		add("NODE_MULTIPLE_PATHS", "info", "Multiple Node installations appear on PATH",
			strings.Join(node.Candidates, "; "), "Confirm the first one matches the Node version required by this project.")
	}
	if node.Path != "" && npm.Path != "" && !samePath(filepath.Dir(node.Path), filepath.Dir(npm.Path), win) {
		add("NPM_PATH_MISMATCH", "info", "npm and Node are in different folders",
			"Node: "+node.Path+"; npm: "+npm.Path+". Some version managers intentionally use separate shims.", "Confirm both are from your intended toolchain; do not remove a shim just because the paths differ.")
	}
	checkNodeVersions(r.Node, node, add)

	sort.SliceStable(r.Findings, func(i, j int) bool {
		return Severity(r.Findings[i].Severity) > Severity(r.Findings[j].Severity)
	})
	return r, nil
}

func Severity(s string) int {
	switch s {
	case "error":
		return 3
	case "warning":
		return 2
	case "info":
		return 1
	default:
		return 0
	}
}

// Redacted returns a report suitable for sharing. Raw details may contain user
// directories or project text; strip them by default rather than guess where.
func (r Report) Redacted() Report {
	r.Workspace = "[redacted]"
	r.Source = "[redacted]"
	r.Node = ProjectNode{}
	r.Findings = append([]Finding{}, r.Findings...)
	r.Tools = append([]Tool{}, r.Tools...)
	for i := range r.Findings {
		r.Findings[i].Detail = "[redacted]"
	}
	for i := range r.Tools {
		if r.Tools[i].Path != "" {
			r.Tools[i].Path = "[redacted]"
		}
		if len(r.Tools[i].Candidates) > 0 {
			r.Tools[i].Candidates = []string{"[redacted]"}
		}
	}
	return r
}

func parsePath(raw string, win bool) ([]string, bool) {
	sep := string(os.PathListSeparator)
	if win {
		sep = ";"
	}
	fields := strings.SplitN(raw, sep, maxPathEntries+1)
	limited := len(fields) > maxPathEntries
	if limited {
		fields = fields[:maxPathEntries]
	}
	var dirs []string
	seen := map[string]bool{}
	for _, v := range fields {
		// Do not emulate working-directory or network-share lookup; the
		// diagnostic must not walk directories relative to an untrusted repo.
		v = strings.Trim(strings.TrimSpace(v), "\"")
		if len(v) > 4096 || !filepath.IsAbs(v) || !platformLocalPath(v) || strings.HasPrefix(v, `\\`) {
			continue
		}
		v = filepath.Clean(v)
		key := v
		if win {
			key = strings.ToLower(platformLongPath(key))
		}
		if !seen[key] {
			seen[key] = true
			dirs = append(dirs, v)
		}
	}
	return dirs, limited
}

func (s scanner) lookup(name string, variants, dirs []string, win bool) Tool {
	t := Tool{Name: name}
	for _, dir := range dirs {
		for _, v := range variants {
			path := filepath.Join(dir, v)
			if !present(s.stat, path) {
				// A Windows Store execution alias is a reparse-point stub,
				// which newer Go versions intentionally mark irregular.
				f, err := os.Lstat(path)
				if !isStoreAlias(path, win) || err != nil || f.Mode()&os.ModeIrregular == 0 {
					continue
				}
			}
			if t.Path == "" {
				t.Path = path
			}
			t.Candidates = append(t.Candidates, path)
			break
		}
		if len(t.Candidates) >= maxCandidates {
			break
		}
	}
	return t
}

func present(stat func(string) (os.FileInfo, error), path string) bool {
	f, err := stat(path)
	return err == nil && f.Mode().IsRegular()
}

func samePath(a, b string, win bool) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if win {
		return strings.EqualFold(a, b) ||
			strings.EqualFold(platformLongPath(a), platformLongPath(b))
	}
	return a == b
}

// This comparison is for diagnosis only, not for authorizing config-file reads.
// A Python launcher in a distinct venv is not the base install just because
// both executables are links to the same file.
func containsInstallPath(dir, path string, win bool) bool {
	if inside(dir, path, win) {
		return true
	}
	return win && inside(platformLongPath(dir), platformLongPath(path), win)
}

func inside(dir, path string, win bool) bool {
	if dir == "" || path == "" {
		return false
	}
	dir, path = filepath.Clean(dir), filepath.Clean(path)
	if win {
		dir, path = strings.ToLower(dir), strings.ToLower(path)
	}
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func isStoreAlias(path string, win bool) bool {
	return win && strings.EqualFold(filepath.Base(filepath.Dir(path)), "WindowsApps")
}

func likelySamePythonPrefix(python, pip string, win bool) bool {
	a, b := filepath.Dir(python), filepath.Dir(pip)
	return samePath(a, b, win) || samePath(filepath.Join(a, "Scripts"), b, win)
}

func showPath(path string) string {
	if path == "" {
		return "(not found)"
	}
	return path
}

func configPath(root, name string) (string, error) {
	p, err := filepath.EvalSymlinks(filepath.Join(root, name))
	if err != nil {
		return "", err
	}
	if !inside(root, p, runtime.GOOS == "windows") || !platformLocalPath(p) {
		return "", errors.New("file resolves outside the workspace")
	}
	fi, err := os.Stat(p)
	if err != nil {
		return "", err
	}
	if !fi.Mode().IsRegular() {
		return "", errors.New("not a regular file")
	}
	if fi.Size() > maxConfig {
		return "", errors.New("file exceeds the read limit")
	}
	return p, nil
}

func existsConfig(root, name string) bool {
	_, err := configPath(root, name)
	return err == nil
}

func readConfig(root, name string) ([]byte, error) {
	p, err := configPath(root, name)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxConfig+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxConfig {
		return nil, errors.New("file exceeds the read limit")
	}
	return b, nil
}

func loadNodeProject(root string, add func(string, string, string, string, string)) ProjectNode {
	r := ProjectNode{}
	b, err := readConfig(root, "package.json")
	if err == nil {
		var p struct {
			Engines struct {
				Node string `json:"node"`
			} `json:"engines"`
		}
		if e := json.Unmarshal(b, &p); e != nil {
			add("PACKAGE_JSON_INVALID", "warning", "package.json could not be parsed", "The file is not valid JSON or its Node requirement is not a string.", "Fix package.json before trusting its Node requirement.")
		} else {
			r.Engines = shortText(p.Engines.Node)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		add("PACKAGE_JSON_SKIPPED", "info", "package.json was not inspected", "It may be oversized, inaccessible, or outside the workspace.", "Keep the package manifest as a readable local file within the workspace.")
	}
	for _, p := range []struct {
		name string
		ptr  *string
	}{{".nvmrc", &r.NVMRC}, {".node-version", &r.NodeVersion}} {
		if data, e := readConfig(root, p.name); e == nil {
			*p.ptr = shortText(string(data))
		}
	}
	return r
}

func shortText(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 128 {
		return "(value too long to inspect)"
	}
	return s
}

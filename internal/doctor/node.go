package doctor

import (
	"fmt"
	"strconv"
	"strings"
)

type release [3]int

func (v release) String() string { return fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2]) }
func cmp(a, b release) int {
	for i := range a {
		if a[i] < b[i] {
			return -1
		}
		if a[i] > b[i] {
			return 1
		}
	}
	return 0
}

func parseVersion(s string, partial bool) (release, int, bool) {
	var r release
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	parts := strings.Split(s, ".")
	if len(parts) > 3 || !partial && len(parts) != 3 {
		return r, 0, false
	}
	for i, p := range parts {
		if partial && (p == "*" || strings.EqualFold(p, "x")) {
			for _, more := range parts[i+1:] {
				if more != "*" && !strings.EqualFold(more, "x") {
					return r, 0, false
				}
			}
			return r, i, true
		}
		if p == "" || len(p) > 7 || len(p) > 1 && p[0] == '0' {
			return r, 0, false
		}
		for _, c := range p {
			if c < '0' || c > '9' {
				return r, 0, false
			}
		}
		n, err := strconv.Atoi(p)
		if err != nil {
			return r, 0, false
		}
		r[i] = n
	}
	return r, len(parts), true
}

func bump(v release, index int) release {
	v[index]++
	for i := index + 1; i < len(v); i++ {
		v[i] = 0
	}
	return v
}

func compareToken(installed release, op, word string) (match bool, known bool) {
	v, n, ok := parseVersion(word, true)
	if !ok {
		return false, false
	}
	if n == 0 {
		if op == "" || op == "=" {
			return true, true
		}
		return false, false
	}
	d := cmp(installed, v)
	switch op {
	case "", "=":
		if n == 3 {
			return d == 0, true
		}
		return d >= 0 && cmp(installed, bump(v, n-1)) < 0, true
	case ">=":
		return d >= 0, true
	case "<":
		return d < 0, true
	case ">":
		if n < 3 {
			return cmp(installed, bump(v, n-1)) >= 0, true
		}
		return d > 0, true
	case "<=":
		if n < 3 {
			return cmp(installed, bump(v, n-1)) < 0, true
		}
		return d <= 0, true
	case "^":
		i := 0
		for i < n-1 && v[i] == 0 {
			i++
		}
		return d >= 0 && cmp(installed, bump(v, i)) < 0, true
	case "~":
		i := 0
		if n >= 2 {
			i = 1
		}
		return d >= 0 && cmp(installed, bump(v, i)) < 0, true
	}
	return false, false
}

func satisfies(installed release, spec string) (match, known bool) {
	allKnown := true
	for _, branch := range strings.Split(spec, "||") {
		words := strings.Fields(branch)
		if len(words) == 0 {
			return false, false
		}
		branchMatch, branchKnown := true, true
		for i := 0; i < len(words); i++ {
			word, op := words[i], ""
			for _, candidate := range []string{">=", "<=", ">", "<", "=", "^", "~"} {
				if strings.HasPrefix(word, candidate) {
					op = candidate
					word = strings.TrimPrefix(word, candidate)
					break
				}
			}
			if word == "" && op != "" && i+1 < len(words) {
				i++
				word = words[i]
			}
			match, known := compareToken(installed, op, word)
			branchMatch = branchMatch && match
			branchKnown = branchKnown && known
		}
		if branchMatch && branchKnown {
			return true, true
		}
		allKnown = allKnown && branchKnown
	}
	return false, allKnown
}

func checkNodeVersions(project ProjectNode, node Tool, add func(string, string, string, string, string)) {
	first, n, ok := parseVersion(project.NVMRC, true)
	second, m, ok2 := parseVersion(project.NodeVersion, true)
	if ok && ok2 && n > 0 && m > 0 {
		for i := 0; i < n && i < m; i++ {
			if first[i] != second[i] {
				add("NODE_PINS_CONFLICT", "warning", "Project files declare different Node versions",
					".nvmrc: "+project.NVMRC+"; .node-version: "+project.NodeVersion+".",
					"Align those files with the Node version the project is intended to use.")
				break
			}
		}
	}
	if node.Path == "" {
		return
	}
	v, _, versionOK := parseVersion(node.Version, false)
	if project.Engines == "" && project.NVMRC == "" && project.NodeVersion == "" {
		return
	}
	if !versionOK {
		add("NODE_VERSION_UNVERIFIED", "info", "The Node version could not be verified",
			"An executable was found, but it did not expose a supported file version. It was not run.",
			"Confirm the Node version manually using an executable you trust, then compare it with the project files.")
		return
	}
	if project.Engines != "" {
		match, known := satisfies(v, project.Engines)
		switch {
		case !known:
			add("NODE_RANGE_UNSUPPORTED", "info", "The Node range could not be checked",
				"package.json engines.node uses syntax outside the supported stable-version range checks.",
				"Compare your trusted Node version with the project's complete version range.")
		case !match:
			add("NODE_ENGINE_MISMATCH", "warning", "Node does not match the project's declared engine range",
				"Node file version: "+v.String()+"; package.json engines.node: "+project.Engines+".",
				"Select a Node version that satisfies engines.node and rerun the check in a new terminal.")
		}
	}
	for _, pin := range []struct{ file, raw string }{{".nvmrc", project.NVMRC}, {".node-version", project.NodeVersion}} {
		if pin.raw == "" {
			continue
		}
		_, n, ok := parseVersion(pin.raw, true)
		matches, _ := compareToken(v, "=", pin.raw)
		if !ok || n == 0 {
			add("NODE_PIN_UNSUPPORTED", "info", "A Node pin was not resolved to a stable release",
				pin.file+" uses syntax or an alias that this offline check does not resolve.",
				"Use your trusted Node manager to resolve that pin if you need to compare its exact release.")
		} else if !matches {
			add("NODE_PIN_MISMATCH", "warning", "Node does not match a project version pin",
				"Node file version: "+v.String()+"; "+pin.file+": "+pin.raw+".",
				"Select the intended project Node version, then reopen the terminal and run this check again.")
		}
	}
}

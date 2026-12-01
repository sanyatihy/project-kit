package main

import (
	"encoding/json"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"testing"
)

// kitCommandRe finds a kit invocation inside prose, up to the punctuation that ends a
// clause. What follows the command name is checked only for flags: positionals in prose
// ("kit start from an updated trunk checkout") are words, and a flag is never one.
var kitCommandRe = regexp.MustCompile(`\bkit ([a-z][a-z-]*)([^,;:()]*)`)

var flagSets sync.Map // command → *commandFlags

type commandFlags struct {
	once  sync.Once
	known bool
	flags map[string]bool
}

// flagsOf reads a command's options from its own --help, so the test checks against the
// flag set the binary actually parses rather than a list kept beside it.
func flagsOf(t *testing.T, command string) *commandFlags {
	t.Helper()
	v, _ := flagSets.LoadOrStore(command, &commandFlags{})
	cf := v.(*commandFlags)
	cf.once.Do(func() {
		cmd := exec.Command(kitBinary(t), command, "--help")
		cmd.Dir = t.TempDir()
		out, _ := cmd.CombinedOutput()
		cf.known = !strings.HasPrefix(string(out), "kit: unknown command")
		cf.flags = map[string]bool{}
		for _, line := range strings.Split(string(out), "\n") {
			if rest, ok := strings.CutPrefix(line, "  -"); ok {
				cf.flags[strings.Fields(rest)[0]] = true
			}
		}
	})
	return cf
}

// assertCommandsParse fails for any kit command in text that passes a flag the command
// does not accept: a printed fix that exits 2 is worse than none.
func assertCommandsParse(t *testing.T, where, text string) {
	t.Helper()
	for _, m := range kitCommandRe.FindAllStringSubmatch(text, -1) {
		cf := flagsOf(t, m[1])
		if !cf.known {
			continue // prose: "the kit reads", "the kit cannot"
		}
		for _, token := range strings.Fields(m[2]) {
			if token == "--" {
				break // what follows is the gate's argv, not kit's
			}
			if len(token) < 2 || token[0] != '-' {
				continue
			}
			name, _, _ := strings.Cut(strings.TrimLeft(token, "-"), "=")
			if !cf.flags[name] {
				t.Errorf("%s prints kit %s %s, and kit %s has no such flag: %q", where, m[1], token, m[1], text)
			}
		}
	}
}

// assertPrintedCommandsParse checks every command audit and next print for this project.
func assertPrintedCommandsParse(t *testing.T, p *project) {
	t.Helper()
	var audit audited
	if r := p.run("audit", "--json"); json.Unmarshal([]byte(r.Stdout), &audit) == nil {
		for _, f := range audit.Findings {
			assertCommandsParse(t, "audit "+f.Code, f.Problem+"\n"+f.Fix)
		}
	}
	r := p.run("next", "--json")
	var plan map[string]any
	if json.Unmarshal([]byte(r.Stdout), &plan) != nil {
		return
	}
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case string:
			assertCommandsParse(t, "next", v)
		case []any:
			if len(v) > 0 && v[0] == "kit" {
				parts := make([]string, len(v))
				for i, s := range v {
					parts[i], _ = s.(string)
				}
				assertCommandsParse(t, "next action", strings.Join(parts, " "))
				return
			}
			for _, x := range v {
				walk(x)
			}
		case map[string]any:
			for _, x := range v {
				walk(x)
			}
		}
	}
	walk(plan)
}

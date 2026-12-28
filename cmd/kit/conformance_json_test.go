package main

// Conformance: the shape of `--json`. It is the format the kit documents for agents, so
// it is a contract and not a rendering — and nothing pinned it. Every group marshalled as
// `null` when empty while `findings` marshalled as `[]`, every unclaimed feature carried
// `moved: 0001-01-01T00:00:00Z`, and neither command was ever run with `--json` against a
// directory that is not set up, which is the one path that reports through `error`.
//
// Keys, not prose: what is pinned here is which fields exist and what shape they take.

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// payload parses one `--json` run into its raw keys, whatever the exit code: the shape
// has to hold on the paths that report a failure too.
func (p *project) payload(want int, args ...string) map[string]json.RawMessage {
	p.t.Helper()
	r := p.run(args...).fails(want)
	var out map[string]json.RawMessage
	if err := json.Unmarshal([]byte(r.Stdout), &out); err != nil {
		p.t.Fatalf("%s emitted invalid JSON: %v\n%s", r.cmd(), err, r.Stdout)
	}
	return out
}

// isArray reports whether a key carries a JSON array rather than `null` or nothing.
func isArray(t *testing.T, payload map[string]json.RawMessage, key string) {
	t.Helper()
	raw, ok := payload[key]
	if !ok {
		t.Errorf("%q is absent; a consumer cannot tell an empty board from an old binary", key)
		return
	}
	if !strings.HasPrefix(strings.TrimSpace(string(raw)), "[") {
		t.Errorf("%q is %s, and an empty list is `[]` — `null` is a third shape every "+
			"consumer has to special case", key, raw)
	}
}

func TestTheBoardsGroupsAreAlwaysLists(t *testing.T) {
	t.Parallel()
	// A board with nothing in any group, which is where `null` used to come from.
	p := setUp(t)
	got := p.payload(0, "next", "--json")
	for _, key := range []string{"yours", "ready", "taken", "blocked", "parked"} {
		isArray(t, got, key)
	}
	if _, ok := got["guidance"]; !ok {
		t.Error("`guidance` is absent, so --json carries a board and no instruction")
	}
}

func TestNoBoardEntryClaimsToHaveMovedInYearOne(t *testing.T) {
	t.Parallel()
	// `moved` is a time.Time, and `omitempty` does nothing for a struct. Every feature
	// nobody has claimed reported a last-moved date of 0001-01-01, which an agent
	// reading the format for staleness has no way to tell from a real one.
	p := setUp(t)
	feature(p, "0001", "thing", "A thing", "Draft", "- [ ] Do it")
	p.commitAll("a feature")

	r := p.run("next", "--json").ok()
	if strings.Contains(r.Stdout, "0001-01-01T00:00:00Z") {
		t.Errorf("--json carries a zero time, which reads as a real date%s", r.context())
	}
	if strings.Contains(r.Stdout, `"moved"`) {
		t.Errorf("an unclaimed feature carries a moved time%s", r.context())
	}
}

func TestJSONReportsADirectoryThatWasNeverSurveyed(t *testing.T) {
	t.Parallel()
	// Exit 2 in both commands, and the reason in the payload rather than only on
	// stderr: an agent reading --json gets a board or a findings list either way, and
	// without `error` an empty one reads as "nothing to do" and "nothing wrong".
	p := newProject(t)

	board := p.payload(2, "next", "--json")
	for _, key := range []string{"yours", "ready", "taken", "blocked", "parked"} {
		isArray(t, board, key)
	}
	if !strings.Contains(string(board["error"]), "not set up yet") {
		t.Errorf("next --json says %s, which does not say the project was never read",
			board["error"])
	}

	found := p.payload(2, "audit", "--json")
	isArray(t, found, "findings")
	if !strings.Contains(string(found["error"]), "not set up yet") {
		t.Errorf("audit --json says %s, which does not say the project was never read",
			found["error"])
	}
}

func TestACleanAuditReportsAnEmptyListAndNoError(t *testing.T) {
	t.Parallel()
	// The other half: a project that was read and had nothing wrong. `error` has to be
	// absent, or every consumer reads a clean bill as a failure to run.
	got := cleanProject(t).payload(0, "audit", "--json")
	isArray(t, got, "findings")
	if raw, ok := got["error"]; ok {
		t.Errorf("a clean audit carries error: %s", raw)
	}
}

// startResult runs `kit start --json` and checks the keys every outcome carries.
func startResult(p *project, want int, args ...string) map[string]any {
	p.t.Helper()
	r := p.run(append([]string{"start"}, args...)...).fails(want)
	var out map[string]any
	if err := json.Unmarshal([]byte(r.Stdout), &out); err != nil {
		p.t.Fatalf("%s emitted invalid JSON: %v\n%s", r.cmd(), err, r.Stdout)
	}
	for _, key := range []string{"outcome", "id", "branch", "worktree", "checkout_ready"} {
		if _, ok := out[key]; !ok {
			p.t.Errorf("%s lacks %q: %s", r.cmd(), key, r.Stdout)
		}
	}
	_, hasCode := out["code"]
	_, hasFix := out["fix"]
	if failed := out["outcome"] == "not_yours" || out["outcome"] == "refused" || out["checkout_ready"] == false; hasCode != failed || hasFix != failed {
		p.t.Errorf("%s: code and fix belong to failures exactly: %s", r.cmd(), r.Stdout)
	}
	return out
}

func TestStartJSONReportsEveryOutcomeWithTheProseExitCodes(t *testing.T) {
	t.Parallel()
	a, b := twoAgents(t)

	won := startResult(a, 0, "0007", "--json")
	worktree := filepath.Join(a.Root, WorktreesDirName, "work/0007")
	if won["outcome"] != "won" || won["id"] != "0007" || won["branch"] != "work/0007" ||
		won["worktree"] != worktree || won["checkout_ready"] != true {
		t.Errorf("a won claim reads %v", won)
	}
	if again := startResult(a, 0, "0007", "--json"); again["outcome"] != "recovered" || again["checkout_ready"] != true {
		t.Errorf("a retried claim reads %v", again)
	}

	lost := startResult(b, 1, "0007", "--json")
	if lost["outcome"] != "not_yours" || lost["code"] != "claimed" || lost["checkout_ready"] != false || lost["worktree"] != "" {
		t.Errorf("a lost claim reads %v", lost)
	}

	if refused := startResult(b, 2, "9999", "--json"); refused["outcome"] != "refused" || refused["id"] != "9999" {
		t.Errorf("an unknown id reads %v", refused)
	}
	b.run("start", "--plan", "round", "--json").fails(2)
}

func TestStartJSONSeparatesAWonClaimFromAMissingCheckout(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	a.write(WorktreesDirName+"/work/0007", "somebody's file\n")
	got := startResult(a, 0, "0007", "--json")
	if got["outcome"] != "won" || got["checkout_ready"] != false {
		t.Errorf("a claim won without its worktree reads %v", got)
	}
	if a.read(WorktreesDirName+"/work/0007") != "somebody's file\n" {
		t.Error("the obstructing file was not preserved")
	}
}

func TestStartJSONNamesAStaleCheckoutAndAnUnconfirmedPush(t *testing.T) {
	t.Parallel()
	a, b := twoAgents(t)
	b.write("later.txt", "landed meanwhile\n")
	b.commitAll("land something")
	b.git("push", "-q", "origin", "HEAD:refs/heads/main")
	if got := startResult(a, 2, "0007", "--json"); got["outcome"] != "refused" || got["code"] != "stale_checkout" {
		t.Errorf("a checkout behind the published trunk reads %v", got)
	}

	// The push is sent and its answer lost: retrying from this clone reconciles it.
	b.withGit("if [ \"$3\" = push ]; then exit 1; fi", "start", "0007", "--json").fails(2).has(`"code": "publication_unconfirmed"`)
	if got := startResult(b, 0, "0007", "--json"); got["outcome"] != "won" {
		t.Errorf("the retry after an unconfirmed push reads %v", got)
	}
}

// failedFinish runs a failing `kit finish --json` and returns its object.
func failedFinish(r *result) map[string]string {
	r.t.Helper()
	r.fails(2)
	var out map[string]string
	if err := json.Unmarshal([]byte(r.Stdout), &out); err != nil {
		r.t.Fatalf("%s emitted invalid JSON: %v\n%s", r.cmd(), err, r.Stdout)
	}
	for _, key := range []string{"code", "fix", "candidate", "publication"} {
		if out[key] == "" {
			r.t.Errorf("%s lacks %q: %s", r.cmd(), key, r.Stdout)
		}
	}
	return out
}

func TestAFailedFinishSaysWhatLanded(t *testing.T) {
	t.Parallel()
	w := completedGuidedWork(t)
	head := w.gitOut(nil, "rev-parse", "HEAD")
	got := failedFinish(w.run("finish", "--json", "--", "false"))
	if got["code"] != "other" || got["publication"] != "not_attempted" || got["candidate"] != head {
		t.Errorf("a failed gate reads %v", got)
	}

	got = failedFinish(w.withGit("if [ \"$3\" = push ]; then exit 1; fi", "finish", "--json", "--", "true"))
	if got["code"] != "publication_unconfirmed" || got["publication"] != "unconfirmed" ||
		got["candidate"] != w.gitOut(nil, "rev-parse", "HEAD") {
		t.Errorf("an unacknowledged push reads %v", got)
	}
}

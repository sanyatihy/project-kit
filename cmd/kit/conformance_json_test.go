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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sanyatihy/project-kit/internal/kit"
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

// TestADispatcherTakesAFeatureToReviewThroughJSONAlone is the loop `kit help dispatch`
// documents, driven by a script that reads nothing but stdout JSON and exit codes.
func TestADispatcherTakesAFeatureToReviewThroughJSONAlone(t *testing.T) {
	t.Parallel()
	a, b := twoAgents(t)
	feature(a, "0008", "gadget", "A gadget", "Draft", "- [ ] Build it")
	a.commitAll("another plan")
	a.git("push", "-q", "origin", "HEAD:refs/heads/main")
	b.git("pull", "-q", "--ff-only")

	ready := func() []string {
		var board struct {
			Ready []struct {
				ID string `json:"id"`
			} `json:"ready"`
		}
		if err := json.Unmarshal([]byte(a.run("next", "--json").ok().Stdout), &board); err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, item := range board.Ready {
			ids = append(ids, item.ID)
		}
		return ids
	}
	if got := ready(); len(got) != 2 || got[0] != "0007" {
		t.Fatalf("the board offers %v", got)
	}

	// An unreachable remote refuses before anything is claimed.
	r := a.withGit(`if [ "$3" = ls-remote ]; then exit 1; fi`, "start", "0007", "--json").fails(2)
	if !strings.Contains(r.Stdout, `"code": "remote_unreachable"`) || a.resolves("refs/heads/work/0007") {
		t.Errorf("an unreachable remote reads %s", r.Stdout)
	}

	// Another dispatcher wins 0007 first, so this one loses it and takes the next.
	startResult(b, 0, "0007", "--json")
	if lost := startResult(a, 1, "0007", "--json"); lost["code"] != "claimed" {
		t.Errorf("a lost claim reads %v", lost)
	}
	if got := ready(); len(got) != 1 || got[0] != "0008" {
		t.Fatalf("after the loss the board offers %v", got)
	}

	// A held claim without its checkout is not launched; once cleared, the retry recovers.
	a.write(WorktreesDirName+"/work/0008", "in the way\n")
	if held := startResult(a, 0, "0008", "--json"); held["outcome"] != "won" || held["checkout_ready"] != false {
		t.Fatalf("a claim without its checkout reads %v", held)
	}
	if err := os.Remove(a.path(WorktreesDirName + "/work/0008")); err != nil {
		t.Fatal(err)
	}
	got := startResult(a, 0, "0008", "--json")
	if got["outcome"] != "recovered" || got["checkout_ready"] != true {
		t.Fatalf("the retry reads %v", got)
	}
	w := projectAt(t, got["worktree"].(string))
	feature(w, "0008", "gadget", "A gadget", "Draft", "- [x] Build it")
	w.commitAll("Build the gadget")

	// The push lands and the final audit cannot reach the remote: publication confirmed.
	pushed, confirmed := filepath.Join(t.TempDir(), "pushed"), filepath.Join(t.TempDir(), "confirmed")
	script := `if [ "$3" = push ]; then "$real_git" "$@" || exit $?; touch ` + shellQuote(pushed) + `; exit 0; fi
if [ "$3" = ls-remote ] && [ -f ` + shellQuote(pushed) + ` ]; then
  [ -f ` + shellQuote(confirmed) + ` ] && exit 1
  touch ` + shellQuote(confirmed) + `
fi`
	failed := failedFinish(w.withGit(script, "finish", "--json", "--", "true"))
	tip := strings.Fields(w.gitOut(nil, "ls-remote", "origin", "refs/heads/work/0008"))[0]
	if failed["publication"] != "confirmed" || failed["code"] != "remote_unreachable" || failed["candidate"] != tip {
		t.Errorf("a publish followed by a failed audit reads %v, remote tip %s", failed, tip)
	}

	var h kit.Handoff
	if err := json.Unmarshal([]byte(w.run("finish", "--json", "--", "true").ok().Stdout), &h); err != nil {
		t.Fatal(err)
	}
	if !h.Published || h.Candidate != tip || h.PRTitle != "A gadget" || h.Branch != "work/0008" {
		t.Errorf("the retried finish hands off %+v", h)
	}
}

func TestStartJSONDoesNotCallAMissingCheckoutReady(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	worktree := startResult(a, 0, "0007", "--json")["worktree"].(string)
	if err := os.Rename(worktree, worktree+"-moved"); err != nil {
		t.Fatal(err)
	}
	if got := startResult(a, 0, "0007", "--json"); got["outcome"] != "recovered" || got["checkout_ready"] != false {
		t.Errorf("a claim whose checkout was moved away reads %v", got)
	}
	a.git("worktree", "prune")
	if got := startResult(a, 0, "0007", "--json"); got["checkout_ready"] != true {
		t.Errorf("after a prune the retry reads %v", got)
	}
}

func TestAnUnreachableRemoteNeverReadsAsNotYours(t *testing.T) {
	t.Parallel()
	// A satisfied need reads as unmet when the published trunk cannot be read, so the
	// remote has to be refused before any check that would answer "not yours".
	a, _ := twoAgents(t)
	a.write("docs/features/0006-base.md", doc("0006", "Base", "Submitted", "submitted: 2026-01-02", "- [x] Done"))
	a.write("docs/features/0007-widget.md", doc("0007", "A widget", "Draft", "needs: 0006", "- [ ] Build it"))
	a.commitAll("a prerequisite")
	a.git("push", "-q", "origin", "HEAD:refs/heads/main")
	startResult(a, 0, "0007", "--json")

	unreachable := `if [ "$3" = ls-remote ]; then exit 1; fi`
	r := a.withGit(unreachable, "start", "0007", "--json").fails(2)
	if !strings.Contains(r.Stdout, `"code": "remote_unreachable"`) {
		t.Errorf("a held claim retried without its remote reads %s", r.Stdout)
	}
	a.withGit(unreachable, "claim", "0007").fails(2)
}

func TestJSONModeAnswersAUsageErrorInJSON(t *testing.T) {
	t.Parallel()
	p := setUp(t)
	for _, args := range [][]string{{"start", "--json"}, {"start", "--json", "--bad"}, {"start", "--json", "--plan", "x"}} {
		if got := startResult(p, 2, args[1:]...); got["outcome"] != "refused" || got["code"] != "other" {
			t.Errorf("kit %v reads %v", args, got)
		}
	}
	for _, args := range [][]string{{"finish", "--json", "extra"}, {"finish", "--json", "--bad"}} {
		var got map[string]string
		if err := json.Unmarshal([]byte(p.run(args...).fails(2).Stdout), &got); err != nil {
			t.Fatalf("kit %v emitted invalid JSON: %v", args, err)
		}
		if got["code"] != "other" || got["publication"] != "not_attempted" || got["fix"] == "" {
			t.Errorf("kit %v reads %v", args, got)
		}
	}
	p.run("start", "--json", "--help").ok()
}

func TestAFailedFinishNamesTheCandidateTheGateStartedOn(t *testing.T) {
	t.Parallel()
	w := completedGuidedWork(t)
	head := w.gitOut(nil, "rev-parse", "HEAD")
	got := failedFinish(w.run("finish", "--json", "--", "git", "commit", "-q", "--allow-empty", "-m", "changed"))
	if got["candidate"] != head || got["publication"] != "not_attempted" {
		t.Errorf("a gate that moved HEAD reads %v, want candidate %s", got, head)
	}
}

func TestCheckoutReadyProvesTheCheckoutBelongsToThisRepositoryAndBranch(t *testing.T) {
	t.Parallel()
	t.Run("another repository at the path", func(t *testing.T) {
		t.Parallel()
		a, _ := twoAgents(t)
		worktree := startResult(a, 0, "0007", "--json")["worktree"].(string)
		if err := os.Rename(worktree, worktree+"-moved"); err != nil {
			t.Fatal(err)
		}
		gitIn(t, a.Root, "init", "-q", "-b", "work/0007", worktree)
		if got := startResult(a, 0, "0007", "--json"); got["checkout_ready"] != false {
			t.Errorf("an unrelated repository at the checkout path reads %v", got)
		}
	})
	t.Run("a tag named like the branch", func(t *testing.T) {
		t.Parallel()
		a, _ := twoAgents(t)
		startResult(a, 0, "0007", "--json")
		a.git("tag", "work/0007")
		if got := startResult(a, 0, "0007", "--json"); got["checkout_ready"] != true {
			t.Errorf("a tag sharing the branch name reads %v", got)
		}
	})
	t.Run("a symlinked worktree directory", func(t *testing.T) {
		t.Parallel()
		a, _ := twoAgents(t)
		elsewhere := t.TempDir()
		if err := os.MkdirAll(a.path(WorktreesDirName), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(elsewhere, a.path(WorktreesDirName+"/work")); err != nil {
			t.Fatal(err)
		}
		if got := startResult(a, 0, "0007", "--json"); got["outcome"] != "won" || got["checkout_ready"] != true {
			t.Errorf("a good claim through a symlinked directory reads %v", got)
		}
	})
}

func TestJSONModeIsDecidedByRealFlagParsing(t *testing.T) {
	t.Parallel()
	// A flag value that reads like --json is a value, and --json=false is prose.
	p := setUp(t)
	p.run("start", "--work", "--json").ok().has("branch: spike/json")

	a, _ := twoAgents(t)
	r := a.run("start", "0007", "--json", "--json=false").ok().has("claimed  work/0007")
	if strings.HasPrefix(strings.TrimSpace(r.Stdout), "{") {
		t.Errorf("--json=false printed JSON%s", r.context())
	}
	if r := a.run("start", "--json", "--bad", "--help"); strings.HasPrefix(strings.TrimSpace(r.Stdout), "{") {
		t.Errorf("an explicit help printed JSON%s", r.context())
	}
}

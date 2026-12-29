package main

// Conformance: a claim belongs to the actor named at acquisition (0100). KIT_ACTOR is
// self-asserted; without it, and for claims made before it, ownership stays with the clone.

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sanyatihy/project-kit/internal/kit"
)

// runActor is run under KIT_ACTOR=actor.
func (p *project) runActor(actor string, args ...string) *result {
	p.t.Helper()
	return p.runEnv([]string{"KIT_ACTOR=" + actor}, args...)
}

// runEnv is run with extra environment.
func (p *project) runEnv(env []string, args ...string) *result {
	p.t.Helper()
	cmd := exec.Command(kitBinary(p.t), args...)
	cmd.Dir = p.Root
	cmd.Env = gitEnv(append([]string{"TERM=dumb"}, env...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	code := 0
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			p.t.Fatalf("running kit %s: %v", strings.Join(args, " "), err)
		}
		code = exit.ExitCode()
	}
	return &result{t: p.t, args: args, Stdout: stdout.String(), Stderr: stderr.String(), Code: code}
}

// ownerOf is the owner `next --json` reports for a claimed feature, from any group.
func ownerOf(t *testing.T, plan kit.Plan, id string) (string, bool) {
	t.Helper()
	for _, group := range [][]kit.Item{plan.Yours, plan.Taken, plan.Blocked} {
		for _, item := range group {
			if item.ID == id {
				return item.Owner, true
			}
		}
	}
	return "", false
}

func TestAClaimNamesItsActorAndTheBoardReportsIt(t *testing.T) {
	t.Parallel()
	a, b := twoAgents(t)
	a.runActor("worker-1@host", "claim", "0007").ok()
	receipt := a.gitOut(nil, "log", "-1", "--format=%B", "refs/kit/claims/0007")
	if !strings.Contains(receipt, "\n\nKit-Actor: worker-1@host") {
		t.Fatalf("the claim receipt names no actor:\n%s", receipt)
	}
	if owner, _ := ownerOf(t, a.claimWorktree("work/0007").plan("next", "--json"), "0007"); owner != "worker-1@host" {
		t.Errorf("the holder's board reports owner %q", owner)
	}
	b.git("fetch", "-q", "origin")
	if owner, _ := ownerOf(t, b.plan("next", "--json"), "0007"); owner != "worker-1@host" {
		t.Errorf("another clone's board reports owner %q", owner)
	}
}

func TestAClaimWithoutAnActorRecordsNoOwner(t *testing.T) {
	t.Parallel()
	a, b := twoAgents(t)
	a.run("claim", "0007").ok()
	if receipt := a.gitOut(nil, "log", "-1", "--format=%B", "refs/kit/claims/0007"); strings.Contains(receipt, "Kit-Actor") {
		t.Fatalf("an unnamed claim names an actor:\n%s", receipt)
	}
	if out := b.run("next", "--json").ok().Stdout; strings.Contains(out, `"owner"`) {
		t.Errorf("an unnamed claim reports an owner:\n%s", out)
	}
	if _, found := ownerOf(t, b.plan("next", "--json"), "0007"); !found {
		t.Error("the claim is missing from the board")
	}
}

func TestAHarvestCommitNamesItsActor(t *testing.T) {
	t.Parallel()
	a, b := twoAgents(t)
	w := started(a, "--work", "Small change")
	w.write("small.txt", "requested change\n")
	w.commitAll("Small change")
	w.runActor("lead@host", "harvest", "Small change", "--box", "Small change").ok()
	feature(w, "0008", "small-change", "Small change", "Draft", "- [x] Small change")
	w.runActor("lead@host", "finish", "--", "true").ok().has("published: true")
	if body := w.gitOut(nil, "log", "-1", "--format=%B", "HEAD"); !strings.Contains(body, "Kit-Actor: lead@host") || !strings.Contains(body, "Kit-Gate: ") {
		t.Fatalf("the commit carrying the harvested doc does not name its actor:\n%s", body)
	}
	b.git("fetch", "-q", "origin")
	if body := b.gitOut(nil, "log", "-1", "--format=%(trailers:key=Kit-Actor,valueonly)", "origin/0008-small-change"); body != "lead@host" {
		t.Errorf("the actor is not a trailer git reads: %q", body)
	}
}

func TestAnActorThatCannotBeOneTrailerLineIsRefused(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	a.runActor(" padded", "claim", "0007").fails(2).errHas("KIT_ACTOR")
	if a.resolves("refs/kit/claims/0007") {
		t.Fatal("a refused actor left a claim attempt")
	}
}

// startAs runs `kit start <id> --json` under an actor and returns its object.
func startAs(p *project, actor string, want int, id string) map[string]any {
	p.t.Helper()
	r := p.runActor(actor, "start", id, "--json").fails(want)
	var out map[string]any
	if err := json.Unmarshal([]byte(r.Stdout), &out); err != nil {
		p.t.Fatalf("%s emitted invalid JSON: %v\n%s", r.cmd(), err, r.Stdout)
	}
	return out
}

func TestTwoActorsInOneCloneRecoverOnlyTheirOwnClaim(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	if got := startAs(a, "worker-1", 0, "0007"); got["outcome"] != "won" {
		t.Fatalf("the first actor did not win: %v", got)
	}

	// The second agent in the same clone shares the receipt, and is still not the owner.
	got := startAs(a, "worker-2", 1, "0007")
	if got["outcome"] != "not_yours" || got["code"] != "not_owner" || got["worktree"] != "" || got["checkout_ready"] != false {
		t.Errorf("another actor in the same clone reads %v", got)
	}
	a.runActor("worker-2", "claim", "0007").fails(1).errHas("not claimed", "leave it — the claim is worker-1's", "never change KIT_ACTOR", "orchestrator's job")
	if fix, _ := got["fix"].(string); !strings.Contains(fix, "never change KIT_ACTOR to take it over") {
		t.Errorf("the start refusal does not tell the agent to leave the claim: %q", fix)
	}

	if got := startAs(a, "worker-1", 0, "0007"); got["outcome"] != "recovered" || got["checkout_ready"] != true {
		t.Errorf("the owner's retry reads %v", got)
	}
	// No actor named keeps recovery bound to the clone, as before actors existed.
	if got := startAs(a, "", 0, "0007"); got["outcome"] != "recovered" {
		t.Errorf("an unnamed retry reads %v", got)
	}
}

func TestAClaimMadeWithoutAnActorRecoversForAnyAgentInItsClone(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	a.run("claim", "0007").ok()
	if got := startAs(a, "worker-2", 0, "0007"); got["outcome"] != "recovered" {
		t.Errorf("an older claim's clone-bound recovery reads %v", got)
	}
}

func TestTheOwningActorRecoversItsClaimFromAnotherClone(t *testing.T) {
	t.Parallel()
	a, b := twoAgents(t)
	a.runActor("worker-1", "claim", "0007").ok()
	w := a.claimWorktree("work/0007")
	w.write("progress.txt", "half done\n")
	w.commitAll("Half of the widget")
	w.git("push", "-q", "origin", "HEAD")

	// Another actor, and an unnamed agent, still meet somebody else's claim there.
	if got := startAs(b, "worker-2", 1, "0007"); got["outcome"] != "not_yours" || got["code"] != "claimed" {
		t.Errorf("another actor in another clone reads %v", got)
	}
	if got := startAs(b, "", 1, "0007"); got["outcome"] != "not_yours" || got["code"] != "claimed" {
		t.Errorf("an unnamed agent in another clone reads %v", got)
	}

	// The same actor restarted on another machine resumes from the remote tip.
	got := startAs(b, "worker-1", 0, "0007")
	if got["outcome"] != "recovered" || got["checkout_ready"] != true || got["branch"] != "work/0007" {
		t.Fatalf("the owner in another clone reads %v", got)
	}
	resumed := b.claimWorktree("work/0007")
	if got["worktree"] != resumed.Root || resumed.read("progress.txt") != "half done\n" {
		t.Fatalf("the resumed worktree is not the published claim: %v", got)
	}
	if merge := b.gitOut(nil, "config", "--get", "branch.work/0007.merge"); merge != "refs/heads/work/0007" {
		t.Errorf("the resumed claim tracks %q, not itself", merge)
	}
	if got := startAs(b, "worker-1", 0, "0007"); got["outcome"] != "recovered" {
		t.Errorf("a second retry in the new clone reads %v", got)
	}
	if owner, _ := ownerOf(t, resumed.plan("next", "--json"), "0007"); owner != "worker-1" {
		t.Errorf("the resumed board reports owner %q", owner)
	}
	resumed.runActor("worker-1", "pause", "handing the rest to tomorrow").ok()
	if !strings.HasPrefix(b.gitOut(nil, "ls-remote", "--heads", "origin", "work/0007"), resumed.gitOut(nil, "rev-parse", "HEAD")) {
		t.Error("the resumed claim could not publish its work")
	}
}

func TestAClaimMadeWithoutAnActorStaysWithItsClone(t *testing.T) {
	t.Parallel()
	a, b := twoAgents(t)
	a.run("claim", "0007").ok()
	if got := startAs(b, "worker-1", 1, "0007"); got["outcome"] != "not_yours" || got["code"] != "claimed" {
		t.Errorf("an actor adopting an unnamed claim reads %v", got)
	}
	if b.resolves("refs/heads/work/0007") || b.resolves("refs/kit/claims/0007") {
		t.Error("a refused adoption left local state")
	}
}

func TestKitWritesOnAClaimRefuseAnyOtherActor(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	a.runActor("worker-1", "claim", "0007").ok()
	w := a.claimWorktree("work/0007")
	w.write("docs/features/0007-widget.md", strings.Replace(w.read("docs/features/0007-widget.md"), "- [ ] Build it", "- [x] Build it", 1))
	w.commitAll("Build it")
	head := w.gitOut(nil, "rev-parse", "HEAD")

	a.runActor("worker-2", "release", "0007").fails(2).errHas("only its owner may release", "leave it — the claim is worker-1's", "never change KIT_ACTOR to take it over", "orchestrator's job")
	w.runActor("worker-2", "pause", "not mine").fails(2).errHas("only its owner may pause", "worker-1")
	w.runActor("worker-2", "submit", "0007").fails(2).errHas("only its owner may submit", "worker-1")
	got := failedFinish(w.runActor("worker-2", "finish", "--json", "--", "true"))
	if got["code"] != "not_owner" || got["publication"] != "not_attempted" || got["candidate"] != head {
		t.Errorf("another actor's finish reads %v", got)
	}
	if now := w.gitOut(nil, "rev-parse", "HEAD"); now != head || hasRemoteBranchAt(t, w, "work/0007", head) {
		t.Fatal("a refused write changed the claim")
	}

	// The owner, and an agent naming no actor, keep the rules each command already has.
	w.run("pause", "checking unnamed agents keep today's rules").ok()
	w.write("docs/features/0007-widget.md", strings.Replace(w.read("docs/features/0007-widget.md"), "- [x] Build it", "- [x] Build it\n- [x] Resume after the pause", 1))
	w.commitAll("Resume after the pause")
	w.runActor("worker-1", "finish", "--", "true").ok().has("published: true")
}

func TestKitWritesOnAClaimMadeWithoutAnActorKeepTodaysRules(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	a.run("claim", "0007").ok()
	w := a.claimWorktree("work/0007")
	w.runActor("worker-2", "pause", "an older claim has no owner to check").ok()
	a.runActor("worker-2", "release", "0007").fails(2).errHas("carries work")
	w.write("docs/features/0007-widget.md", strings.Replace(w.read("docs/features/0007-widget.md"), "- [ ] Build it", "- [x] Build it", 1))
	w.commitAll("Build it")
	w.runActor("worker-2", "finish", "--", "true").ok().has("published: true")
}

// hasRemoteBranchAt reports whether the remote's branch points at rev.
func hasRemoteBranchAt(t *testing.T, p *project, branch, rev string) bool {
	t.Helper()
	return strings.HasPrefix(p.gitOut(nil, "ls-remote", "--heads", "origin", branch), rev)
}

func TestTheHelpBindsTheOwnerCodeAndTellsOrchestratorsToNameAgents(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.run("help", "compatibility").ok().has("`not_owner`", "`owner`")
	p.run("help", "dispatch").ok().has("KIT_ACTOR", "not_owner", "older claims")
}

func TestAnAcquisitionBetweenReadingAndReusingAReceiptIsNotRecovered(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	// The first time Bob's kit reads the receipt it finds none, and Alice's claim lands in
	// the same clone before his next read: the reuse must be checked on what it reuses.
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	shim, mark := t.TempDir(), filepath.Join(t.TempDir(), "interleaved")
	writeExecutable(t, filepath.Join(shim, "git"), "#!/bin/sh\nreal_git="+shellQuote(realGit)+"\n"+
		"if [ \"$3\" = rev-parse ] && [ \"$6\" = refs/kit/claims/0007 ] && [ ! -f "+shellQuote(mark)+" ]; then\n"+
		"touch "+shellQuote(mark)+"\nout=$(\"$real_git\" \"$@\"); code=$?\n"+
		"(cd "+shellQuote(a.Root)+" && KIT_ACTOR=worker-1 PATH="+shellQuote(os.Getenv("PATH"))+" "+shellQuote(kitBinary(t))+" claim 0007) >/dev/null 2>&1 || exit 97\n"+
		"[ -n \"$out\" ] && printf '%s\\n' \"$out\"\nexit $code\nfi\n"+
		"exec \"$real_git\" \"$@\"\n")
	r := a.runEnv([]string{"KIT_ACTOR=worker-2", "PATH=" + shim + string(os.PathListSeparator) + os.Getenv("PATH")}, "start", "0007", "--json").fails(1)
	if _, err := os.Stat(mark); err != nil {
		t.Fatal("the interleaving never happened")
	}
	if !strings.Contains(r.Stdout, `"code": "not_owner"`) {
		t.Fatalf("Bob reused Alice's receipt:%s", r.context())
	}
	if receipt := a.gitOut(nil, "log", "-1", "--format=%B", "refs/kit/claims/0007"); !strings.Contains(receipt, "Kit-Actor: worker-1") {
		t.Fatalf("Alice's receipt was replaced:\n%s", receipt)
	}
}

func TestAStaleCloneCannotRecoverOrReleaseAClaimRetakenSince(t *testing.T) {
	t.Parallel()
	a, b := twoAgents(t)
	a.runActor("worker-1", "claim", "0007").ok()
	startAs(b, "worker-1", 0, "0007")
	b.runActor("worker-1", "release", "0007").ok()
	if got := startAs(b, "worker-2", 0, "0007"); got["outcome"] != "won" {
		t.Fatalf("Bob could not claim the released feature: %v", got)
	}
	bob := b.gitOut(nil, "ls-remote", "--heads", "origin", "work/0007")

	// Alice's first clone never fetched any of that.
	if got := startAs(a, "worker-1", 1, "0007"); got["outcome"] != "not_yours" || got["code"] != "not_owner" ||
		!strings.Contains(got["fix"].(string), "leave it — the claim is worker-2's") {
		t.Errorf("Alice's stale receipt reads %v", got)
	}
	a.runActor("worker-1", "release", "0007", "--discard").fails(2).errHas("only its owner may release", "worker-2")
	if now := b.gitOut(nil, "ls-remote", "--heads", "origin", "work/0007"); now != bob {
		t.Fatalf("Bob's claim moved from %q to %q", bob, now)
	}
}

func TestANamedClaimBehindItsRemoteRefusesToResume(t *testing.T) {
	t.Parallel()
	a, b := twoAgents(t)
	a.runActor("worker-1", "claim", "0007").ok()
	startAs(b, "worker-1", 0, "0007")
	moved := b.claimWorktree("work/0007")
	moved.write("progress.txt", "done on the second machine\n")
	moved.commitAll("Progress on the second machine")
	moved.git("push", "-q", "origin", "HEAD:refs/heads/work/0007")

	a.runActor("worker-1", "start", "0007", "--json").fails(2).has("does not contain", "origin/work/0007")
	w := a.claimWorktree("work/0007")
	if w.exists("progress.txt") {
		t.Fatal("the refusal fast-forwarded the branch")
	}
	w.git("pull", "-q", "--ff-only", "origin", "work/0007")
	if got := startAs(a, "worker-1", 0, "0007"); got["outcome"] != "recovered" || got["checkout_ready"] != true {
		t.Errorf("the reconciled branch reads %v", got)
	}
}

func TestACheckpointMergedClaimKeepsItsOwner(t *testing.T) {
	t.Parallel()
	a, b := twoAgents(t)
	a.runActor("worker-1", "claim", "0007").ok()
	w := a.claimWorktree("work/0007")
	w.write("progress.txt", "checkpoint\n")
	w.commitAll("Checkpoint the widget")
	w.git("push", "-q", "origin", "HEAD:refs/heads/work/0007")
	a.git("merge", "-q", "--no-ff", "--no-edit", "work/0007")
	a.git("push", "-q", "origin", "main")
	// The owner then brings the trunk in, which fast-forwards the claim onto the merge.
	w.git("merge", "-q", "--no-edit", "main")
	w.git("push", "-q", "origin", "HEAD:refs/heads/work/0007")
	if w.gitOut(nil, "rev-parse", "HEAD") != a.gitOut(nil, "rev-parse", "main") {
		t.Fatal("the trunk merge did not fast-forward the claim")
	}
	b.git("pull", "-q", "--ff-only", "origin", "main")

	if owner, _ := ownerOf(t, b.plan("next", "--json"), "0007"); owner != "worker-1" {
		t.Errorf("the board in another clone reports owner %q after a checkpoint", owner)
	}
	if got := startAs(b, "worker-1", 0, "0007"); got["outcome"] != "recovered" {
		t.Fatalf("the owner cannot recover a checkpointed claim: %v", got)
	}
	resumed := b.claimWorktree("work/0007")
	resumed.runActor("worker-2", "pause", "not mine").fails(2).errHas("only its owner may pause", "worker-1")
	if got := startAs(b, "worker-2", 1, "0007"); got["code"] != "not_owner" {
		t.Errorf("another actor in the recovering clone reads %v", got)
	}
}

func TestTheBoardDoesNotGiveAnotherActorsClaimToTheReader(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	a.runActor("worker-1", "claim", "0007").ok()
	w := a.claimWorktree("work/0007")

	var plan kit.Plan
	if err := json.Unmarshal([]byte(w.runActor("worker-2", "next", "--json").ok().Stdout), &plan); err != nil {
		t.Fatal(err)
	}
	if len(plan.Yours) != 0 || plan.Claiming != "" || len(plan.Taken) != 1 || plan.Taken[0].Mine {
		t.Errorf("another actor's claim reads as the reader's: yours %+v, claiming %q, taken %+v", plan.Yours, plan.Claiming, plan.Taken)
	}
	if plan.Action != nil && plan.Action.Kind == "implement_task" {
		t.Errorf("the board tells another actor to implement: %+v", plan.Action)
	}

	// The owner, and a reader naming no actor, keep today's board.
	for _, actor := range []string{"worker-1", ""} {
		if err := json.Unmarshal([]byte(w.runActor(actor, "next", "--json").ok().Stdout), &plan); err != nil {
			t.Fatal(err)
		}
		if len(plan.Yours) != 1 || plan.Claiming != "0007" {
			t.Errorf("actor %q lost its own claim: yours %+v, claiming %q", actor, plan.Yours, plan.Claiming)
		}
	}
}

func TestTheOwnerIsReadWhateverTheTrailerConfig(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	a.git("config", "trailer.separators", "=")
	a.runActor("worker-1", "claim", "0007").ok()
	if got := startAs(a, "worker-2", 1, "0007"); got["code"] != "not_owner" {
		t.Errorf("trailer config hid the owner: %v", got)
	}
	if owner, _ := ownerOf(t, a.plan("next", "--json"), "0007"); owner != "worker-1" {
		t.Errorf("the board reports owner %q under trailer config", owner)
	}
}

func TestAShallowCloneDoesNotReadAClaimAsUnnamed(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	a.runActor("worker-1", "claim", "0007").ok()
	w := a.claimWorktree("work/0007")
	w.write("progress.txt", "past the receipt\n")
	w.commitAll("Progress past the receipt")
	w.git("push", "-q", "origin", "HEAD:refs/heads/work/0007")

	origin := a.gitOut(nil, "remote", "get-url", "origin")
	dir := filepath.Join(t.TempDir(), "shallow")
	gitIn(t, filepath.Dir(dir), "clone", "-q", "--depth", "1", "--no-single-branch", "file://"+origin, dir)
	c := projectAt(t, dir)
	for _, actor := range []string{"worker-1", "worker-2"} {
		c.runActor(actor, "start", "0007", "--json").fails(2).has("fetch --unshallow", "never change KIT_ACTOR")
	}
	if c.resolves("refs/heads/work/0007") || c.resolves("refs/kit/claims/0007") {
		t.Fatal("an unknown owner left a claim here")
	}
	c.git("fetch", "-q", "--unshallow")
	if got := startAs(c, "worker-1", 0, "0007"); got["outcome"] != "recovered" {
		t.Errorf("the owner cannot recover after unshallowing: %v", got)
	}
}

func TestAnUnfetchedTipIsNeverTheNamedReadersOwn(t *testing.T) {
	t.Parallel()
	a, b := twoAgents(t)
	a.runActor("worker-1", "claim", "0007").ok()
	startAs(b, "worker-1", 0, "0007")
	w := a.claimWorktree("work/0007")
	w.write("progress.txt", "pushed elsewhere\n")
	w.commitAll("Progress pushed elsewhere")
	w.git("push", "-q", "origin", "HEAD:refs/heads/work/0007")

	stale := b.claimWorktree("work/0007")
	var plan kit.Plan
	if err := json.Unmarshal([]byte(stale.runActor("worker-1", "next", "--json").ok().Stdout), &plan); err != nil {
		t.Fatal(err)
	}
	if len(plan.Yours) != 0 || plan.Claiming != "" || len(plan.Taken) != 1 || !strings.Contains(plan.Taken[0].WaitingOn, "git fetch") {
		t.Errorf("an unknown owner reads as the reader's: yours %+v, claiming %q, taken %+v", plan.Yours, plan.Claiming, plan.Taken)
	}
	if plan.Action != nil && plan.Action.Kind == "implement_task" {
		t.Errorf("the board tells an unknown owner to implement: %+v", plan.Action)
	}
	if err := json.Unmarshal([]byte(stale.run("next", "--json").ok().Stdout), &plan); err != nil {
		t.Fatal(err)
	}
	if len(plan.Yours) != 1 {
		t.Errorf("an unnamed reader lost today's board: %+v", plan.Yours)
	}
}

// action is the board's next action for an actor in a checkout.
func action(t *testing.T, p *project, actor string) (kit.Plan, string) {
	t.Helper()
	var plan kit.Plan
	if err := json.Unmarshal([]byte(p.runActor(actor, "next", "--json").ok().Stdout), &plan); err != nil {
		t.Fatal(err)
	}
	if plan.Action == nil {
		return plan, ""
	}
	return plan, plan.Action.Kind
}

func TestTheBoardKeepsEveryStageOfAClaimWithItsActor(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	a.runActor("worker-1", "claim", "0007").ok()
	w := a.claimWorktree("work/0007")
	w.write("docs/features/0007-widget.md", strings.Replace(w.read("docs/features/0007-widget.md"), "- [ ] Build it", "- [x] Build it", 1))
	w.commitAll("Build it")
	w.runActor("worker-1", "finish", "--", "true").ok().has("published: true")

	// Submitted: only the owner is told to hand it off.
	if _, kind := action(t, w, "worker-1"); kind != "review_handoff" {
		t.Errorf("the owner's action after finish is %q", kind)
	}
	if plan, kind := action(t, w, "worker-2"); kind == "review_handoff" || plan.Claiming != "" {
		t.Errorf("another actor is handed the owner's review: %q, claiming %q", kind, plan.Claiming)
	}
	if plan, _ := action(t, a, "worker-2"); len(plan.AwaitingReview) != 1 || plan.AwaitingReview[0].Mine {
		t.Errorf("another actor reads the submission as its own: %+v", plan.AwaitingReview)
	}

	// Merged: only the owner is told to release its retained claim.
	a.git("merge", "-q", "--no-ff", "--no-edit", "work/0007")
	a.git("push", "-q", "origin", "main")
	if plan, kind := action(t, a, "worker-2"); kind == "release_merged_claim" || len(plan.Retained) != 0 {
		t.Errorf("another actor is told to release the owner's claim: %q, %+v", kind, plan.Retained)
	}
	for _, actor := range []string{"worker-1", ""} {
		if _, kind := action(t, a, actor); kind != "release_merged_claim" {
			t.Errorf("actor %q is not told to release its merged claim: %q", actor, kind)
		}
	}
	a.runActor("worker-2", "release", "0007").fails(2).errHas("only its owner may release")
	a.runActor("worker-1", "release", "0007").ok()
}

func TestAReleaseInAStaleCloneTouchesNothingAnotherActorOwns(t *testing.T) {
	t.Parallel()
	a, b := twoAgents(t)
	a.runActor("worker-1", "claim", "0007").ok()
	w := a.claimWorktree("work/0007")
	w.write("unpublished.txt", "only in this clone\n")
	w.commitAll("Work only this clone has")
	local := w.gitOut(nil, "rev-parse", "HEAD")
	startAs(b, "worker-1", 0, "0007")
	b.runActor("worker-1", "release", "0007").ok()
	startAs(b, "worker-2", 0, "0007")
	bob := b.gitOut(nil, "ls-remote", "--heads", "origin", "work/0007")

	a.runActor("worker-2", "release", "0007", "--discard").fails(2).errHas("only its owner may release", "worker-1")
	if now := b.gitOut(nil, "ls-remote", "--heads", "origin", "work/0007"); now != bob {
		t.Errorf("Bob's remote claim moved from %q to %q", bob, now)
	}
	if got := a.gitOut(nil, "rev-parse", "refs/heads/work/0007"); got != local || !w.exists("unpublished.txt") {
		t.Error("Alice's unpublished branch or worktree was touched")
	}
}

package main

// Conformance: a claim's progress reads the same from every machine (0096). The push is
// the heartbeat, so these tests stand two clones of one remote side by side.

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sanyatihy/project-kit/internal/kit"
)

func TestAClaimTracksItsOwnRemoteBranchSoABarePushPublishesABox(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	a.run("start", "0007").ok()
	w := a.claimWorktree("work/0007")
	if got := w.gitOut(nil, "rev-parse", "--abbrev-ref", "@{upstream}"); got != "origin/work/0007" {
		t.Fatalf("a won claim tracks %q, want origin/work/0007", got)
	}

	// A retry resumes the claim, and resuming restores the upstream too, replacing every
	// value a plain set would refuse to touch.
	a.git("config", "--add", "branch.work/0007.merge", "refs/heads/main")
	a.run("start", "0007").ok()
	if got := w.gitOut(nil, "config", "--get-all", "branch.work/0007.merge"); got != "refs/heads/work/0007" {
		t.Fatalf("a resumed claim tracks %q, want refs/heads/work/0007 alone", got)
	}

	w.write("docs/features/0007-widget.md", doc("0007", "A widget", "Draft", "", "- [x] Build it"))
	w.commitAll("Build it")
	w.git("push", "-q")
	if local, remote := w.gitOut(nil, "rev-parse", "HEAD"),
		w.gitOut(nil, "ls-remote", "origin", "refs/heads/work/0007"); remote[:len(local)] != local {
		t.Errorf("a bare git push left the remote at %s, not the box commit %s", remote, local)
	}
}

// claimItem is the board entry for a feature in whichever claimed group holds it.
func claimItem(t *testing.T, plan kit.Plan, id string) kit.Item {
	t.Helper()
	for _, group := range [][]kit.Item{plan.Yours, plan.Taken, plan.Blocked} {
		for _, item := range group {
			if item.ID == id {
				return item
			}
		}
	}
	t.Fatalf("%s is in no claimed group: %+v", id, plan)
	return kit.Item{}
}

func publishedOf(item kit.Item) string {
	if item.Published == nil {
		return "unavailable:" + item.PublishedUnavailable
	}
	if item.PublishedUnavailable != "" || item.Published.Moved == nil {
		return "inconsistent"
	}
	return fmt.Sprintf("%d/%d", item.Published.Done, item.Published.Total)
}

func TestBoardItemsCarryTheProgressTheRemoteTipPublished(t *testing.T) {
	t.Parallel()
	a, b := twoAgents(t)
	a.write("docs/features/0007-widget.md", doc("0007", "A widget", "Draft", "", "- [ ] Build it\n- [ ] Test it"))
	a.commitAll("two boxes")
	a.git("push", "-q", "origin", "HEAD:refs/heads/main")
	b.git("pull", "-q", "--ff-only")
	a.run("start", "0007").ok()
	w := a.claimWorktree("work/0007")

	// A box committed and not yet pushed is the holder's progress, not the published one.
	w.write("docs/features/0007-widget.md", doc("0007", "A widget", "Draft", "", "- [x] Build it\n- [ ] Test it"))
	w.commitAll("Build it")
	mine := claimItem(t, w.plan("next", "--json"), "0007")
	if mine.Done != 1 || mine.Total != 2 || publishedOf(mine) != "0/2" {
		t.Errorf("holder reads done %d/%d and published %s, want 1/2 and 0/2", mine.Done, mine.Total, publishedOf(mine))
	}

	// The other clone has never fetched the claim: its tip is advertised and unreadable.
	theirs := claimItem(t, b.plan("next", "--json"), "0007")
	if got := publishedOf(theirs); got != "unavailable:unfetched" {
		t.Errorf("an unfetched tip reads %s", got)
	}
	if theirs.Done != 0 || theirs.Total != 0 || theirs.Moved != nil {
		t.Errorf("existing fields changed for an unfetched claim: %d/%d moved %v", theirs.Done, theirs.Total, theirs.Moved)
	}

	w.git("push", "-q")
	b.git("fetch", "-q", "origin")
	theirs = claimItem(t, b.plan("next", "--json"), "0007")
	if got := publishedOf(theirs); got != "1/2" || theirs.Done != 1 || theirs.Total != 2 {
		t.Errorf("after the push another clone reads published %s and done %d/%d, want 1/2", got, theirs.Done, theirs.Total)
	}
	if theirs.Moved == nil || !theirs.Published.Moved.Equal(*theirs.Moved) {
		t.Errorf("published moved %v disagrees with moved %v at the same tip", theirs.Published.Moved, theirs.Moved)
	}

	if got := publishedOf(claimItem(t, b.plan("next", "--json", "--offline"), "0007")); got != "unavailable:offline" {
		t.Errorf("--offline reads %s", got)
	}

	// Nothing published: the remote answers and no longer carries the branch.
	a.git("push", "-q", "origin", ":refs/heads/work/0007")
	if got := publishedOf(claimItem(t, a.plan("next", "--json"), "0007")); got != "unavailable:unpublished" {
		t.Errorf("a claim the remote does not carry reads %s", got)
	}

	b.git("remote", "set-url", "origin", filepath.Join(b.Root, "nowhere.git"))
	if got := publishedOf(claimItem(t, b.plan("next", "--json"), "0007")); got != "unavailable:unreachable" {
		t.Errorf("an unanswered remote reads %s", got)
	}
}

func TestNextNamesThePushOnlyWhileTheHoldersDraftIsAheadOfItsRemoteTip(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	a.run("start", "0007").ok()
	w := a.claimWorktree("work/0007")
	w.run("next").ok().lacks("git push")

	w.write("widget.go", "package widget\n")
	w.commitAll("Start the widget")
	w.run("next").ok().has("0007 has commits its remote branch lacks", "git push")
	if plan := w.plan("next", "--json"); !strings.Contains(plan.Guidance, "run git push") {
		t.Errorf("--json guidance does not name the push: %q", plan.Guidance)
	}
	// Elsewhere the claim is somebody else's, and the push is not the reader's to make.
	a.run("next").ok().lacks("git push")
	// Offline nothing says the remote lacks it.
	w.run("next", "--offline").ok().lacks("git push")

	w.git("push", "-q")
	w.run("next").ok().lacks("git push")

	// After submission only finish publishes, so the hint is quiet.
	w.write("docs/features/0007-widget.md", doc("0007", "A widget", "Draft", "", "- [x] Build it"))
	submitting(w, "0007").ok()
	w.run("next").ok().lacks("git push")
}

func TestAQuestionOnAClaimTravelsToEveryOtherClone(t *testing.T) {
	t.Parallel()
	a, b := twoAgents(t)
	a.run("start", "0007").ok()
	w := a.claimWorktree("work/0007")
	w.write("widget.go", "package widget\n")
	w.commitAll("Start the widget")

	w.run("block", "0007", "Should widgets expire?").ok()
	if local, remote := w.gitOut(nil, "rev-parse", "HEAD"),
		w.gitOut(nil, "ls-remote", "origin", "refs/heads/work/0007"); !strings.HasPrefix(remote, local) {
		t.Fatalf("block left the remote at %q, not the question's commit %s", remote, local)
	}
	w.run("next").ok().lacks("git push")

	// Unfetched, the tip cannot be read: this clone's copy is the answer it has, and
	// published_unavailable says the claim's own state is unknown.
	if item := claimItem(t, b.plan("next", "--json"), "0007"); item.PublishedUnavailable != "unfetched" {
		t.Errorf("an unfetched claim reads %+v", item)
	}
	// After a fetch the other clone sees the claim blocked by the holder's question.
	b.git("fetch", "-q", "origin")
	plan := b.plan("next", "--json")
	if item := claimItem(t, plan, "0007"); len(plan.Blocked) != 1 || item.WaitingOn != "Should widgets expire?" {
		t.Errorf("another clone does not read 0007 blocked by its question: %+v", plan)
	}
	// The holder's trunk checkout shares the claim's objects, so it reads the tip too.
	a.run("next").ok().has("Should widgets expire?")

	// The holder records the answer on the claim, and every clone reads it unblocked.
	doc := w.read("docs/features/0007-widget.md")
	at := strings.Index(doc, "## Open questions")
	w.write("docs/features/0007-widget.md", doc[:at]+strings.Replace(doc[at:], "- [ ] ", "- [x] ", 1))
	w.commitAll("Answer: widgets never expire")
	w.git("push", "-q")
	b.git("fetch", "-q", "origin")
	if plan := b.plan("next", "--json"); len(plan.Blocked) != 0 || len(plan.Taken) != 1 {
		t.Errorf("an answered question still blocks on another clone: %+v", plan)
	}
}

func TestBlockElsewherePublishesNothing(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	before := a.gitOut(nil, "ls-remote", "origin", "refs/heads/main")
	a.run("block", "0007", "Should widgets expire?").ok()
	if after := a.gitOut(nil, "ls-remote", "origin", "refs/heads/main"); after != before {
		t.Errorf("block on the trunk pushed it: %s -> %s", before, after)
	}
}

func TestAQuestionThatCannotBePublishedStaysCommittedAndSaysSo(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	a.run("start", "0007").ok()
	w := a.claimWorktree("work/0007")
	w.git("remote", "set-url", "origin", filepath.Join(a.Root, "nowhere.git"))
	w.run("block", "0007", "Should widgets expire?").fails(2).errHas("the question is committed", "push the branch yourself")
	if subject := w.gitOut(nil, "log", "-1", "--format=%s"); !strings.Contains(subject, "Ask 0007") {
		t.Errorf("the question's commit is missing; HEAD is %q", subject)
	}

	// The retry adds no second box and publishes the one already committed.
	w.git("remote", "set-url", "origin", filepath.Join(a.Root, "..", "origin.git"))
	w.run("block", "0007", "Should widgets expire?").ok()
	if n := strings.Count(w.read("docs/features/0007-widget.md"), "Should widgets expire?"); n != 1 {
		t.Errorf("the retry left %d copies of the question", n)
	}
	if local, remote := w.gitOut(nil, "rev-parse", "HEAD"),
		w.gitOut(nil, "ls-remote", "origin", "refs/heads/work/0007"); !strings.HasPrefix(remote, local) {
		t.Errorf("the retry did not publish the question: remote %q, local %s", remote, local)
	}
}

func TestTheHolderResumesItsBlockedClaimFromItsTrunkCheckout(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	a.run("start", "0007").ok()
	w := a.claimWorktree("work/0007")
	w.run("block", "0007", "Should widgets expire?").ok()
	a.run("next").ok().has("Should widgets expire?")
	a.run("start", "0007").ok().has("work/0007")
}

func TestAReopenedClaimPublishesNothingBeforeFinish(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	a.run("start", "0007").ok()
	w := a.claimWorktree("work/0007")
	w.write("docs/features/0007-widget.md", doc("0007", "A widget", "Draft", "", "- [x] Build it"))
	submitting(w, "0007").ok()
	w.git("push", "-q")
	w.run("reopen", "0007", "review asked for more").ok()
	w.write("widget.go", "package widget\n")
	w.commitAll("Revise the widget")
	w.run("next").ok().lacks("git push")

	before := w.gitOut(nil, "ls-remote", "origin", "refs/heads/work/0007")
	w.run("block", "0007", "Should widgets expire?").ok()
	if after := w.gitOut(nil, "ls-remote", "origin", "refs/heads/work/0007"); after != before {
		t.Errorf("block published a reopened revision before finish: %s -> %s", before, after)
	}
}

func TestEveryPushNamesTheClaimBranchWhateverThePushConfig(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	a.run("start", "0007").ok()
	w := a.claimWorktree("work/0007")
	// A bare push here would go to the trunk.
	w.git("config", "remote.origin.push", "HEAD:refs/heads/main")
	trunk := w.gitOut(nil, "ls-remote", "origin", "refs/heads/main")

	w.write("widget.go", "package widget\n")
	w.commitAll("Start the widget")
	if plan := w.plan("next", "--json"); !strings.Contains(plan.Guidance, "git push origin HEAD:refs/heads/work/0007") {
		t.Errorf("the hint does not print the exact push: %q", plan.Guidance)
	}

	w.run("block", "0007", "Should widgets expire?").ok()
	if got := w.gitOut(nil, "ls-remote", "origin", "refs/heads/main"); got != trunk {
		t.Errorf("block pushed the claim to the trunk: %s -> %s", trunk, got)
	}
	if local, remote := w.gitOut(nil, "rev-parse", "HEAD"),
		w.gitOut(nil, "ls-remote", "origin", "refs/heads/work/0007"); !strings.HasPrefix(remote, local) {
		t.Errorf("block left the claim at %q, not %s", remote, local)
	}
}

func TestAStaleSecondRemoteDoesNotStandInForTheClaimsOwn(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	// A backup that sorts before origin and stops at the claim receipt.
	backup := filepath.Join(a.Root, "..", "backup.git")
	gitIn(t, a.Root, "init", "-q", "--bare", backup)
	a.run("start", "0007").ok()
	w := a.claimWorktree("work/0007")
	w.git("remote", "add", "backup", backup)
	w.git("push", "-q", "backup", "HEAD:refs/heads/work/0007")
	w.write("docs/features/0007-widget.md", doc("0007", "A widget", "Draft", "", "- [x] Build it"))
	w.commitAll("Build it")
	w.git("push", "-q", "origin", "HEAD:refs/heads/work/0007")

	plan := w.plan("next", "--json")
	if strings.Contains(plan.Guidance, "git push") {
		t.Errorf("the stale backup made next ask for a push: %q", plan.Guidance)
	}
	if got := publishedOf(claimItem(t, plan, "0007")); got != "1/1" {
		t.Errorf("published reads %s from the stale backup, want 1/1 from origin", got)
	}
}

func TestARenamedDocStillReadsAtTheTip(t *testing.T) {
	t.Parallel()
	a, b := twoAgents(t)
	a.run("start", "0007").ok()
	w := a.claimWorktree("work/0007")
	w.git("mv", "docs/features/0007-widget.md", "docs/features/0007-gadget.md")
	w.write("docs/features/0007-gadget.md", doc("0007", "A gadget", "Draft", "", "- [x] Build it"))
	w.commitAll("Build it, as a gadget")
	w.run("block", "0007", "Should gadgets expire?").ok()

	b.git("fetch", "-q", "origin")
	plan := b.plan("next", "--json")
	item := claimItem(t, plan, "0007")
	if got := publishedOf(item); got != "1/1" {
		t.Errorf("a renamed doc reads published %s on another clone, want 1/1", got)
	}
	if item.WaitingOn != "Should gadgets expire?" {
		t.Errorf("a renamed doc's question is missed on another clone: %+v", item)
	}

	// No doc carrying the id on the tip is unavailable, not 0/0.
	w.git("rm", "-q", "docs/features/0007-gadget.md")
	w.commitAll("Lose the doc")
	w.git("push", "-q", "origin", "HEAD:refs/heads/work/0007")
	b.git("fetch", "-q", "origin")
	if got := publishedOf(claimItem(t, b.plan("next", "--json"), "0007")); got != "unavailable:unfetched" {
		t.Errorf("a tip without the doc reads %s", got)
	}
}

func TestALocalQuestionStillBlocksAClaimReadAtItsTip(t *testing.T) {
	t.Parallel()
	a, b := twoAgents(t)
	a.run("start", "0007").ok()
	b.git("fetch", "-q", "origin")
	b.run("block", "0007", "Should widgets expire?").ok()
	plan := b.plan("next", "--json")
	if item := claimItem(t, plan, "0007"); item.WaitingOn != "Should widgets expire?" {
		t.Errorf("the board dropped this checkout's question for the tip's: %+v", item)
	}
	b.run("start", "0007").fails(1).has("blocked")
}

func TestAReopenedClaimStaysUnpublishedWhateverTheUsersGitConfig(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	a.run("start", "0007").ok()
	w := a.claimWorktree("work/0007")
	w.git("config", "grep.patternType", "fixed")
	w.git("config", "log.showSignature", "true")
	w.write("docs/features/0007-widget.md", doc("0007", "A widget", "Draft", "", "- [x] Build it"))
	submitting(w, "0007").ok()
	w.git("push", "-q", "origin", "HEAD:refs/heads/work/0007")
	w.run("reopen", "0007", "review asked for more").ok()
	w.write("widget.go", "package widget\n")
	w.commitAll("Revise the widget")
	if plan := w.plan("next", "--json"); strings.Contains(plan.Guidance, "git push") {
		t.Errorf("a reopened claim was told to push: %q", plan.Guidance)
	}
	before := w.gitOut(nil, "ls-remote", "origin", "refs/heads/work/0007")
	w.run("block", "0007", "Should widgets expire?").ok()
	if after := w.gitOut(nil, "ls-remote", "origin", "refs/heads/work/0007"); after != before {
		t.Errorf("block published a reopened revision: %s -> %s", before, after)
	}
}

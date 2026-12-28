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

	// A retry resumes the claim, and resuming restores the upstream too.
	a.git("branch", "--unset-upstream", "work/0007")
	a.run("start", "0007").ok()
	if got := w.gitOut(nil, "rev-parse", "--abbrev-ref", "@{upstream}"); got != "origin/work/0007" {
		t.Fatalf("a resumed claim tracks %q, want origin/work/0007", got)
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

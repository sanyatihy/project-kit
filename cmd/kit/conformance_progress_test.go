package main

// Conformance: a claim's progress reads the same from every machine (0096). The push is
// the heartbeat, so these tests stand two clones of one remote side by side.

import (
	"testing"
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

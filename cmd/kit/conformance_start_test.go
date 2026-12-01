package main

import (
	"strings"
	"testing"
)

// started runs kit start and returns the checkout it printed.
func started(p *project, args ...string) *project {
	p.t.Helper()
	r := p.run(append([]string{"start"}, args...)...).ok()
	for _, line := range strings.Split(r.Stdout, "\n") {
		if path, ok := strings.CutPrefix(line, "checkout: "); ok {
			return projectAt(p.t, path)
		}
	}
	p.t.Fatalf("kit start printed no checkout:\n%s", r.Stdout)
	return nil
}

func TestStartRecordsIntentAndRetriesWithoutAnotherCommit(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"plan", "work"} {
		t.Run(mode, func(t *testing.T) {
			p := setUp(t)
			p.commitAll("setup")
			p.git("branch", "-m", "main")
			w := started(p, "--"+mode, "Requested outcome")
			if w.Root == p.Root || p.headBranch() != "main" {
				t.Fatal("start moved the invoking checkout instead of making one")
			}
			head := w.gitOut(nil, "rev-parse", "HEAD")
			// Recorded in the branch's config, so the branch carries no commit for it.
			if intent := w.gitOut(nil, "config", "--get", "branch."+w.headBranch()+".kitIntent"); !strings.Contains(intent, "Requested outcome") {
				t.Fatalf("intent not recorded: %q", intent)
			}
			if head != p.gitOut(nil, "rev-parse", "main") {
				t.Fatal("start committed something")
			}
			w.write("draft.txt", "keep in progress\n")
			if again := started(p, "--"+mode, "Requested outcome"); again.Root != w.Root {
				t.Fatalf("retry made %s, want %s", again.Root, w.Root)
			}
			if head != w.gitOut(nil, "rev-parse", "HEAD") || w.read("draft.txt") != "keep in progress\n" {
				t.Fatal("retry duplicated start or touched work in progress")
			}
		})
	}
}

func TestStartWorksFromAStaleDetachedOrBusyCheckout(t *testing.T) {
	t.Parallel()
	a, b := twoAgents(t)
	b.write("moved.txt", "trunk moved on\n")
	b.commitAll("trunk moves")
	b.git("push", "-q", "origin", "HEAD")

	// Detached, behind, and with uncommitted work: none of it is touched, and the new
	// branch starts from the published trunk rather than from here.
	a.git("switch", "-q", "--detach")
	a.write("dirty.txt", "valuable\n")
	w := started(a, "--work", "Small fix")
	if !w.exists("moved.txt") {
		t.Fatal("work did not start from the published trunk")
	}
	if a.read("dirty.txt") != "valuable\n" || a.gitOut(nil, "rev-parse", "--abbrev-ref", "HEAD") != "HEAD" {
		t.Fatal("start disturbed the invoking checkout")
	}
	a.run("start", "--work", "A widget").fails(2).errHas("already has a plan")
}

func TestStartPublishesOnlyAnEmptyBaseAndPreservesTheIndex(t *testing.T) {
	t.Parallel()
	p := setUp(t)
	origin := p.path("../remote.git")
	gitIn(t, p.Root, "init", "--bare", origin)
	p.git("remote", "add", "origin", origin)
	p.write("product.txt", "staged\n")
	p.git("add", "product.txt")
	p.write("product.txt", "unstaged\n")
	p.run("start", "--work", "Build requested product").ok()
	if tree := p.gitOut(nil, "ls-tree", "-r", "--name-only", "main"); tree != "" {
		t.Fatalf("product leaked into main: %s", tree)
	}
	if p.read("product.txt") != "unstaged\n" || p.gitOut(nil, "show", ":product.txt") != "staged" {
		t.Fatal("start changed staged or unstaged content")
	}
	if !hasRemoteBranch(t, p, "main") {
		t.Fatal("empty base was not published")
	}
	head := p.gitOut(nil, "rev-parse", "HEAD")
	p.run("start", "--work", "Build requested product").ok()
	if head != p.gitOut(nil, "rev-parse", "HEAD") {
		t.Fatal("retry repeated setup")
	}
}

func TestStartResumesAfterEmptyBaseAndRefusesForeignRemoteHistory(t *testing.T) {
	t.Parallel()
	p := setUp(t)
	p.git("commit", "--allow-empty", "-m", "Initialize review base")
	p.git("branch", "-m", "main")
	p.write("keep.txt", "uncommitted\n")
	p.run("start", "--plan", "first round").ok()
	if p.read("keep.txt") != "uncommitted\n" {
		t.Fatal("recovery lost work")
	}
	a, _ := twoAgents(t)
	q := setUp(t)
	q.git("remote", "add", "origin", a.gitOut(nil, "remote", "get-url", "origin"))
	q.run("start", "--plan", "fresh").fails(2).errHas("already has history")
	if q.resolves("HEAD") {
		t.Fatal("refusal created history")
	}
}

func TestStartResumesAnIntentSavedBeforeItsWorktree(t *testing.T) {
	t.Parallel()
	p := setUp(t)
	p.commitAll("setup")
	p.git("branch", "-m", "main")
	p.withGit("if [ \"$3\" = worktree ]; then exit 9; fi", "start", "--work", "Small fix").fails(2).errHas("intent saved")
	if w := started(p, "--work", "Small fix"); w.headBranch() != "spike/small-fix" {
		t.Fatal("did not resume saved start")
	}
}

func TestHarvestCannotTurnPlanningIntoImplementation(t *testing.T) {
	t.Parallel()
	p := setUp(t)
	p.run("start", "--plan", "unapproved round").ok()
	p.run("harvest", "Unapproved work", "--box", "Done").fails(2).errHas("planning branch")
}

package main

// Conformance: a claim belongs to the actor named at acquisition (0100). KIT_ACTOR is
// self-asserted; without it, and for claims made before it, ownership stays with the clone.

import (
	"bytes"
	"errors"
	"os/exec"
	"strings"
	"testing"

	"github.com/sanyatihy/project-kit/internal/kit"
)

// runAs is run under KIT_ACTOR=actor.
func (p *project) runAs(actor string, args ...string) *result {
	p.t.Helper()
	cmd := exec.Command(kitBinary(p.t), args...)
	cmd.Dir = p.Root
	cmd.Env = gitEnv("TERM=dumb", "KIT_ACTOR="+actor)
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
	a.runAs("worker-1@host", "claim", "0007").ok()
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
	w.runAs("lead@host", "harvest", "Small change", "--box", "Small change").ok()
	feature(w, "0008", "small-change", "Small change", "Draft", "- [x] Small change")
	w.runAs("lead@host", "finish", "--", "true").ok().has("published: true")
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
	a.runAs(" padded", "claim", "0007").fails(2).errHas("KIT_ACTOR")
	if a.resolves("refs/kit/claims/0007") {
		t.Fatal("a refused actor left a claim attempt")
	}
}

package main

import (
	"encoding/json"
	"slices"
	"testing"
)

// behindByOneSubmission is b's view after a merged a feature on the trunk and b fetched
// without pulling: the doc exists on origin/main and not here.
func behindByOneSubmission(t *testing.T) *project {
	t.Helper()
	a, b := twoAgents(t)
	feature(a, "0008", "gadget", "A gadget", "Submitted", "- [x] Built")
	a.commitAll("0008 lands")
	a.git("push", "-q", "origin", "HEAD:refs/heads/main")
	b.git("fetch", "-q", "origin")
	return b
}

func TestABehindCheckoutIsOneStaleLineAndNotAFrozenDoc(t *testing.T) {
	t.Parallel()
	b := behindByOneSubmission(t)

	codes := b.auditCodes()
	if slices.Contains(codes, "frozen-doc") {
		t.Errorf("a doc that merged after this checkout pulled was reported frozen: %v", codes)
	}
	b.run("audit").ok().has("checkout-stale", "1 commit behind origin/main", "git pull --ff-only")
}

func TestNextOnABehindCheckoutNamesThePullOnceAndBlamesNoFeature(t *testing.T) {
	t.Parallel()
	b := behindByOneSubmission(t)

	r := b.run("next", "--json").ok()
	var plan struct {
		Blocked []struct{ ID string } `json:"blocked"`
		Ready   []struct{ ID string } `json:"ready"`
		Action  struct {
			Kind    string   `json:"kind"`
			Command []string `json:"command"`
		} `json:"action"`
	}
	if err := json.Unmarshal([]byte(r.Stdout), &plan); err != nil {
		t.Fatalf("next --json: %v\n%s", err, r.Stdout)
	}
	if len(plan.Blocked) != 0 || len(plan.Ready) != 1 {
		t.Errorf("staleness was charged to a feature: ready %v, blocked %v", plan.Ready, plan.Blocked)
	}
	if plan.Action.Kind != "update_trunk" || !slices.Equal(plan.Action.Command, []string{"git", "pull", "--ff-only"}) {
		t.Errorf("action = %+v, want update_trunk with git pull --ff-only", plan.Action)
	}
	b.run("next").ok().
		has("free once this checkout is current", "1 commit behind origin/main").
		lacks("kit start 0007", "waiting on:")
}

func TestAFrozenDocEditedHereIsStillReportedWhileBehind(t *testing.T) {
	t.Parallel()
	a, b := twoAgents(t)
	feature(a, "0008", "gadget", "A gadget", "Submitted", "- [x] Built")
	a.commitAll("0008 lands")
	a.git("push", "-q", "origin", "HEAD:refs/heads/main")
	b.git("pull", "-q", "--ff-only")
	feature(a, "0009", "more", "More", "Draft", "- [ ] Later")
	a.commitAll("trunk moves on")
	a.git("push", "-q", "origin", "HEAD:refs/heads/main")
	b.git("fetch", "-q", "origin")
	feature(b, "0008", "gadget", "A gadget", "Draft", "- [ ] Rebuilt")

	if codes := b.auditCodes(); !slices.Contains(codes, "frozen-doc") {
		t.Errorf("a local edit to a frozen doc went unreported on a behind checkout: %v", codes)
	}
}

func TestABoardWhoseWorkHasLandedIsNotCalledUnplanned(t *testing.T) {
	t.Parallel()
	p := setUp(t)
	feature(p, "0001", "done", "Done", "Submitted", "- [x] Built")
	p.commitAll("landed")
	p.run("next").ok().has("everything planned has landed").lacks("nothing is planned yet")
}

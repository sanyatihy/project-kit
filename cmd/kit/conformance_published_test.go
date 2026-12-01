package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func longDesign(id, status string) string {
	return "---\nid: " + id + "\ntitle: Cache\nstatus: " + status + "\ncreated: 2026-01-01\nneeds:\n---\n\n" +
		"## Problem\nPages are slow.\n\n## Design\nIt caches. A shared one was tried. It failed. So it is local.\n\n" +
		"## Tasks\n- [ ] Cache\n"
}

func TestAnApprovedPlanOnTheTrunkIsNotJudgedForStyle(t *testing.T) {
	t.Parallel()
	a, b := twoAgents(t)
	a.write("docs/features/0008-cache.md", longDesign("0008", "Draft"))
	a.commitAll("approved before doc-long existed")
	a.git("push", "-q", "origin", "HEAD:refs/heads/main")
	b.git("pull", "-q", "--ff-only")

	if codes := b.auditCodes(); slices.Contains(codes, "doc-long") {
		t.Errorf("an approved plan on the trunk was judged for style: %v", codes)
	}
	// Changing its Design is writing prose, and that is judged.
	b.write("docs/features/0008-cache.md", strings.Replace(longDesign("0008", "Draft"), "So it is local.", "So it is local. Again.", 1))
	if codes := b.auditCodes(); !slices.Contains(codes, "doc-long") {
		t.Errorf("a rewritten Design went unjudged: %v", codes)
	}
}

func TestLeftoverGuidanceAndALongTaskListAreReported(t *testing.T) {
	t.Parallel()
	p := cleanProject(t)
	var boxes []string
	for i := 1; i <= 13; i++ {
		boxes = append(boxes, fmt.Sprintf("- [ ] Step %d", i))
	}
	feature(p, "0002", "big", "Big", "Draft", strings.Join(boxes, "\n"))
	p.run("audit").ok().has("doc-long", "## Tasks holds 13 boxes")

	feature(p, "0003", "guided", "Guided", "Draft", "- [ ] Do it")
	p.write("docs/features/0003-guided.md", p.read("docs/features/0003-guided.md")+
		"\n## Log\n<!-- What the doing taught. -->\n")
	p.run("audit").ok().has("template guidance is still in the doc")

	// A comment quoted in a code span is prose about comments, not one.
	p.write("docs/features/0003-guided.md", strings.Replace(p.read("docs/features/0003-guided.md"),
		"<!-- What the doing taught. -->", "Guidance lives in `<!-- -->`.", 1))
	p.run("audit").ok().lacks("template guidance")
}

func TestFinishRefusesAPlanWhoseProseArgues(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	a.run("start", "--plan", "next round").ok()
	a.write("docs/features/0008-cache.md", longDesign("0008", "Draft"))
	a.run("finish").fails(2).errHas("doc-long", "runs 4 sentences")
}

func TestASquashMergedClaimIsListedAndItsReleaseRuns(t *testing.T) {
	t.Parallel()
	a, reviewer := twoAgents(t)
	a.run("claim", "0007").ok()
	w := a.claimWorktree("work/0007")
	w.write("widget.go", "package widget\n")
	w.write("docs/features/0007-widget.md", doc("0007", "Widget", "Draft", "", "- [x] Build it"))
	submitting(w, "0007").ok()
	w.git("push", "-q", "origin", "HEAD")
	reviewer.git("fetch", "-q", "origin")
	reviewer.git("merge", "-q", "--squash", "origin/work/0007")
	reviewer.commitAll("Merge 0007")
	reviewer.git("push", "-q", "origin", "HEAD")
	a.git("pull", "-q", "--ff-only", "origin", "main")

	a.run("next").ok().has("merged — release the claim", "kit release 0007")
	a.run("release", "0007").ok()
	a.run("next").ok().lacks("merged — release the claim")
}

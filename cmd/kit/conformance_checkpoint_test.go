package main

import (
	"slices"
	"testing"
)

// checkpointed is a claim whose first box merged while its doc stayed Draft, daysOld ago.
func checkpointed(p *project, daysOld int) {
	p.t.Helper()
	feature(p, "0002", "infra", "Infra", "Draft", "- [ ] Apply the network\n- [ ] Apply the cluster")
	p.commitAllAt("the plan", daysAgo(daysOld+1))
	trunk := p.headBranch()
	p.git("checkout", "-q", "-b", "work/0002")
	feature(p, "0002", "infra", "Infra", "Draft", "- [x] Apply the network\n- [ ] Apply the cluster")
	p.write("network.tf", "# network\n")
	p.commitAllAt("0002: apply the network", daysAgo(daysOld))
	p.git("checkout", "-q", trunk)
	p.git("merge", "-q", "--ff-only", "work/0002")
}

func TestADraftCheckpointKeepsItsClaimAndNoOutputAdvisesReleasingIt(t *testing.T) {
	t.Parallel()
	p := cleanProject(t)
	checkpointed(p, 0)

	if codes := p.auditCodes(); len(codes) != 0 {
		t.Errorf("a fresh checkpoint drew findings: %v", codes)
	}
	p.run("next").ok().has("taken", "0002", "work/0002").lacks("kit release 0002", "merged before")
}

func TestAnAbandonedCheckpointStillAges(t *testing.T) {
	t.Parallel()
	p := cleanProject(t)
	checkpointed(p, 40)
	p.run("audit").ok().has("stalled", "0002", "kit pause")
}

func TestAPausedClaimIsNotStalled(t *testing.T) {
	t.Parallel()
	p := cleanProject(t)
	abandonedClaim(p, "0002", "stuck", 40)
	trunk := p.headBranch()
	p.git("checkout", "-q", "0002-stuck")
	p.write("docs/features/0002-stuck.md", p.read("docs/features/0002-stuck.md")+
		"\n## Log\n\n- "+daysAgo(40)+" — paused: the drills run when the owner picks a date\n")
	p.commitAllAt("Pause 0002: the drills run when the owner picks a date", daysAgo(40))
	p.git("checkout", "-q", trunk)

	if codes := p.auditCodes(); slices.Contains(codes, "stalled") {
		t.Errorf("a paused claim was reported stalled: %v", codes)
	}
}

func TestAPauseThatMergedShowsOnTheFreeFeature(t *testing.T) {
	t.Parallel()
	p := cleanProject(t)
	feature(p, "0002", "gb10", "Serve on the GB10", "Draft", "- [x] Build\n- [ ] Measure on the GB10")
	p.write("docs/features/0002-gb10.md", p.read("docs/features/0002-gb10.md")+
		"\n## Log\n\n- "+daysAgo(5)+" — paused: the remaining boxes need the GB10\n")
	p.commitAll("Pause 0002: the remaining boxes need the GB10")

	p.run("next").ok().has("0002", "paused: the remaining boxes need the GB10")
}

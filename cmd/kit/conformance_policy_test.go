package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// runAs is run with extra environment, such as KIT_ROLE.
func (p *project) runAs(env []string, args ...string) *result {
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

// policyOnTrunk merges a policy into the published trunk, as a reviewed merge would.
func policyOnTrunk(p *project, content string) {
	p.t.Helper()
	p.write("docs/POLICY.md", content)
	p.commitAll("Approve the policy")
	p.git("push", "-q", "origin", "HEAD:refs/heads/main")
}

// withoutPolicy takes the policy `kit init` wrote off the published trunk: a project from
// before 0098, which has never merged one.
func withoutPolicy(p *project) {
	p.t.Helper()
	p.git("rm", "-q", "docs/POLICY.md")
	p.commitAll("No policy")
	p.git("push", "-q", "origin", "HEAD:refs/heads/main")
}

func TestAnInvalidTrunkPolicyRefusesRoleGatedWrites(t *testing.T) {
	t.Parallel()
	for name, content := range map[string]string{
		"unknown key":     "review slots: 3\nclaim cap: 2\n",
		"duplicate key":   "review slots: 3\nreview slots: 4\n",
		"malformed value": "review slots: three\n",
		"prose":           "Workers may not plan.\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a, _ := twoAgents(t)
			policyOnTrunk(a, content)
			a.run("new", "Eighth").fails(2).errHas("policy_invalid", "docs/POLICY.md on main")
			if a.exists("docs/features/0008-eighth.md") {
				t.Fatal("a refused new still wrote a doc")
			}
			out := startResult(a, 2, "0007", "--json")
			if out["outcome"] != "refused" || out["code"] != "policy_invalid" || out["id"] != "0007" {
				t.Fatalf("start --json: %v", out)
			}
			if got := failedFinish(a.run("finish", "--json", "--", "true")); got["code"] != "policy_invalid" {
				t.Fatalf("finish --json: %v", got)
			}
			// Reading is never gated, and help is not a write.
			a.run("next").ok().has("review: unknown — docs/POLICY.md on main is invalid")
			a.run("new", "--help").ok()
		})
	}
}

func TestAnUnreadableTrunkPolicyRefusesRoleGatedWrites(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	a.git("rm", "-q", "docs/POLICY.md")
	a.write("docs/POLICY.md/README.md", "a directory, not a policy\n")
	a.commitAll("Not a file")
	a.git("push", "-q", "origin", "HEAD:refs/heads/main")
	a.run("block", "0007", "Which acquirer?").fails(2).errHas("policy_invalid", "not a regular file")
}

func TestOnlyTheTrunkCopyOfThePolicyCounts(t *testing.T) {
	t.Parallel()
	// A branch's broken copy changes nothing while the trunk has none.
	a, _ := twoAgents(t)
	withoutPolicy(a)
	b := projectAt(t, a.path("../b2"))
	gitIn(t, a.path(".."), "clone", "-q", a.path("../origin.git"), b.Root)
	b.git("switch", "-q", "-c", "scratch")
	b.write("docs/POLICY.md", "claim cap: 1\n")
	b.commitAll("A branch copy")
	b.run("new", "Eighth").ok()

	// And a branch's repaired copy does not lift the trunk's refusal, committed or not.
	policyOnTrunk(a, "claim cap: 1\n")
	a.git("switch", "-q", "-c", "repair")
	a.write("docs/POLICY.md", "review slots: 3\n")
	a.run("new", "Ninth").fails(2).errHas("policy_invalid")
	a.commitAll("Repair on a branch")
	a.run("new", "Ninth").fails(2).errHas("policy_invalid")
}

func TestAValidTrunkPolicyLetsWritesRun(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	policyOnTrunk(a, "# POLICY\n\nreview slots: 5\n")
	a.runAs([]string{"KIT_ROLE=lead"}, "new", "Eighth").ok()
}

func TestOneTableGatesOperationsByRole(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	policyOnTrunk(a, "review slots: 3\n")
	head := a.gitOut(nil, "rev-parse", "HEAD")

	// An unset role is a worker, and a worker may not plan, drop, park or activate.
	for _, env := range [][]string{nil, {"KIT_ROLE=worker"}} {
		for _, args := range [][]string{
			{"new", "Eighth"},
			{"start", "--plan", "next round"},
			{"drop", "0007", "not needed"},
			{"park", "0007", "later"},
			{"activate", "0007"},
		} {
			a.runAs(env, args...).fails(2).errHas("role_refused", "role worker may not run kit "+args[0], "lead work")
		}
	}
	// Addressed to the agent: it must not escalate itself.
	a.runAs(nil, "new", "Eighth").fails(2).errHas("KIT_ROLE is unset, so this actor is a worker",
		"Do not change KIT_ROLE: ask whoever started you, or kit block the question").lacks("KIT_ROLE=lead")
	if a.gitOut(nil, "rev-parse", "HEAD") != head || a.exists("docs/features/0008-eighth.md") || len(a.branches()) != 1 {
		t.Fatal("a refused operation changed the project")
	}

	// A role kit does not know grants nothing, not even worker operations.
	a.runAs([]string{"KIT_ROLE=admin"}, "block", "0007", "Which acquirer?").fails(2).errHas("role_refused", `KIT_ROLE="admin" is not a role`)
	if r := a.runAs([]string{"KIT_ROLE=admin"}, "start", "0007", "--json").fails(2); !strings.Contains(r.Stdout, `"code": "role_refused"`) {
		t.Fatalf("start --json: %s", r.Stdout)
	}

	// A worker claims and builds; a lead may also plan.
	a.runAs(nil, "start", "0007").ok()
	a.runAs([]string{"KIT_ROLE=lead"}, "new", "Eighth").ok()
	a.runAs([]string{"KIT_ROLE=lead"}, "start", "--plan", "next round").ok()
	a.runAs([]string{"KIT_ROLE=worker"}, "start", "--work", "Small fix").ok()
}

func TestNoPolicyOnTheTrunkMeansNoGate(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	withoutPolicy(a)
	// Only a working-tree copy, which is not the trunk's.
	a.write("docs/POLICY.md", "review slots: 3\n")
	a.runAs([]string{"KIT_ROLE=worker"}, "new", "Eighth").ok()
	a.runAs([]string{"KIT_ROLE=admin"}, "start", "--plan", "next round").ok()
}

// reviewQueue is a trunk with a policy, 0007 submitted and awaiting review, and 0008 free.
func reviewQueue(t *testing.T, slots string) *project {
	t.Helper()
	a, _ := twoAgents(t)
	feature(a, "0008", "gadget", "A gadget", "Draft", "- [ ] Build it")
	policyOnTrunk(a, "review slots: "+slots+"\n")
	shipOnItsBranch(a, "0007", "widget", "A widget")
	return a
}

func TestAFullReviewQueueMakesNextSayWaitAndStartWarn(t *testing.T) {
	t.Parallel()
	a := reviewQueue(t, "1")
	plan := a.plan("next", "--json")
	if plan.Review == nil || plan.Review.State != "full" || plan.Review.Slots != 1 || plan.Review.Awaiting != 1 {
		t.Fatalf("review = %+v", plan.Review)
	}
	if plan.Action == nil || plan.Action.Kind != "wait" || len(plan.Action.Command) != 0 || !strings.Contains(plan.Guidance, "review is full") {
		t.Fatalf("a full queue still routes to start: %+v %q", plan.Action, plan.Guidance)
	}
	a.run("next").ok().has("free once review has room", "review: 1 awaiting, 1 review slots (full)", "Wait instead of starting work").lacks("start here")
	// Advice, not a gate: the claim is still won.
	a.run("start", "0008").ok().errHas("warning — review is full: 1 submission awaits review against 1 review slots")
}

func TestReviewWithRoomChangesNothing(t *testing.T) {
	t.Parallel()
	a := reviewQueue(t, "2")
	plan := a.plan("next", "--json")
	if plan.Review == nil || plan.Review.State != "room" || plan.Action.Kind != "start" {
		t.Fatalf("review = %+v, action = %+v", plan.Review, plan.Action)
	}
	a.run("next").ok().has("start here", "review: 1 awaiting, 2 review slots (room)")
	a.run("start", "0008").ok().lacks("warning")
}

func TestAnUnreadableReviewQueueIsUnknownNotRoom(t *testing.T) {
	t.Parallel()
	a := reviewQueue(t, "3")
	if plan := a.plan("next", "--json", "--offline"); plan.Review == nil || plan.Review.State != "unknown" || !strings.Contains(plan.Review.Why, "offline") {
		t.Fatalf("offline review = %+v", plan.Review)
	}
	a.run("next", "--offline").ok().has("review: unknown — offline")

	a.git("remote", "set-url", "origin", a.path("../missing.git"))
	if plan := a.plan("next", "--json"); plan.Review == nil || plan.Review.State != "unknown" || !strings.Contains(plan.Review.Why, "did not answer") {
		t.Fatalf("unanswered review = %+v", plan.Review)
	}
	a.run("start", "0008").errHas("warning — whether review has room is unknown")

	// No policy on the trunk: no review line, as before.
	b, _ := twoAgents(t)
	withoutPolicy(b)
	if plan := b.plan("next", "--json"); plan.Review != nil {
		t.Fatalf("review without a policy = %+v", plan.Review)
	}
	b.run("next").ok().lacks("review:")
}

func TestInitWritesThePolicyForANewProjectOnly(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.run("init").ok().has("created    docs/POLICY.md")
	if got := p.read("docs/POLICY.md"); !strings.Contains(got, "review slots: 3\n") {
		t.Fatalf("default policy:\n%s", got)
	}
	// Re-running init on the project it created keeps the file.
	p.write("docs/POLICY.md", "review slots: 5\n")
	p.run("init").ok()
	if p.read("docs/POLICY.md") != "review slots: 5\n" {
		t.Fatal("init rewrote the policy")
	}

	// An existing project opts in by merging the file; init never adds it.
	q := newProject(t)
	q.run("init").ok()
	if err := os.Remove(q.path("docs/POLICY.md")); err != nil {
		t.Fatal(err)
	}
	q.run("init").ok().lacks("POLICY.md")
	if q.exists("docs/POLICY.md") {
		t.Fatal("init wrote a policy into an existing project")
	}
}

func TestTheDefaultPolicyIsValidAndGatesOnceMerged(t *testing.T) {
	t.Parallel()
	// twoAgents commits what kit init wrote, so the trunk carries the default policy.
	a, _ := twoAgents(t)
	if plan := a.plan("next", "--json"); plan.Review == nil || plan.Review.Slots != 3 || plan.Review.State != "room" {
		t.Fatalf("default review = %+v", plan.Review)
	}
	a.runAs(nil, "new", "Eighth").fails(2).errHas("role_refused")
}

func TestHelpPolicyDocumentsRolesTheCapAndTheForge(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.run("help", "policy").ok().has("KIT_ROLE", "worker", "lead", "unset", "review slots",
		"role_refused", "policy_invalid", "CODEOWNERS", "trunk")
	p.run("help").ok().has("kit help policy")
}

func TestAHelpFlagThatIsNotHelpCannotBypassTheGate(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	// `--help` as the value of --plan names a round; after `--` it is a reason.
	a.runAs(nil, "start", "--plan", "--help").fails(2).errHas("role_refused")
	a.runAs(nil, "drop", "0007", "--", "--help").fails(2).errHas("role_refused")
	if slices.Contains(a.branches(), "plan/help") || !strings.Contains(a.read("docs/features/0007-widget.md"), "status: Draft") {
		t.Fatal("a refused command still ran")
	}
	// Real help is still never gated.
	a.runAs(nil, "drop", "--help").ok()
	a.runAs(nil, "start", "--help").ok()
	a.runAs(nil, "harvest", "--box", "x", "--help").ok()
}

func TestThePolicyIsReadFromThePickedRemotesDefaultBranch(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	// A second remote whose HEAD names another branch must not move the lookup off
	// origin's trunk, where the policy is.
	upstream := a.path("../upstream.git")
	gitIn(t, a.path(".."), "init", "-q", "--bare", "-b", "develop", upstream)
	a.git("remote", "add", "upstream", upstream)
	a.git("push", "-q", "upstream", "HEAD:refs/heads/develop")
	a.git("fetch", "-q", "upstream")
	a.git("remote", "set-head", "upstream", "develop")
	a.runAs(nil, "new", "Eighth").fails(2).errHas("role_refused", "docs/POLICY.md on main")
}

// localProject is a project with no remote, its trunk named trunk, carrying 0007 and
// whatever kit init wrote, policy included.
func localProject(t *testing.T, trunk string) *project {
	t.Helper()
	p := setUp(t)
	p.git("checkout", "-q", "-b", trunk)
	feature(p, "0007", "widget", "A widget", "Draft", "- [ ] Build it")
	p.commitAll("the plan and policy")
	return p
}

func TestThePolicyIsNeverReadFromACheckedOutBranch(t *testing.T) {
	t.Parallel()
	// A plan or spike, in a linked worktree or in the main one, cannot delete its way out.
	for _, branch := range []string{"plan/round", "spike/try"} {
		p := localProject(t, "main")
		dir := p.path(".worktrees/" + strings.ReplaceAll(branch, "/", "-"))
		p.git("worktree", "add", "-q", "-b", branch, dir)
		w := projectAt(t, dir)
		w.git("rm", "-q", "docs/POLICY.md")
		w.commitAll("drop the policy here")
		w.runAs(nil, "new", "Eighth").fails(2).errHas("role_refused", "docs/POLICY.md on main")
	}
	p := localProject(t, "main")
	p.git("checkout", "-q", "-b", "spike/main-checkout")
	p.git("rm", "-q", "docs/POLICY.md")
	p.commitAll("drop the policy in the main worktree")
	p.runAs(nil, "new", "Eighth").fails(2).errHas("role_refused", "docs/POLICY.md on main")

	// And a spike's policy gates nobody while the trunk carries none.
	q := localProject(t, "main")
	q.git("rm", "-q", "docs/POLICY.md")
	q.commitAll("no policy on the trunk")
	q.git("checkout", "-q", "-b", "spike/policy")
	q.write("docs/POLICY.md", "review slots: 3\n")
	q.commitAll("a policy on a spike")
	q.runAs(nil, "new", "Eighth").ok()
	other := q.path(".worktrees/other")
	q.git("worktree", "add", "-q", "-b", "spike/other", other, "main")
	projectAt(t, other).runAs(nil, "new", "Ninth").ok()
}

func TestWithoutARemoteOnlyMainOrMasterCarriesThePolicy(t *testing.T) {
	t.Parallel()
	localProject(t, "master").runAs(nil, "new", "Eighth").fails(2).errHas("role_refused", "docs/POLICY.md on master")
	localProject(t, "develop").runAs(nil, "new", "Eighth").ok()
}

func TestABrokenTrunkRefKeepsTheGateShut(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	// origin/main exists and its commit is missing: never absence, so the local main
	// (which carries the policy a lead passes) is not consulted instead.
	a.write(".git/refs/remotes/origin/main", "1234567890123456789012345678901234567890\n")
	a.runAs([]string{"KIT_ROLE=lead"}, "new", "Eighth").fails(2).errHas("policy_invalid", "refs/remotes/origin/main exists but its commit cannot be read —")
}

func TestAnUnmatchedClaimBranchMakesTheReviewCapUnknown(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	a.git("push", "-q", "origin", "HEAD:refs/heads/work/0042")
	plan := a.plan("next", "--json")
	if plan.Review == nil || plan.Review.State != "unknown" || !strings.Contains(plan.Review.Why, "work/0042") {
		t.Fatalf("unmatched claim: review = %+v", plan.Review)
	}
}

func TestABrokenRefElsewhereKeepsTheGateShut(t *testing.T) {
	t.Parallel()
	a, _ := twoAgents(t)
	a.write(".git/refs/heads/zz", "1234567890123456789012345678901234567890\n")
	a.runAs(nil, "new", "Eighth").fails(2).errHas("role_refused")
}

func TestTheReviewCapCountsPublishedTipsByID(t *testing.T) {
	t.Parallel()
	// A submission whose branch renamed its doc still counts.
	a, _ := twoAgents(t)
	policyOnTrunk(a, "review slots: 1\n")
	a.run("claim", "0007").ok()
	w := a.claimWorktree("work/0007")
	w.git("mv", "docs/features/0007-widget.md", "docs/features/0007-renamed.md")
	feature(w, "0007", "renamed", "A widget", "Submitted", "- [x] Build it")
	w.commitAll("build, rename and submit")
	w.git("push", "-q", "origin", "HEAD:refs/heads/work/0007")
	if plan := a.plan("next", "--json"); plan.Review == nil || plan.Review.Awaiting != 1 || plan.Review.State != "full" {
		t.Fatalf("renamed submission: review = %+v", plan.Review)
	}

	// A local, unpushed Draft edit does not hide the published submission.
	feature(w, "0007", "renamed", "A widget", "Draft", "- [x] Build it")
	w.commitAll("back to draft, unpushed")
	if plan := w.plan("next", "--json"); plan.Review == nil || plan.Review.Awaiting != 1 || plan.Review.State != "full" {
		t.Fatalf("unpushed draft: review = %+v", plan.Review)
	}
}

func TestAnUnfetchedClaimMakesTheReviewCapUnknown(t *testing.T) {
	t.Parallel()
	a, b := twoAgents(t)
	policyOnTrunk(a, "review slots: 3\n")
	b.git("pull", "-q")
	a.run("claim", "0007").ok()
	plan := b.plan("next", "--json")
	if plan.Review == nil || plan.Review.State != "unknown" || !strings.Contains(plan.Review.Why, "not fetched") {
		t.Fatalf("unfetched claim: review = %+v", plan.Review)
	}
	b.git("fetch", "-q")
	if plan := b.plan("next", "--json"); plan.Review == nil || plan.Review.State != "room" {
		t.Fatalf("after fetch: review = %+v", plan.Review)
	}
}

func TestTheProtocolTellsAnAgentNotToChangeItsRole(t *testing.T) {
	t.Parallel()
	newProject(t).run("help", "protocol").ok().has("`KIT_ROLE` and `KIT_ACTOR` are set by whoever started you",
		"never set or change them", "One actor name is one agent", "`role_refused` or `not_owner`",
		"review is full")
}

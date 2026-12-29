package kit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The stable codes a policy refusal carries. Defined here rather than beside the other
// codes in outcome.go: they belong to the policy, and nothing else produces them.
const (
	CodePolicyInvalid = "policy_invalid" // the trunk's docs/POLICY.md is malformed or unreadable
	CodeRoleRefused   = "role_refused"   // the caller's KIT_ROLE may not run this operation
)

// RoleEnv names the variable an actor's role is read from.
const RoleEnv = "KIT_ROLE"

// The roles kit knows. A lead may do everything a worker may, and also plan.
const (
	RoleWorker = "worker"
	RoleLead   = "lead"
)

// roleTable is the one table: every role-gated operation and the role it needs. An
// operation absent from it — next, audit, init, help — is never gated.
var roleTable = map[string]string{
	"start":        RoleWorker, // start <id>: claim and build
	"claim":        RoleWorker,
	"start --work": RoleWorker,
	"harvest":      RoleWorker,
	"pause":        RoleWorker,
	"block":        RoleWorker,
	"release":      RoleWorker,
	"reopen":       RoleWorker,
	"submit":       RoleWorker,
	"finish":       RoleWorker,
	"start --plan": RoleLead,
	"new":          RoleLead,
	"drop":         RoleLead,
	"park":         RoleLead,
	"activate":     RoleLead,
}

// leadRule is the rule a worker's refusal names.
const leadRule = "planning (start --plan, new), drop, park and activate are lead work"

// Gated reports whether op is a role-gated operation.
func Gated(op string) bool {
	_, ok := roleTable[op]
	return ok
}

// PolicyPath is where the approved policy lives. Only the trunk's copy is read.
const PolicyPath = "docs/POLICY.md"

// DefaultReviewSlots is the review cap of a policy that does not set one.
const DefaultReviewSlots = 3

// Policy is the human-approved docs/POLICY.md, as read from the trunk.
type Policy struct {
	ReviewSlots int
	Trunk       string // the branch it was read from
}

// slotsRe is a positive decimal count: no sign, no leading zero, no unit.
var slotsRe = regexp.MustCompile(`^[1-9][0-9]{0,5}$`)

// ParsePolicy reads the strict policy format: one `key: value` line per setting, blank
// lines and `#` headings ignored, and `review slots` the only key. Anything else is an
// error, because a policy kit half-understands is one it would enforce wrongly.
func ParsePolicy(text string) (*Policy, error) {
	policy := &Policy{ReviewSlots: DefaultReviewSlots}
	seen := map[string]bool{}
	for i, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch {
		case !ok:
			return nil, fmt.Errorf("line %d is not `key: value`", i+1)
		case seen[key]:
			return nil, fmt.Errorf("line %d repeats %q", i+1, key)
		case key != "review slots":
			return nil, fmt.Errorf("line %d has unknown key %q; the only key is `review slots`", i+1, key)
		case !slotsRe.MatchString(value):
			return nil, fmt.Errorf("line %d: review slots must be a whole number from 1 to 999999, not %q", i+1, value)
		}
		seen[key] = true
		policy.ReviewSlots, _ = strconv.Atoi(value)
	}
	return policy, nil
}

// policyRev is the trunk revision the policy is read from, and the trunk's name: the
// chosen remote's default branch as this clone last fetched it, else local main, else
// master. Never a checked-out branch, so an agent on a plan, spike or claim branch cannot
// widen its own rights by editing the file. No trunk found is no policy. Each ref is
// probed on its own, so one broken ref elsewhere cannot hide the trunk, and a probe git
// cannot answer is an error that keeps the gate shut. No network: a gate adds no round
// trip.
func (r *Repo) policyRev() (rev, name string, err error) {
	if _, ok, err := r.probe("rev-parse", "--git-dir"); err != nil || !ok {
		return "", "", nil // not a repository: nothing can be on a trunk
	}
	if remote, perr := pickRemote(r); perr == nil && remote != "" {
		candidates := []string{"main", "master"}
		target, ok, err := r.probe("symbolic-ref", "--quiet", "refs/remotes/"+remote+"/HEAD")
		if err != nil {
			return "", "", err
		}
		if branch, found := strings.CutPrefix(target, "refs/remotes/"+remote+"/"); ok && found && safeRef(branch) {
			candidates = []string{branch}
		}
		for _, branch := range candidates {
			ref := "refs/remotes/" + remote + "/" + branch
			if found, err := r.policyRef(ref); err != nil || found {
				return ref, branch, err
			}
		}
	}
	// With no remote-tracking trunk, only the conventional names: the branch checked out
	// anywhere may be a plan or spike, and its copy must not decide for anyone.
	for _, branch := range []string{"main", "master"} {
		ref := "refs/heads/" + branch
		if found, err := r.policyRef(ref); err != nil || found {
			return ref, branch, err
		}
	}
	return "", "", nil
}

// policyRef reports whether a trunk candidate exists. A ref that exists and whose commit
// cannot be read is an error, never absence, so a broken trunk keeps the gate shut rather
// than falling through to another candidate.
func (r *Repo) policyRef(ref string) (bool, error) {
	out, ok, err := r.probe("for-each-ref", "--format=%(refname)", ref)
	if err != nil || !ok {
		return false, fmt.Errorf("cannot list %s: %v", ref, err)
	}
	if !slices.Contains(strings.Split(out, "\n"), ref) {
		return false, nil
	}
	if _, ok, err := r.probe("rev-parse", "--verify", "--quiet", ref+"^{commit}"); err != nil {
		return false, fmt.Errorf("%s exists but its commit cannot be read (%v)", ref, err)
	} else if !ok {
		return false, fmt.Errorf("%s exists but its commit cannot be read", ref)
	}
	return true, nil
}

// probe runs a git query whose exit status 1 means absent: ok is false then, and err is
// set only when git failed some other way.
func (r *Repo) probe(args ...string) (out string, ok bool, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	cmd := gitCommand(ctx, r.Root, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	var exit *exec.ExitError
	switch {
	case runErr == nil:
		return strings.TrimSpace(stdout.String()), true, nil
	case errors.As(runErr, &exit) && exit.ExitCode() == 1:
		return "", false, nil
	}
	detail := strings.TrimSpace(stderr.String())
	if detail == "" {
		detail = runErr.Error()
	}
	return "", false, fmt.Errorf("git %s: %s", args[0], detail)
}

// TrunkPolicy is the policy on the trunk: nil and no error when the trunk carries none,
// which is today's behaviour, and a policy_invalid error when its copy is malformed or
// cannot be read.
func (r *Repo) TrunkPolicy() (*Policy, error) {
	rev, trunk, err := r.policyRev()
	where := PolicyPath + " on " + trunk
	invalid := func(why string) error {
		return coded(CodePolicyInvalid, fmt.Errorf("%s is invalid: %s — kit refuses role-gated writes until a human repairs it through a reviewed merge", where, why))
	}
	if err != nil {
		where = PolicyPath + " on the trunk"
		return nil, invalid("cannot resolve the trunk: " + err.Error())
	}
	if rev == "" {
		return nil, nil
	}
	listing, err := r.gitRun("ls-tree", "-z", rev, "--", PolicyPath)
	if err != nil {
		return nil, invalid("cannot read the trunk: " + err.Error())
	}
	entry := strings.TrimRight(listing, "\x00")
	if entry == "" {
		return nil, nil
	}
	meta, _, _ := strings.Cut(entry, "\t")
	fields := strings.Fields(meta)
	if len(fields) != 3 || fields[1] != "blob" || fields[0] == "120000" {
		return nil, invalid("it is not a regular file")
	}
	content, err := r.gitRun("cat-file", "blob", fields[2])
	if err != nil {
		return nil, invalid("cannot read it: " + err.Error())
	}
	policy, err := ParsePolicy(content)
	if err != nil {
		return nil, invalid(err.Error())
	}
	policy.Trunk = trunk
	return policy, nil
}

// Authorize decides whether role may run op. op names the operation as the caller typed
// it, such as "new" or "start --plan". With no policy on the trunk there is no gate and
// the role is not read; with one, an unset role is a worker, so a forgotten variable
// never grants more.
func Authorize(r *Repo, op, role string) error {
	need, ok := roleTable[op]
	if !ok {
		return nil
	}
	policy, err := r.TrunkPolicy()
	if err != nil || policy == nil {
		return err
	}
	where := PolicyPath + " on " + policy.Trunk
	unset := ""
	if role == "" {
		role, unset = RoleWorker, "; "+RoleEnv+" is unset, so this actor is a worker"
	}
	switch {
	case role != RoleWorker && role != RoleLead:
		return coded(CodeRoleRefused, fmt.Errorf("%s=%q is not a role; %s defines worker and lead", RoleEnv, role, where))
	case need == RoleLead && role != RoleLead:
		return coded(CodeRoleRefused, fmt.Errorf("role %s may not run kit %s: under %s, %s%s. Do not change %s: ask whoever started you, or kit block the question", role, op, where, leadRule, unset, RoleEnv))
	}
	return nil
}

// The states of the review queue against the policy's review slots.
const (
	ReviewRoom    = "room"
	ReviewFull    = "full"
	ReviewUnknown = "unknown"
)

// ReviewCap is the review queue measured against the policy's review slots. It is advice:
// kit refuses nothing over it, and the orchestrator opening pull requests admits them.
type ReviewCap struct {
	Slots    int    `json:"slots,omitempty"`
	Awaiting int    `json:"awaiting"`
	State    string `json:"state"`         // room, full or unknown
	Why      string `json:"why,omitempty"` // what could not be read, when unknown
}

// Advice is what a full or unknown queue tells an agent about to start work, and "" when
// review has room.
func (c *ReviewCap) Advice() string {
	switch c.State {
	case ReviewFull:
		what := fmt.Sprintf("%d submissions await", c.Awaiting)
		if c.Awaiting == 1 {
			what = "1 submission awaits"
		}
		return fmt.Sprintf("review is full: %s review against %d review slots in %s", what, c.Slots, PolicyPath)
	case ReviewUnknown:
		return "whether review has room is unknown: " + c.Why
	}
	return ""
}

// reviewCap measures awaiting submissions against the trunk's policy, and is nil when the
// trunk carries no policy. A queue that could not be read is unknown, never room.
func reviewCap(r *Repo) *ReviewCap {
	policy, err := r.TrunkPolicy()
	if policy == nil && err == nil {
		return nil
	}
	c := &ReviewCap{State: ReviewRoom}
	if policy != nil {
		c.Slots = policy.ReviewSlots
	}
	_, answered := r.remoteHeads()
	switch {
	case err != nil:
		c.State, c.Why = ReviewUnknown, err.Error()
	case r.Offline && len(r.remotes()) > 0:
		c.State, c.Why = ReviewUnknown, "offline, so the submissions awaiting review were not read"
	case !answered && len(r.remotes()) > 0:
		c.State, c.Why = ReviewUnknown, "the remote did not answer, so the submissions awaiting review are unknown"
	default:
		if c.Awaiting, c.Why = r.publishedReviews(); c.Why != "" {
			c.State = ReviewUnknown
		} else if c.Awaiting >= c.Slots {
			c.State = ReviewFull
		}
	}
	return c
}

// publishedReviews counts the submissions awaiting review for the cap: every remote
// branch citing an unintegrated feature, read at its published tip, whose copy of the
// doc — found by id, since a claim may rename it — says Submitted and which the trunk
// does not reach. Local work never enters it. why names what could not be read, and the
// count is then not to be trusted; an unfetched trunk only over-counts, which is safe.
// With no remote, local state is the whole truth and the board's answer stands.
func (r *Repo) publishedReviews() (count int, why string) {
	if len(r.remotes()) == 0 {
		return len(r.AwaitingReview()), ""
	}
	remote, err := pickRemote(r)
	if err != nil {
		return 0, err.Error()
	}
	heads, _ := r.remoteHeads()
	trunk := r.integrationRef()
	features := r.reviewFeatures(heads)
	// Every advertised claim must belong to a feature the count can read; one it cannot
	// match may be a submission, so the queue is unknown rather than short.
	for _, name := range heads {
		if r.isTrunk(name) || idListRe.FindString(name) == "" {
			continue
		}
		if !slices.ContainsFunc(features, func(f *Feature) bool { return f.ID != "" && mentionsAny(name, claimIDs(f)) }) {
			return 0, name + " cites no feature this checkout can read, so whether it awaits review is unknown — run git fetch"
		}
	}
	for _, f := range features {
		if f.ID == "" || IsSubmitted(r.integratedStatuses()[f.Rel]) {
			continue
		}
		for _, name := range heads {
			if r.isTrunk(name) || !mentionsAny(name, claimIDs(f)) {
				continue
			}
			tip, ok := r.remoteTip(remote, name)
			if !ok {
				continue
			}
			if r.commitDate(tip).IsZero() {
				return 0, name + " is not fetched, so whether it awaits review is unknown — run git fetch"
			}
			doc, ok := r.tipDoc(tip, f)
			if !ok {
				return 0, name + " carries no single doc for " + f.ID + ", so whether it awaits review is unknown"
			}
			raw, err := r.gitRun("show", tip+":"+doc)
			if err != nil {
				return 0, "cannot read " + doc + " on " + name + ": " + err.Error()
			}
			fields, _ := ParseFrontmatter(Normalise(raw))
			if IsSubmitted(fields["status"]) && (trunk == "" || !r.reaches(tip, trunk)) {
				count++
				break
			}
		}
	}
	return count, ""
}

// ReviewState is the review queue against the trunk's policy, for a command about to
// start work; nil when the trunk carries no policy.
func ReviewState(r *Repo) *ReviewCap {
	return reviewCap(r)
}

// ReviewFull reports whether the policy's review slots are all taken.
func (p Plan) ReviewFull() bool { return p.Review != nil && p.Review.State == ReviewFull }

// adviseReview records the review queue on the board and, where the board would have the
// reader start new work, says wait instead while review is full, or says that whether it
// has room is unknown. Work already claimed is never told to stop.
func (p *Plan) adviseReview(r *Repo) {
	p.Review = reviewCap(r)
	if p.Review == nil || p.Action == nil || p.Action.Kind != "start" {
		return
	}
	switch p.Review.State {
	case ReviewFull:
		p.Guidance = p.Review.Advice() + ". Wait instead of starting work: hand the pull requests listed above to the human reviewer, then run kit next again after one merges."
		p.Action.Kind, p.Action.Command, p.Action.Instruction = "wait", nil, p.Guidance
	case ReviewUnknown:
		p.Guidance = p.Review.Advice() + ". " + p.Guidance
		p.Action.Instruction = p.Review.Advice() + ". " + p.Action.Instruction
	}
}

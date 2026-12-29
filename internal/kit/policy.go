package kit

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// The stable codes a policy refusal carries. Defined here rather than beside the other
// codes in outcome.go: they belong to the policy, and nothing else produces them.
const (
	CodePolicyInvalid = "policy_invalid" // the trunk's docs/POLICY.md is malformed or unreadable
)

// PolicyPath is where the approved policy lives. Only the trunk's copy is read.
const PolicyPath = "docs/POLICY.md"

// DefaultReviewSlots is the review cap of a policy that does not set one.
const DefaultReviewSlots = 3

// Policy is the human-approved docs/POLICY.md, as read from the trunk.
type Policy struct {
	ReviewSlots int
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
			return nil, fmt.Errorf("line %d: review slots must be a whole number of at least 1, not %q", i+1, value)
		}
		seen[key] = true
		policy.ReviewSlots, _ = strconv.Atoi(value)
	}
	return policy, nil
}

// policyRev is the trunk revision the policy is read from: the published trunk this clone
// last fetched, else the local trunk. Never HEAD or a branch's working copy, so an agent
// cannot widen its own rights by editing the file. No network: a gate must not add a
// round trip or fail a command the remote cannot answer for.
func (r *Repo) policyRev() string {
	trunk := r.Trunk()
	if trunk == "" {
		return ""
	}
	if remote, err := pickRemote(r); err == nil && remote != "" && r.hasRef("refs/remotes/"+remote+"/"+trunk) {
		return "refs/remotes/" + remote + "/" + trunk
	}
	if r.hasRef("refs/heads/" + trunk) {
		return "refs/heads/" + trunk
	}
	return ""
}

// TrunkPolicy is the policy on the trunk: nil and no error when the trunk carries none,
// which is today's behaviour, and a policy_invalid error when its copy is malformed or
// cannot be read.
func (r *Repo) TrunkPolicy() (*Policy, error) {
	rev := r.policyRev()
	if rev == "" {
		return nil, nil
	}
	where := PolicyPath + " on " + r.Trunk()
	invalid := func(why string) error {
		return coded(CodePolicyInvalid, fmt.Errorf("%s is invalid: %s — kit refuses role-gated writes until a human repairs it through a reviewed merge", where, why))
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
	return policy, nil
}

// Authorize decides whether a role-gated operation may run. With no policy on the trunk
// there is no gate. op names the operation as the caller typed it, such as "new" or
// "start --plan"; an empty op is not gated.
func Authorize(r *Repo, op string) error {
	if op == "" {
		return nil
	}
	_, err := r.TrunkPolicy()
	return err
}

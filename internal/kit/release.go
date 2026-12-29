package kit

import (
	"fmt"
	"strings"
)

// Released is a claim that was let go.
type Released struct {
	Branch string
	Remote string // the remote the claim was deleted from, "" when the claim was local only
	Kept   string // where the local branch still is, when deleting it could not run
}

// Release surrenders a claim. Without discard, every unmerged commit and every
// uncommitted file is work to preserve. The remote deletion leases its observed tip.
func Release(r *Repo, id string, discard bool) (*Released, error) {
	target, err := r.WriteTarget(id)
	if err != nil {
		return nil, err
	}

	claims := r.Claims(id)
	switch {
	case len(claims) == 0:
		return nil, fmt.Errorf("nothing claims %s, so there is no claim to release", target.Name())
	// Two branches citing one id is `split-claim`, and choosing between them here would
	// delete one agent's work to tidy up after another's.
	case len(claims) > 1:
		return nil, fmt.Errorf("%s is claimed by %s, and this cannot tell which is the "+
			"claim\nsettle that first — kit audit reports it as split-claim",
			target.Name(), strings.Join(claims, " and "))
	}
	branch := claims[0]

	// Releasing somebody else's claim frees a feature a live agent is holding, and the
	// board then hands it to a second one. `Submit` has asked this question since 0023 and
	// `Release` did not, which let a losing claimant take the winner's branch by following
	// the line `claim` printed.
	//
	// The test is a local head, not `Mine`. `Mine` asks whether HEAD is the claim branch,
	// which is right for `submit` — submitting happens in the worktree doing the work — and
	// wrong here: `claim` tells you to make that worktree, so between claiming and moving
	// there you would be unable to release what you had just taken. A local ref means this
	// clone created the branch, which is the same answer for every worktree sharing it and
	// a different one for the agent that only ever saw the claim over the wire.
	//
	// Explicit disposal still requires a branch owned by this clone.
	if !r.hasRef("refs/heads/"+branch) || (branch == target.ClaimBranch() && r.attempt(id) == "") {
		return nil, fmt.Errorf("%s is claimed by %s, a branch this clone never created\n"+
			"releasing it frees a feature another agent may be working on — leave it "+
			"alone and ask its owner to release it", target.Name(), branch)
	}
	if err := r.refuseNotOwner(target, branch, "release"); err != nil {
		return nil, err
	}

	remote, err := pickRemote(r)
	if err != nil {
		return nil, err
	}

	if branch == target.ClaimBranch() && remote != "" && !r.hasRef(confirmedRef(id)) {
		if _, ok := r.remoteHeads(); !ok {
			return nil, fmt.Errorf("remote state is unreadable — retry release when it is reachable")
		}
		if tip, ok := r.remoteTip(remote, branch); ok {
			attempt := r.attempt(id)
			if tip != attempt && !r.reaches(attempt, tip) {
				return nil, fmt.Errorf("%s does not carry this clone's claim receipt — run git fetch and reconcile with kit claim %s before releasing", branch, id)
			}
		}
	}

	// Whether a branch carries work cannot be read from its name, and "no work" is the
	// answer that deletes it — so a branch this checkout cannot resolve stops here rather
	// than being released out of ignorance.
	rev := strings.TrimSpace(r.git("rev-parse", "--verify", "refs/heads/"+branch+"^{commit}"))
	if rev == "" {
		return nil, fmt.Errorf("%s is a branch this checkout cannot resolve, so whether it "+
			"carries work cannot be read\nrun git fetch, then release", branch)
	}
	// The ref this deletes lives on the remote, and every copy of it here is a cache: a
	// local head records the last push and `refs/remotes/*` the last fetch. A checkout
	// left behind reads "carries no work" for a branch another checkout has pushed
	// commits to, which is how a release at exit 0 made reviewed work unreachable.
	//
	// Containment rather than equality, because being ahead of the remote is the ordinary
	// state of an agent that has committed and not pushed. Once the remote's tip is an
	// ancestor of what is asked, asking the local copy answers for the remote's commits
	// too. Anything else — behind, diverged, or an object this clone has never had — is
	// unreadable, and unreadable must not be the permissive answer in a command that
	// deletes.
	if !discard && remote != "" {
		if tip, ok := r.remoteTip(remote, branch); ok && !r.reaches(tip, rev) {
			return nil, fmt.Errorf("%s/%s is not the copy of %s this checkout has, so what "+
				"the remote carries cannot be read — and it is the remote's branch this "+
				"deletes\nrun git fetch, then release", remote, branch, branch)
		}
	}
	// The same reasoning one level up: with no trunk to diff against, `BranchBuildsOn`
	// answers "carries no work" for a branch full of commits. Silence must not be the
	// permissive answer in the one command that destroys.
	if !discard && r.trunkRef() == "" {
		return nil, fmt.Errorf("no default branch resolves here, so whether %s carries work "+
			"cannot be read\nname it: git remote set-head origin --auto\nor if those commits "+
			"are worth nothing: kit release %s --discard", branch, id)
	}
	work := false
	if !discard {
		unmerged, err := r.gitRun("rev-list", r.trunkRef()+".."+rev)
		if err != nil {
			return nil, err
		}
		for _, commit := range strings.Fields(unmerged) {
			if !r.claimOnly(id, commit) {
				work = true
				break
			}
		}
	}
	// A squash merge leaves every commit "unmerged" by ancestry. A feature Submitted on the
	// trunk whose branch content the trunk carried at some point is integrated, and
	// releasing its claim deletes nothing that was not merged.
	if work && IsSubmitted(r.integratedStatuses()[target.Rel]) && r.integratedAt(rev, target.Rel) {
		work = false
	}
	if path := r.worktreeFor(branch); path != "" {
		checkout := &Repo{Root: path}
		dirty, err := checkout.DirtyFiles()
		if err != nil {
			return nil, err
		}
		if len(dirty) > 0 {
			return nil, fmt.Errorf("%s has uncommitted work in %s — commit or preserve it before releasing", branch, path)
		}
	}
	if work {
		return nil, fmt.Errorf("%s carries work that is not on %s, and releasing deletes "+
			"it\nthat is a pause rather than an abandon: push the branch, open the pull "+
			"request unfinished, and say why there\nif those commits are worth nothing: "+
			"kit release %s --discard", branch, orTrunk(r.Trunk()), id)
	}

	res := &Released{Branch: branch}
	if remote != "" {
		_, ok := r.remoteHeads()
		if !ok {
			return nil, fmt.Errorf("%s did not answer, and the branch there is the claim "+
				"— release again when it does", remote)
		}
		if tip, exists := r.remoteTip(remote, branch); exists {
			ref := "refs/heads/" + branch
			if _, err := r.gitRun("push", "--force-with-lease="+ref+":"+tip,
				remote, ":"+ref); err != nil {
				return nil, err
			}
			res.Remote = remote
		}
	}

	// `claim` creates the worktree, so removing it is the other half of that and not a
	// courtesy: without this every release would find the branch checked out and could
	// never delete it. Only the one the kit made at the path it chooses — a worktree an
	// operator put somewhere else is theirs, and is reported below rather than removed.
	if own := r.WorktreePath(branch); own != r.Root && r.worktreeBranch(own) == branch {
		if _, err := r.gitRun("worktree", "remove", own); err != nil {
			res.Kept = own
		}
	}

	// Preserve custom checkouts in place, but detach their clean snapshot so they no
	// longer hold the released claim. Never force a checkout with valuable changes.
	if path := r.worktreeFor(branch); path != "" && res.Kept == "" {
		checkout := &Repo{Root: path}
		if _, err := checkout.gitRun("switch", "--detach", rev); err != nil {
			res.Kept = path
		}
	}

	// The local branch is a copy, and by here the claim itself is already released, so
	// failing to delete it must not fail the command. It fails when the worktree above
	// could not go: an agent releasing from the checkout it was working in.
	if res.Kept == "" && r.hasRef("refs/heads/"+branch) {
		if _, err := r.gitRun("update-ref", "-d", "refs/heads/"+branch, rev); err != nil {
			if res.Kept = r.worktreeFor(branch); res.Kept == "" {
				res.Kept = err.Error()
			}
		}
	}
	if res.Kept == "" {
		if confirmed := strings.TrimSpace(r.git("rev-parse", "--verify", "--quiet", confirmedRef(id))); confirmed != "" {
			if _, err := r.gitRun("update-ref", "-d", confirmedRef(id), confirmed); err != nil {
				res.Kept = err.Error()
			}
		}
		if attempt := r.attempt(id); attempt != "" {
			if _, err := r.gitRun("update-ref", "-d", attemptRef(id), attempt); err != nil {
				res.Kept = err.Error()
			}
		}
	}
	return res, nil
}

// worktreeFor is the checkout holding a branch, empty when no worktree has it.
func (r *Repo) worktreeFor(branch string) string {
	path := ""
	for _, line := range strings.Split(r.git("worktree", "list", "--porcelain"), "\n") {
		line = strings.TrimSpace(line)
		if rest, found := strings.CutPrefix(line, "worktree "); found {
			path = rest
		}
		if rest, found := strings.CutPrefix(line, "branch "); found &&
			strings.TrimPrefix(rest, "refs/heads/") == branch {
			return path
		}
	}
	return ""
}

// integratedAt reports whether some trunk commit touching the feature's doc carried every
// file the branch changed exactly as the branch's tip has it: how a squash merge looks.
// Later trunk edits to those files do not matter, because the check is per commit.
func (r *Repo) integratedAt(rev, docRel string) bool {
	trunk := r.trunkRef()
	if trunk == "" {
		return false
	}
	base := strings.TrimSpace(r.git("merge-base", trunk, rev))
	if base == "" {
		return false
	}
	changed, err := r.gitRun("diff", "--name-only", "-z", base, rev)
	if err != nil {
		return false
	}
	paths := gitPaths(changed)
	if len(paths) == 0 {
		return true
	}
	candidates, err := r.gitRun("log", "--first-parent", "--format=%H", base+".."+trunk, "--", docRel)
	if err != nil {
		return false
	}
	for _, commit := range strings.Fields(candidates) {
		if _, err := r.gitRun(append([]string{"diff", "--quiet", commit, rev, "--"}, paths...)...); err == nil {
			return true
		}
	}
	return false
}

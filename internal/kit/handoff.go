package kit

import (
	"fmt"
	"strings"
)

// integrationRef uses the advertised default branch online. An unavailable remote
// cannot be replaced with a stale local trunk when deciding what has merged.
func (r *Repo) integrationRef() string {
	remote, err := pickRemote(r)
	if err != nil {
		return ""
	}
	if remote != "" && !r.Offline {
		if tip, ok := r.remoteTip(remote, r.Trunk()); ok {
			return tip
		}
		if _, ok := r.remoteHeads(); !ok {
			return ""
		}
		// A new remote may have no trunk yet; local review remains possible.
		if len(r.heads) != 0 {
			return ""
		}
	}
	return r.trunkRef()
}

func (r *Repo) integratedStatuses() map[string]string {
	if !r.integratedAsked {
		r.integratedAsked = true
		if ref := r.integrationRef(); ref != "" {
			r.integratedDocs = r.statusesOn(ref)
		}
	}
	return r.integratedDocs
}

// foundationProblem is shared by the board and claim. It does not pull a shared
// checkout or merge into somebody else's working tree.
func (r *Repo) foundationProblem() string {
	if !r.foundationAsked {
		r.foundationAsked = true
		r.foundationIssue = r.readFoundationProblem()
	}
	return r.foundationIssue
}

func (r *Repo) readFoundationProblem() string {
	if r.Offline && len(r.remotes()) > 0 {
		return "remote ownership and foundation are unknown while offline — reconnect, fetch, then kit next before claiming"
	}
	if !r.HasHistory() {
		return ""
	}
	ref := r.integrationRef()
	if ref == "" {
		return "cannot read the published trunk — run git fetch, then kit next"
	}
	if branch := r.HeadBranch(); branch != "" && !r.isTrunk(branch) {
		r.checkoutPlaced = true
		return "this checkout is on " + branch + ", not the trunk — run kit start from an updated trunk checkout"
	}
	return r.trunkLagProblem(ref)
}

// trunkLagProblem says how a trunk checkout differs from the published trunk, with
// counts, because the fix depends on the direction: behind is a pull, ahead is work
// sitting on the trunk branch that has to move to a branch of its own first.
func (r *Repo) trunkLagProblem(ref string) string {
	published := r.Trunk()
	if remote, err := pickRemote(r); err == nil && remote != "" && !r.Offline {
		published = remote + "/" + published
	}
	out, err := r.gitRun("rev-list", "--left-right", "--count", ref+"...HEAD")
	counts := strings.Fields(out)
	r.checkoutPlaced = true
	if err != nil || len(counts) != 2 {
		r.trunkLagged = true
		return published + " has commits this clone has not fetched — run git fetch, then git pull --ff-only, then kit next"
	}
	behind, ahead := counts[0], counts[1]
	r.trunkLagged = behind != "0" || ahead != "0"
	switch {
	case ahead != "0":
		return fmt.Sprintf("this checkout has %s %s does not (and is %s behind) — move them to a branch of their own, then update this checkout from %s", commitCount(ahead), published, behind, published)
	case behind != "0":
		r.trunkBehindOnly = true
		return fmt.Sprintf("checkout is %s behind %s — run git pull --ff-only, then kit next", commitCount(behind), published)
	}
	return ""
}

func commitCount(n string) string {
	if n == "1" {
		return "1 commit"
	}
	return n + " commits"
}

func (r *Repo) checkoutHandoff(id string) string {
	f := r.FeatureByID(id)
	if f == nil || !IsSubmitted(f.Status) {
		return ""
	}
	if r.Offline && len(r.remotes()) > 0 {
		return id + " has a local submission; remote submission and integration state are unknown while offline. Reconnect, run git fetch, then kit next before deciding what to push or claim."
	}
	if IsSubmitted(r.integratedStatuses()[f.Rel]) {
		return id + " is integrated. Return to a trunk checkout, run git pull --ff-only, then kit next. Leave this branch intact if it carries additional work."
	}
	if r.integratedStatuses() == nil && len(r.remotes()) > 0 {
		return "integration state is unreadable. Run git fetch, then kit next before deciding whether this submission has merged."
	}
	if files, err := r.DirtyFiles(); err != nil {
		return err.Error()
	} else if len(files) > 0 {
		return id + " has changes after submission. Run kit reopen " + id + " \"<why>\", record the review tasks, and repeat validation before resubmitting."
	}
	remote, err := pickRemote(r)
	if err != nil {
		return err.Error()
	}
	if remote == "" {
		return id + " is ready for local review. No remote is configured; keep the work on this branch and hand it to the reviewer."
	}
	tip, _ := r.remoteTip(remote, r.HeadBranch())
	head := strings.TrimSpace(r.git("rev-parse", "HEAD"))
	if tip != head {
		return id + " has local changes to submit. Run kit finish -- <gate argv>, then open or update its pull request."
	}
	return id + " is awaiting review. For requested changes, run kit reopen " + id + " \"<why>\", revise tasks, implement, and run kit finish -- <gate argv> again. After handoff, return to an updated trunk checkout and run kit next to continue independent approved work; this review does not stop the session. After the human merges, update trunk again."
}

// checkpointClaim is a claim whose ticked work merged while its doc stayed Draft: a
// checkpoint, after which the claim carries on. A fresh claim receipt has ticked nothing,
// so it is never mistaken for one.
func (r *Repo) checkpointClaim(f *Feature) string {
	open, total := f.TaskCount()
	if f.Status != StatusDraft || open == total {
		return ""
	}
	ref := r.integrationRef()
	if ref == "" {
		return ""
	}
	for _, branch := range r.Claims(f.ID) {
		if rev := r.claimRev(branch); rev != "" && r.reaches(rev, ref) {
			if open, total, ok := r.TasksOn(rev, f.Rel); ok && open < total {
				return branch
			}
		}
	}
	return ""
}

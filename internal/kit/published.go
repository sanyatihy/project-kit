package kit

import (
	"path"
	"strings"
	"time"
)

// Published is a claim's progress as its remote tip records it: what every machine reads,
// unlike `done`, `total` and `moved`, which may use this clone's committed local work.
// All three come from one commit, so the counts are a fraction that existed.
type Published struct {
	Done  int        `json:"done"`
	Total int        `json:"total"`
	Moved *time.Time `json:"moved,omitempty"`
}

// Why a claim's published progress could not be read.
const (
	PublishedOffline     = "offline"     // --offline, or no remote to read
	PublishedUnreachable = "unreachable" // the remote was asked and did not answer
	PublishedUnfetched   = "unfetched"   // the remote advertises a tip this clone lacks
	PublishedUnpublished = "unpublished" // the remote answered and carries no such branch
)

// published reads a claim branch's progress at the tip the remote advertises, or names
// why it cannot. It adds no fetch: the tip comes from the board's one ls-remote, and an
// object this clone has not fetched is reported as such rather than guessed.
func (r *Repo) published(branch string, f *Feature) (*Published, string) {
	tip, why := r.publishedTip(branch)
	if why != "" {
		return nil, why
	}
	when := r.commitDate(tip)
	if when.IsZero() {
		return nil, PublishedUnfetched
	}
	doc, ok := r.tipDoc(tip, f)
	if !ok {
		return nil, PublishedUnfetched
	}
	open, total, ok := r.TasksOn(tip, doc)
	if !ok {
		return nil, PublishedUnfetched
	}
	return &Published{Done: total - open, Total: total, Moved: &when}, ""
}

// tipDoc finds the feature's doc on a tip by id, since the claim may have renamed it.
// False unless exactly one doc there carries the id.
func (r *Repo) tipDoc(tip string, f *Feature) (string, bool) {
	if f.ID == "" {
		return "", false
	}
	dir := path.Dir(f.Rel)
	var found []string
	for _, p := range gitPaths(r.git("ls-tree", "-z", "--name-only", tip, "--", dir+"/")) {
		if name := path.Base(p); strings.HasPrefix(name, f.ID+"-") && strings.HasSuffix(name, ".md") {
			found = append(found, p)
		}
	}
	if len(found) != 1 {
		return "", false
	}
	return found[0], true
}

// publishedTip is the tip advertised by the remote claims and pushes use, so a stale
// second remote cannot stand in for it. Several remotes and no origin name none, which
// is reported as unreachable: no remote can be trusted to answer.
func (r *Repo) publishedTip(branch string) (string, string) {
	if r.Offline || len(r.remotes()) == 0 {
		return "", PublishedOffline
	}
	remote, err := pickRemote(r)
	if err != nil {
		return "", PublishedUnreachable
	}
	if _, ok := r.remoteHeads(); !ok {
		return "", PublishedUnreachable
	}
	if tip, ok := r.remoteTip(remote, branch); ok {
		return tip, ""
	}
	return "", PublishedUnpublished
}

// unpushedHint names the push a holder owes: its Draft claim is strictly ahead of the
// remote tip. Not an audit finding, since being ahead between commit and push is healthy,
// and quiet once the claim was ever submitted, reopened or not: the heartbeat ends there. Anything unreadable is quiet.
func (r *Repo) unpushedHint(plan Plan) string {
	for _, group := range [][]Item{plan.Yours, plan.Blocked} {
		for _, item := range group {
			if !item.Mine || item.Status != StatusDraft || r.everSubmitted(item.ID) {
				continue
			}
			tip, why := r.publishedTip(item.Branch)
			if why != "" {
				return ""
			}
			head := strings.TrimSpace(r.git("rev-parse", "--verify", "--quiet", "refs/heads/"+item.Branch))
			if head == "" || head == tip || !r.reaches(tip, head) {
				return ""
			}
			// The exact refspec: a bare push follows push.default and remote.*.push, which
			// can send a claim branch to the trunk.
			remote, err := pickRemote(r)
			if err != nil || remote == "" {
				return ""
			}
			return item.ID + " has commits its remote branch lacks: run git push " + remote +
				" HEAD:refs/heads/" + item.Branch + ", so every other machine reads its progress."
		}
	}
	return ""
}

// everSubmitted reports whether this checkout's history carries a Submit commit for the
// feature. A reopen restores Draft without removing it, so status alone cannot say
// whether a revision is still before its first review. Subjects are compared here, not
// with --grep, whose meaning user config such as grep.patternType changes. History that
// cannot be read answers true, which suppresses publication.
func (r *Repo) everSubmitted(id string) bool {
	out, err := r.gitRun("log", "--format=%s", "HEAD")
	if err != nil {
		return true
	}
	for _, subject := range strings.Split(out, "\n") {
		if strings.TrimSpace(subject) == "Submit "+id {
			return true
		}
	}
	return false
}

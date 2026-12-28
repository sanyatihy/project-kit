package kit

import "time"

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
func (r *Repo) published(branch, rel string) (*Published, string) {
	tip, why := r.publishedTip(branch)
	if why != "" {
		return nil, why
	}
	when := r.commitDate(tip)
	if when.IsZero() {
		return nil, PublishedUnfetched
	}
	// A tip without the doc carries no boxes for it, which is what it published.
	open, total, _ := r.TasksOn(tip, rel)
	return &Published{Done: total - open, Total: total, Moved: &when}, ""
}

// publishedTip is the first remote's advertised tip for a branch, the order claimRev uses.
func (r *Repo) publishedTip(branch string) (string, string) {
	if r.Offline || len(r.remotes()) == 0 {
		return "", PublishedOffline
	}
	if _, ok := r.remoteHeads(); !ok {
		return "", PublishedUnreachable
	}
	for _, remote := range r.remotes() {
		if tip, ok := r.remoteTip(remote, branch); ok {
			return tip, ""
		}
	}
	return "", PublishedUnpublished
}

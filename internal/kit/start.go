package kit

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Intent is what a start recorded: the mode, the operator's outcome and the commit the work
// began from. It lives in the branch's git config, so it costs the branch no commit.
type Intent struct {
	Mode    string `json:"mode"`
	Outcome string `json:"outcome"`
	Base    string `json:"base"`
}

const intentPrefix = "Kit-Intent: "

// Started names the isolated branch and the directory the agent must use.
type Started struct{ Branch, Checkout string }

// Start prepares a planning or direct-work branch. Approved features use ClaimFeature.
func Start(r *Repo, mode, outcome string) (*Started, error) {
	outcome = strings.TrimSpace(outcome)
	if (mode != "plan" && mode != "work") || outcome == "" || !SingleLine(outcome) {
		return nil, fmt.Errorf("choose --plan <round> or --work <outcome>, with a nonempty single-line intent")
	}
	slug := Slug(outcome)
	if slug == "" || idListRe.MatchString(slug) {
		return nil, fmt.Errorf("the planning round or direct outcome must have a usable name without a feature id (four or more digits); use kit start <id> for planned work")
	}
	prefix := "plan/"
	if mode == "work" {
		prefix = "spike/"
	}
	branch := prefix + slug
	if r.HeadBranch() == branch {
		if intent, err := r.WorkIntent(); err == nil && intent != nil && intent.Mode == mode && intent.Outcome == outcome {
			return &Started{branch, r.Root}, nil
		}
		return nil, fmt.Errorf("%s already exists without this recorded intent; preserve it and choose a different round", branch)
	}
	if r.FeaturesDir == "" {
		return nil, fmt.Errorf("run kit init before starting work")
	}
	if mode == "work" {
		for _, f := range r.ActiveFeatures() {
			if Slug(f.Title) == slug {
				return nil, fmt.Errorf("%s already has a plan; use kit start %s after its planning review merges", f.Name(), f.ID)
			}
		}
	}
	// An empty repository's first PR carries the setup files from the checkout they were
	// written in, so only that start happens in place.
	if r.HasHistory() && !r.isReviewBase("HEAD") {
		return r.startWorktree(branch, mode, outcome)
	}
	if branch := r.HeadBranch(); branch != "" && !r.isTrunk(branch) {
		return nil, fmt.Errorf("start from the trunk checkout; this one is on %s", branch)
	}
	initial, err := r.ensureReviewBase()
	if err != nil {
		return nil, err
	}
	if initial {
		fresh, err := Open(r.Root)
		if err != nil {
			return nil, err
		}
		*r = *fresh
	}
	if why := r.foundationProblem(); why != "" {
		return nil, fmt.Errorf("%s", why)
	}
	if files, err := r.DirtyFiles(); err != nil {
		return nil, err
	} else if len(files) > 0 && !initial {
		return nil, fmt.Errorf("established trunk has uncommitted files; preserve them on their owning branch before starting")
	}
	if r.hasRef("refs/heads/" + branch) {
		return r.resumeStart(branch, mode, outcome)
	}
	if heads, ok := r.remoteHeads(); !ok && len(r.remotes()) > 0 {
		return nil, fmt.Errorf("remote branches are unreadable; reconnect before starting")
	} else {
		for _, head := range heads {
			if r.branchName(head) == branch {
				return nil, fmt.Errorf("%s already exists remotely; preserve it", branch)
			}
		}
	}
	base := strings.TrimSpace(r.git("rev-parse", "HEAD"))
	if err := r.recordIntent(branch, Intent{mode, outcome, base}); err != nil {
		return nil, err
	}
	if _, err := r.gitRun("update-ref", "refs/heads/"+branch, base, ""); err != nil {
		return nil, err
	}
	if _, err := r.gitRun("switch", branch); err != nil {
		return nil, fmt.Errorf("intent saved on %s; enter its checkout and retry: %w", branch, err)
	}
	return &Started{branch, r.Root}, nil
}

// startWorktree gives planning and direct work a worktree of their own, branched from the
// published trunk, the way a claim gets one. The invoking checkout is never moved, so it
// may be stale, detached or busy with other work: three projects had built sibling
// checkouts by hand because this used to switch the shared one.
func (r *Repo) startWorktree(branch, mode, outcome string) (*Started, error) {
	path := r.WorktreePath(branch)
	if r.hasRef("refs/heads/" + branch) {
		intent, err := r.intentOn("refs/heads/" + branch)
		if err != nil {
			return nil, err
		}
		if intent == nil || intent.Mode != mode || intent.Outcome != outcome {
			return nil, fmt.Errorf("%s already exists without this recorded intent; preserve it and choose a different outcome", branch)
		}
		if held := r.worktreeFor(branch); held != "" {
			return &Started{branch, held}, nil
		}
		if _, err := r.addWorktree(branch, path); err != nil {
			return nil, err
		}
		return &Started{branch, path}, nil
	}
	if heads, ok := r.remoteHeads(); !ok && len(r.remotes()) > 0 {
		return nil, fmt.Errorf("remote branches are unreadable; reconnect before starting")
	} else {
		for _, head := range heads {
			if r.branchName(head) == branch {
				return nil, fmt.Errorf("%s already exists remotely; preserve it", branch)
			}
		}
	}
	base, err := r.publishedTrunk()
	if err != nil {
		return nil, err
	}
	if err := r.recordIntent(branch, Intent{mode, outcome, base}); err != nil {
		return nil, err
	}
	if _, err := r.gitRun("update-ref", "refs/heads/"+branch, base, ""); err != nil {
		return nil, err
	}
	_, _ = r.excludeWorktrees()
	if _, err := r.addWorktree(branch, path); err != nil {
		return nil, fmt.Errorf("intent saved on %s; creating its worktree failed — retry kit start: %w", branch, err)
	}
	return &Started{branch, path}, nil
}

// publishedTrunk is the commit new work branches from: the remote's advertised trunk,
// fetched when this clone lacks it, or the local trunk where there is no remote.
func (r *Repo) publishedTrunk() (string, error) {
	ref := r.integrationRef()
	if ref == "" {
		return "", fmt.Errorf("cannot read the published trunk — run git fetch, then retry")
	}
	if _, err := r.gitRun("cat-file", "-e", ref+"^{commit}"); err != nil {
		remote, _ := pickRemote(r)
		if remote == "" {
			return "", err
		}
		if _, err := r.gitRun("fetch", "--quiet", remote, r.Trunk()); err != nil {
			return "", fmt.Errorf("the published trunk could not be fetched: %w", err)
		}
	}
	return strings.TrimSpace(r.git("rev-parse", ref+"^{commit}")), nil
}

// intentKey is the branch config entry holding a start's intent. Git moves it with a
// renamed branch and removes it with a deleted one.
func intentKey(branch string) string { return "branch." + branch + ".kitIntent" }

// recordIntent writes the intent before the branch exists, so a crash between the two
// leaves config for a branch nobody has, never a branch with no intent.
func (r *Repo) recordIntent(branch string, intent Intent) error {
	recorded, err := json.Marshal(intent)
	if err != nil {
		return err
	}
	_, err = r.gitRun("config", intentKey(branch), string(recorded))
	return err
}

// WorkIntent is the intent of the branch this checkout is on.
func (r *Repo) WorkIntent() (*Intent, error) { return r.intentOn("HEAD") }

// intentOn reads a branch's recorded intent: its config, or for a branch started before
// intent moved there, the newest Kit-Intent commit on its first-parent history, so a
// merged unrelated spike cannot supply this branch's outcome.
func (r *Repo) intentOn(ref string) (*Intent, error) {
	branch := strings.TrimPrefix(ref, "refs/heads/")
	if ref == "HEAD" {
		branch = r.HeadBranch()
	}
	if raw := strings.TrimSpace(r.git("config", "--get", intentKey(branch))); branch != "" && raw != "" {
		return parseIntent(raw)
	}
	return r.intentInHistory(ref)
}

func parseIntent(raw string) (*Intent, error) {
	var intent Intent
	if err := json.Unmarshal([]byte(raw), &intent); err != nil {
		return nil, fmt.Errorf("recorded work intent is unreadable: %w", err)
	}
	if intent.Mode != "plan" && intent.Mode != "work" {
		return nil, fmt.Errorf("recorded work mode is invalid")
	}
	return &intent, nil
}

func (r *Repo) intentInHistory(ref string) (*Intent, error) {
	text, err := r.gitRun("log", "--first-parent", "--format=%B%x00", "--grep=^"+intentPrefix, "-1", ref)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(text, "\n") {
		if raw, ok := strings.CutPrefix(line, intentPrefix); ok {
			return parseIntent(raw)
		}
	}
	return nil, nil
}

// ensureReviewBase resumes initial publication without adding staged product files.
func (r *Repo) ensureReviewBase() (bool, error) {
	if r.HasHistory() && !r.isReviewBase("HEAD") {
		return false, nil
	}
	remote, err := pickRemote(r)
	if err != nil {
		return false, err
	}
	if remote != "" {
		heads, ok := r.remoteHeads()
		if !ok {
			return false, fmt.Errorf("remote state is unreadable; reconnect before initial setup")
		}
		if !r.HasHistory() && len(heads) > 0 {
			return false, fmt.Errorf("remote already has history; clone or fetch it instead of creating a review base")
		}
	}
	if !r.HasHistory() {
		heads, err := r.gitRun("for-each-ref", "--format=%(refname)", "refs/heads/")
		if err != nil {
			return false, err
		}
		if strings.TrimSpace(heads) != "" {
			return false, fmt.Errorf("existing branches must be preserved; resume their history before starting")
		}
		if _, err := r.gitRun("symbolic-ref", "HEAD", "refs/heads/main"); err != nil {
			return false, err
		}
		if err := r.harvestBaseline("main"); err != nil {
			return false, err
		}
		fresh, err := Open(r.Root)
		if err != nil {
			return false, err
		}
		*r = *fresh
	}
	base := strings.TrimSpace(r.git("rev-parse", "HEAD"))
	trunk := r.HeadBranch()
	if remote != "" {
		if tip, ok := r.remoteTip(remote, trunk); ok {
			if tip != base {
				return false, fmt.Errorf("remote trunk differs from the empty base; fetch and inspect it without overwriting history")
			}
		} else {
			ref := "refs/heads/" + trunk
			if _, err := r.gitRun("push", "--porcelain", "--force-with-lease="+ref+":", remote, base+":"+ref); err != nil {
				return false, fmt.Errorf("empty base preserved on %s; publication is unconfirmed — retry kit start: %w", trunk, err)
			}
		}
	}
	return true, nil
}

func (r *Repo) isReviewBase(ref string) bool {
	parents, err := r.gitRun("rev-list", "--parents", "-n", "1", ref)
	if err != nil || len(strings.Fields(parents)) != 1 {
		return false
	}
	files, err := r.gitRun("ls-tree", "-r", "--name-only", ref)
	if err != nil || strings.TrimSpace(files) != "" {
		return false
	}
	message, err := r.gitRun("show", "-s", "--format=%s", ref)
	return err == nil && strings.TrimSpace(message) == "Initialize review base"
}

func (r *Repo) resumeStart(branch, mode, outcome string) (*Started, error) {
	intent, err := r.intentOn("refs/heads/" + branch)
	if err != nil {
		return nil, err
	}
	if intent == nil || intent.Mode != mode || intent.Outcome != outcome || r.worktreeFor(branch) != "" {
		return nil, fmt.Errorf("%s already exists with other work or a checkout; preserve it and choose another outcome", branch)
	}
	if _, err := r.gitRun("switch", branch); err != nil {
		return nil, err
	}
	return &Started{branch, r.Root}, nil
}

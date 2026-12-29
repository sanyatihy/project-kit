package kit

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Handoff reports git evidence, never inferred PR creation or human approval.
type Handoff struct {
	PRTitle    string `json:"pr_title"`
	Base       string `json:"base"`
	BaseCommit string `json:"base_commit"`
	Candidate  string `json:"candidate"`
	Branch     string `json:"branch"`
	Checkout   string `json:"checkout"`
	Published  bool   `json:"published"`
	Next       string `json:"next"`
	// GateSkipped names the commit a passing gate ran on, when only the feature doc's
	// prose changed since it.
	GateSkipped string `json:"gate_skipped,omitempty"`
	// Warning is advice that refuses nothing, such as a spike that has grown plan-sized.
	Warning string `json:"warning,omitempty"`
}

// Finish binds gates and review publication to the candidate actually checked.
// The caller executes argv directly; failed or mutating gates stop publication.
func Finish(templates fs.FS, r *Repo, gate []string, runGate func([]string) error, protocol string, today time.Time) (*Handoff, error) {
	branch := r.HeadBranch()
	if strings.HasPrefix(branch, "plan/") {
		if len(gate) > 0 {
			return nil, fmt.Errorf("planning finish takes no implementation gate")
		}
		return finishPlan(r, protocol, today)
	}
	if len(gate) == 0 {
		return nil, fmt.Errorf("work finish requires an actual gate: kit finish -- <gate argv>")
	}
	id := r.HeldClaim()
	if id == "" {
		intent, err := r.WorkIntent()
		if err != nil {
			return nil, err
		}
		if intent == nil || intent.Mode != "work" || branch != "spike/"+Slug(intent.Outcome) {
			return nil, fmt.Errorf("no recorded direct-work intent; use kit start --work before implementing, or harvest an existing spike")
		}
		id, err = finishHarvest(r, intent, today)
		if err != nil {
			return nil, err
		}
		if id == "" {
			return finishSpike(r, intent, gate, runGate, protocol, today)
		}
		r, err = Open(r.Root)
		if err != nil {
			return nil, err
		}
	}
	f, err := r.WriteTarget(id)
	if err != nil {
		return nil, err
	}
	if !r.Mine(id) {
		return nil, fmt.Errorf("finish %s from its owning feature checkout: cd %s", id, r.WorktreePath(f.ClaimBranch()))
	}
	if err := r.refuseNotOwner(f, r.HeadBranch(), "finish"); err != nil {
		return nil, err
	}
	if IsSubmitted(r.integratedStatuses()[f.Rel]) {
		return nil, fmt.Errorf("%s is integrated; return to an updated trunk checkout and run kit next", id)
	}
	if f.Status != StatusDraft && !IsSubmitted(f.Status) {
		return nil, fmt.Errorf("%s is %s; it is not work to finish", id, f.Status)
	}
	if err := r.PlanError(f); err != nil {
		return nil, err
	}
	if sections := f.Unwritten(); len(sections) > 0 {
		return nil, fmt.Errorf("fill review facts in %s: ## %s; commit them, then retry kit finish with the gate", f.Rel, strings.Join(sections, ", ## "))
	}
	if open, _ := f.TaskCount(); open > 0 {
		return nil, fmt.Errorf("%s still has unfinished tasks: %s\ndo it and tick it in the same commit, or set the work down with kit pause \"<why>\"", id, f.NextTask())
	}
	if blocked := r.BlockersFor(id); len(blocked) > 0 {
		return nil, fmt.Errorf("%s is blocked: %s", id, blocked[0])
	}
	if needs := r.UnmetNeeds(f); len(needs) > 0 {
		return nil, fmt.Errorf("%s still needs integrated prerequisites: %s", id, strings.Join(needs, ", "))
	}
	// A harvested doc is written, not committed: it lands with the status in the one
	// Submit commit, so recording the work costs one bookkeeping commit.
	newDoc := r.uncommittedNewDoc(f.Rel)
	if err := cleanCandidate(r, newDoc); err != nil {
		return nil, err
	}
	if IsSubmitted(f.Status) {
		stamp, err := r.gitRun("log", "-1", "--format=%H", "-G", "^status: (Submitted|Shipped)", "--", f.Rel)
		if err != nil {
			return nil, err
		}
		// Merging the trunk in changes no plan, and a review change that ticks a box added
		// since the stamp records itself: neither needs a reopen, and the gate runs again
		// below. Anything else after the stamp is a revision of the plan.
		if stamp = strings.TrimSpace(stamp); stamp != strings.TrimSpace(r.git("rev-parse", "HEAD")) &&
			!r.onlyTrunkMergesSince(stamp) && !r.tickedNewBoxSince(stamp, f) {
			return nil, fmt.Errorf("changes follow submission; add a ## Tasks box naming the review change and tick it in the commit that makes it, or run kit reopen %s to revise the plan", id)
		}
	}
	candidate := strings.TrimSpace(r.git("rev-parse", "HEAD"))
	branch = r.HeadBranch()
	// Only after a reopen: a retry of a finished submission revalidates.
	covered := ""
	if f.Status == StatusDraft {
		covered = r.proseOnlySince(f.Rel)
	}
	if covered == "" {
		if err := runGate(gate); err != nil {
			return nil, &publicationError{PublicationNotAttempted, candidate, fmt.Errorf("gate failed; no submission or push: %w\nfix the failure, commit, and run kit finish -- <gate argv> again", err)}
		}
	}
	r, err = Open(r.Root)
	if err != nil {
		return nil, err
	}
	if r.HeadBranch() != branch || strings.TrimSpace(r.git("rev-parse", "HEAD")) != candidate {
		return nil, &publicationError{PublicationNotAttempted, candidate, fmt.Errorf("gate changed the candidate or branch; review and commit the changes, then rerun kit finish")}
	}
	if err := cleanCandidate(r, newDoc); err != nil {
		return nil, &publicationError{PublicationNotAttempted, candidate, fmt.Errorf("gate changed the working tree: %w", err)}
	}
	if err := finishAudit(r, protocol, today, f.Rel, f.Rel); err != nil {
		return nil, err
	}
	fresh, err := Open(r.Root)
	if err != nil {
		return nil, err
	}
	if fresh.HeadBranch() != branch || strings.TrimSpace(fresh.git("rev-parse", "HEAD")) != candidate {
		return nil, fmt.Errorf("candidate changed during audit; rerun finish before submission")
	}
	if err := cleanCandidate(fresh, newDoc); err != nil {
		return nil, err
	}
	r = fresh
	if !IsSubmitted(f.Status) {
		gated := covered
		if gated == "" {
			gated = candidate
		}
		if _, err := submit(templates, r, id, today, gated, newDoc); err != nil {
			return nil, err
		}
		r, err = Open(r.Root)
		if err != nil {
			return nil, err
		}
		stamped := r.FeatureByID(id)
		if stamped == nil || stamped.Status != StatusSubmitted || stamped.Submitted.UTC().Format(DateLayout) != today.UTC().Format(DateLayout) || !r.onlySubmissionStamp(candidate, f.Rel, newDoc != "") {
			return nil, fmt.Errorf("submission changed the validated candidate; preserve its commits, run kit reopen %s, then rerun finish", id)
		}
	}
	h, err := publishHandoff(r, f.Title)
	if err != nil {
		return nil, err
	}
	h.GateSkipped = covered
	if h.Published {
		fresh, err := Open(r.Root)
		if err != nil {
			return nil, &publicationError{PublicationConfirmed, h.Candidate, err}
		}
		if err := finishAudit(fresh, protocol, today, ""); err != nil {
			return nil, &publicationError{PublicationConfirmed, h.Candidate, fmt.Errorf("candidate pushed but final audit is incomplete: %w", err)}
		}
	}
	return h, nil
}

// cleanCandidate refuses uncommitted files, except a harvested doc the Submit will carry.
func cleanCandidate(r *Repo, pendingDoc ...string) error {
	files, err := r.DirtyFiles()
	if err != nil {
		return err
	}
	files = slices.DeleteFunc(files, func(f string) bool { return slices.Contains(pendingDoc, f) && f != "" })
	if len(files) > 0 {
		return fmt.Errorf("uncommitted files remain: %s; commit them before finishing", strings.Join(files, ", "))
	}
	return nil
}

// finishAudit refuses HIGH findings, and doc-long on the docs this finish publishes: prose
// is judged when it is written, which is the one moment fixing it costs nothing.
func finishAudit(r *Repo, protocol string, today time.Time, pendingPublication string, published ...string) error {
	findings := Audit(r, today, protocol)
	if r.RemoteUnanswered() {
		return coded(CodeRemoteUnreachable, fmt.Errorf("online audit is incomplete; reconnect and retry kit finish"))
	}
	for _, f := range findings {
		if f.Code == checkDocLong.Code && slices.Contains(published, f.Where) {
			return fmt.Errorf("%s: %s; %s", f.Code, f.Problem, f.Fix)
		}
		if f.Severity == High {
			// Publication is the next stage; this finding is discharged only by a verified push.
			if f.Code == checkSubmittedNotPushed.Code && f.Where == pendingPublication {
				continue
			}
			return fmt.Errorf("audit %s: %s; %s", f.Code, f.Problem, f.Fix)
		}
	}
	return nil
}

func finishPlan(r *Repo, protocol string, today time.Time) (*Handoff, error) {
	intent, err := r.WorkIntent()
	if err != nil {
		return nil, err
	}
	if intent == nil || intent.Mode != "plan" || r.HeadBranch() != "plan/"+Slug(intent.Outcome) {
		return nil, fmt.Errorf("planning branch has no matching start intent; start a reviewed round with kit start --plan")
	}
	changed, err := r.gitRun("diff", "--name-only", "-z", intent.Base, "--")
	if err != nil {
		return nil, err
	}
	dirty, err := r.DirtyFiles()
	if err != nil {
		return nil, err
	}
	paths := map[string]bool{}
	for _, p := range append(gitPaths(changed), dirty...) {
		paths[p] = true
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("planning round has no changes; write its feature docs first")
	}
	initial := r.isReviewBase(intent.Base)
	for path := range paths {
		if !planningPath(path, initial, r.Root) {
			return nil, fmt.Errorf("planning finish refuses unrelated file %s; preserve it on its own work branch", path)
		}
	}
	plans := 0
	var published []string
	for _, f := range r.Features {
		if paths[f.Rel] {
			published = append(published, f.Rel)
			if f.Status != StatusDraft && f.Status != StatusParked {
				return nil, fmt.Errorf("planning finish requires Draft or Parked plans; %s is %s", f.ID, f.Status)
			}
			if err := r.PlanError(f); err != nil {
				return nil, err
			}
			if sections := f.Unwritten(); len(sections) > 0 {
				return nil, fmt.Errorf("write ## %s in %s before finishing", strings.Join(sections, ", ## "), f.Rel)
			}
			if open, total := f.TaskCount(); open != total {
				return nil, fmt.Errorf("%s already has completed tasks; planning approval must precede implementation", f.ID)
			}
			plans++
		}
	}
	if plans == 0 {
		return nil, fmt.Errorf("planning finish needs at least one complete feature plan")
	}
	if len(dirty) > 0 {
		absolute := make([]string, 0, len(dirty))
		for _, path := range dirty {
			absolute = append(absolute, filepath.Join(r.Root, path))
		}
		if err := r.commitPaths("Plan "+intent.Outcome, absolute...); err != nil {
			return nil, fmt.Errorf("planning commit failed; files are preserved: %w", err)
		}
		r, err = Open(r.Root)
		if err != nil {
			return nil, err
		}
	}
	if err := finishAudit(r, protocol, today, "", published...); err != nil {
		return nil, err
	}
	return publishHandoff(r, "Plan: "+intent.Outcome)
}

func planningPath(path string, initial bool, root string) bool {
	if strings.HasPrefix(path, "docs/") && strings.HasSuffix(path, ".md") {
		return true
	}
	switch path {
	case "AGENTS.md", "CLAUDE.md", "README.md", ".gitignore":
		return true
	}
	if !initial {
		return false
	}
	values := map[string]string{"name": filepath.Base(root), "pkg": PackageName(filepath.Base(root))}
	for _, stack := range stackLayout {
		for _, pair := range stack.files {
			if path == fill(pair[1], values) {
				return true
			}
		}
		if path == stack.keep+"/.gitkeep" {
			return true
		}
	}
	for _, forges := range ciLayout {
		for _, pair := range forges {
			if path == pair[1] {
				return true
			}
		}
	}
	return false
}

func publishHandoff(r *Repo, title string) (*Handoff, error) {
	if err := cleanCandidate(r); err != nil {
		return nil, err
	}
	remote, err := pickRemote(r)
	if err != nil {
		return nil, err
	}
	branch := r.HeadBranch()
	base := r.Trunk()
	candidate := strings.TrimSpace(r.git("rev-parse", "HEAD"))
	h := &Handoff{PRTitle: title, Base: base, BaseCommit: strings.TrimSpace(r.git("rev-parse", r.trunkRef())), Candidate: candidate, Branch: branch, Checkout: r.Root}
	if remote == "" {
		h.Next = "agent: add the intended remote and retry finish; PR review is pending, not complete"
		return h, nil
	}
	if _, ok := r.remoteHeads(); !ok {
		return nil, coded(CodeRemoteUnreachable, fmt.Errorf("publication is unknown; reconnect and retry kit finish"))
	}
	if _, exists := r.remoteTip(remote, base); !exists {
		ref := r.trunkRef()
		if !r.isReviewBase(ref) {
			return nil, fmt.Errorf("remote review base is missing; publish the reviewed trunk before finishing")
		}
		baseTip := strings.TrimSpace(r.git("rev-parse", ref))
		remoteRef := "refs/heads/" + base
		if _, err := r.gitRun("push", "--porcelain", "--force-with-lease="+remoteRef+":", remote, baseTip+":"+remoteRef); err != nil {
			return nil, coded(CodePublicationUnconfirmed, fmt.Errorf("review base publication is unconfirmed; retry finish: %w", err))
		}
	}
	if tip, ok := r.remoteTip(remote, branch); ok && tip != candidate && !r.reaches(tip, candidate) {
		return nil, fmt.Errorf("remote candidate differs; fetch and reconcile its work before retrying finish")
	}
	if _, err := r.gitRun("push", "--porcelain", remote, candidate+":refs/heads/"+branch); err != nil {
		return nil, &publicationError{PublicationUnconfirmed, candidate, coded(CodePublicationUnconfirmed, fmt.Errorf("candidate %s preserved; push is unconfirmed — retry finish: %w", candidate, err))}
	}
	fresh, err := Open(r.Root)
	if err != nil {
		return nil, &publicationError{PublicationUnconfirmed, candidate, err}
	}
	if tip, ok := fresh.remoteTip(remote, branch); !ok || tip != candidate {
		return nil, &publicationError{PublicationUnconfirmed, candidate, coded(CodePublicationUnconfirmed, fmt.Errorf("cannot confirm publication of candidate %s; retry finish", candidate))}
	}
	if fresh.HeadBranch() != branch || strings.TrimSpace(fresh.git("rev-parse", "HEAD")) != candidate {
		return nil, &publicationError{PublicationConfirmed, candidate, fmt.Errorf("local candidate changed during publication; run finish again before review")}
	}
	baseTip, ok := fresh.remoteTip(remote, base)
	if !ok {
		return nil, &publicationError{PublicationConfirmed, candidate, coded(CodeRemoteUnreachable, fmt.Errorf("review base is unknown after publication; reconnect and retry finish"))}
	}
	h.BaseCommit = baseTip
	h.Published = true
	h.Next = "agent: open or update the PR for this base and candidate using the available forge interface. Set its title explicitly from pr_title, not commit autofill. Human: approve and merge. Then agent: return to an updated trunk checkout, run kit next, and continue independent approved work."
	return h, nil
}

// Plan-sized is where a spike stops being a small change: above this many commits or
// changed files, finish names the planning route.
const planSized = 20

// finishSpike publishes recorded direct work with no doc and no id. The outcome recorded
// at start is the pull request's title, and the pull request is the record. A spike that
// carries decisions worth approving is harvested first, by asking for it.
func finishSpike(r *Repo, intent *Intent, gate []string, runGate func([]string) error, protocol string, today time.Time) (*Handoff, error) {
	if files, err := r.DirtyFiles(); err != nil {
		return nil, err
	} else if len(files) > 0 {
		return nil, fmt.Errorf("uncommitted files remain: %s; commit them under a subject naming what they do, then retry kit finish", strings.Join(files, ", "))
	}
	changed := gitPaths(r.git("diff", "--name-only", "-z", intent.Base, "HEAD"))
	if len(changed) == 0 {
		return nil, fmt.Errorf("the spike changes nothing yet; commit the work, then retry kit finish")
	}
	candidate := strings.TrimSpace(r.git("rev-parse", "HEAD"))
	if err := runGate(gate); err != nil {
		return nil, &publicationError{PublicationNotAttempted, candidate, fmt.Errorf("gate failed; nothing was pushed: %w\nfix the failure, commit, and run kit finish -- <gate argv> again", err)}
	}
	r, err := Open(r.Root)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(r.git("rev-parse", "HEAD")) != candidate {
		return nil, &publicationError{PublicationNotAttempted, candidate, fmt.Errorf("gate changed the candidate; review and commit the changes, then rerun kit finish")}
	}
	if err := cleanCandidate(r); err != nil {
		return nil, &publicationError{PublicationNotAttempted, candidate, fmt.Errorf("gate changed the working tree: %w", err)}
	}
	if err := finishAudit(r, protocol, today, ""); err != nil {
		return nil, err
	}
	h, err := publishHandoff(r, intent.Outcome)
	if err != nil {
		return nil, err
	}
	commits, _ := strconv.Atoi(strings.TrimSpace(r.git("rev-list", "--count", "--invert-grep", "--grep=^"+intentPrefix, intent.Base+"..HEAD")))
	if commits > planSized || len(changed) > planSized {
		h.Warning = fmt.Sprintf("this spike is plan-sized (%d commits, %d files). If it carries decisions a reviewer should approve, give it a doc with kit harvest, or plan it with kit start --plan", commits, len(changed))
	}
	return h, nil
}

// finishHarvest reuses a doc written before an interrupted branch rename or commit, and
// answers "" when there is none.
func finishHarvest(r *Repo, intent *Intent, today time.Time) (string, error) {
	baseline := r.statusesOn(intent.Base)
	if baseline == nil {
		return "", fmt.Errorf("recorded work base is unreadable; fetch before recovering harvest")
	}
	var pending *Feature
	for _, f := range r.Features {
		if Slug(f.Title) != Slug(intent.Outcome) || baseline[f.Rel] != "" {
			continue
		}
		if pending != nil {
			return "", fmt.Errorf("multiple documents record this work; resolve ambiguity before finishing")
		}
		pending = f
	}
	if pending == nil {
		return "", nil // nobody asked for a doc: the spike is published as it is
	}
	if _, err := r.WriteTarget(pending.ID); err != nil {
		return "", err
	}
	if pending.Status != StatusDraft {
		return "", fmt.Errorf("preserved harvest %s is not Draft", pending.ID)
	}
	if claims := r.Claims(pending.ID); len(claims) > 0 {
		return "", fmt.Errorf("preserved harvest is claimed by %s; resume its owner checkout", strings.Join(claims, ", "))
	}
	if _, err := r.gitRun("branch", "-m", pending.Branch()); err != nil {
		return "", err
	}
	remote, _ := pickRemote(r)
	r.trackOwnBranch(pending.Branch(), remote)
	return pending.ID, nil
}

// Submission may change only its lifecycle fields; hooks cannot smuggle new work
// between a passed gate and publication, even by amending the stamping commit.
func (r *Repo) onlySubmissionStamp(candidate, path string, newDoc bool) bool {
	parent, err := r.gitRun("rev-parse", "HEAD^")
	if err != nil || strings.TrimSpace(parent) != candidate {
		return false
	}
	changed, err := r.gitRun("diff", "--name-only", "-z", candidate, "HEAD", "--")
	if err != nil {
		return false
	}
	paths := gitPaths(changed)
	if len(paths) != 1 || paths[0] != path {
		return false
	}
	if newDoc {
		return true // the whole doc is new in this commit, and nothing else changed
	}
	before, err := r.gitRun("show", candidate+":"+path)
	if err != nil {
		return false
	}
	after, err := r.gitRun("show", "HEAD:"+path)
	if err != nil {
		return false
	}
	for _, key := range []string{"status", "submitted", "shipped"} {
		before = RemoveField(Normalise(before), key)
		after = RemoveField(Normalise(after), key)
	}
	return before == after
}

// proseOnlySince returns the commit a passing gate last ran on, when nothing but path has
// changed since it and its ## Tasks did not. Running the gate again on identical code
// proves nothing. Empty means the gate must run.
//
// The commit comes from the latest Submit's Kit-Gate trailer, which only `finish` writes:
// a bare `kit submit` runs no gate, so a doc that read Submitted proves nothing.
func (r *Repo) proseOnlySince(path string) string {
	// -G also matches the Reopen that removed the line, so each hit's copy is read.
	hits, err := r.gitRun("log", "--format=%H", "-G", "^status: (Submitted|Shipped)", "--", path)
	if err != nil {
		return ""
	}
	for _, sha := range strings.Fields(hits) {
		then, err := r.gitRun("show", sha+":"+path)
		if err != nil {
			return ""
		}
		if fields, _ := ParseFrontmatter(Normalise(then)); !IsSubmitted(fields["status"]) {
			continue
		}
		gated := r.gatedOn(sha)
		if gated == "" || !r.reaches(gated, "HEAD") {
			return ""
		}
		changed, err := r.gitRun("diff", "--name-only", "-z", gated, "HEAD", "--")
		if err != nil {
			return ""
		}
		if paths := gitPaths(changed); len(paths) != 1 || paths[0] != path {
			return ""
		}
		before, err := r.gitRun("show", gated+":"+path)
		if err != nil {
			return ""
		}
		now, err := r.gitRun("show", "HEAD:"+path)
		if err != nil {
			return ""
		}
		_, beforeBody := ParseFrontmatter(Normalise(before))
		_, nowBody := ParseFrontmatter(Normalise(now))
		if ParseSections(beforeBody)["Tasks"] != ParseSections(nowBody)["Tasks"] {
			return ""
		}
		return gated
	}
	return ""
}

// gatedOn reads a commit's Kit-Gate trailer: the full id of the commit the gate ran on.
func (r *Repo) gatedOn(sha string) string {
	message, err := r.gitRun("log", "-1", "--format=%B", sha)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(message, "\n") {
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), gateTrailer); ok && len(value) >= 40 && strings.Trim(value, "0123456789abcdef") == "" {
			return value
		}
	}
	return ""
}

// onlyTrunkMergesSince reports whether every commit on this branch after since is a merge
// bringing in the trunk.
func (r *Repo) onlyTrunkMergesSince(since string) bool {
	trunk := r.trunkRef()
	if trunk == "" {
		return false
	}
	out, err := r.gitRun("rev-list", "--first-parent", "--parents", since+"..HEAD")
	if err != nil || strings.TrimSpace(out) == "" {
		return false
	}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		parents := strings.Fields(line)[1:]
		if len(parents) < 2 {
			return false
		}
		for _, p := range parents[1:] {
			if !r.reaches(p, trunk) {
				return false
			}
		}
	}
	return true
}

// uncommittedNewDoc is path when the feature doc exists only in the working tree, written
// by harvest and filled by the agent; "" otherwise.
func (r *Repo) uncommittedNewDoc(path string) string {
	if _, err := r.gitRun("cat-file", "-e", "HEAD:"+path); err == nil {
		return ""
	}
	return path
}

// tickedNewBoxSince reports a ticked ## Tasks box the doc did not have at since: a review
// change recorded where the plan says what was done.
func (r *Repo) tickedNewBoxSince(since string, f *Feature) bool {
	then, err := r.gitRun("show", since+":"+f.Rel)
	if err != nil {
		return false
	}
	_, body := ParseFrontmatter(Normalise(then))
	before := map[string]bool{}
	for _, line := range strings.Split(ParseSections(body)["Tasks"], "\n") {
		before[strings.TrimSpace(line)] = true
	}
	for _, line := range strings.Split(f.Section("Tasks"), "\n") {
		if tickedRe.MatchString(line) && !before[strings.TrimSpace(line)] {
			return true
		}
	}
	return false
}

package kit

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// SubmitResult is what submitting changed, for reporting.
type SubmitResult struct {
	Doc         string
	Was         string
	TechDoc     string // the as-built doc to migrate facts into
	TechCreated bool   // whether submitting is what created it
	HasRemote   bool   // whether there is anywhere to hand the work off to
	Commit      string // the commit the stamp landed in, empty when there is no history to commit onto

	// Merged is the claim branch the trunk already contains, and Trunk the branch that
	// contains it. Both empty in the ordinary case, where the work is still in flight.
	Merged string
	Trunk  string
}

// Submit marks a feature submitted: it verifies every box is ticked, sets the status
// and stamps the date.
//
// The verification is the point. `submitted-no-date` is an audit finding that comes from
// doing this by hand, so doing it by command removes the mistake rather than reporting
// it afterwards — and the two findings that reported the other hand-edits are deleted,
// because a Submitted doc is the one thing nobody is allowed to correct.
func Submit(templates fs.FS, r *Repo, id string, today time.Time) (*SubmitResult, error) {
	return submit(templates, r, id, today, "", "")
}

// gateTrailer names, in a Submit commit, the commit a passing gate ran on. Only `finish`
// writes it, and only it lets a later finish skip the gate.
const gateTrailer = "Kit-Gate: "

// newDoc is a harvested doc not yet committed; the stamp commit carries it whole.
func submit(templates fs.FS, r *Repo, id string, today time.Time, gated, newDoc string) (*SubmitResult, error) {
	target, err := r.WriteTarget(id)
	if err != nil {
		return nil, err
	}
	// A terminal status is terminal in both directions. `drop` refuses a Submitted doc as
	// frozen history; this refused only Submitted, so `kit submit` on a retired feature exited
	// 0 and reported `(was Dropped)` — the kit itself reopening an end state.
	switch {
	case IsSubmitted(target.Status):
		return nil, fmt.Errorf("%s is already Submitted", target.Name())
	case terminal(target.Status):
		return nil, fmt.Errorf("%s is %s — it is a retired plan, not work to finish",
			target.Name(), target.Status)
	}
	if target.Status != StatusDraft {
		return nil, fmt.Errorf("%s has unknown status %q — run kit reopen %s --repair before submitting",
			target.Name(), target.Status, id)
	}
	if err := r.PlanError(target); err != nil {
		return nil, err
	}
	if blockers := r.BlockersFor(id); len(blockers) > 0 {
		return nil, fmt.Errorf("%s is blocked: %s", target.Name(), blockers[0])
	}
	if open, total := target.TaskCount(); total == 0 {
		return nil, fmt.Errorf("%s has no ## Tasks boxes — there is nothing to have finished",
			target.Name())
	} else if open > 0 {
		return nil, fmt.Errorf("%s still has %d unticked box(es): %s\n"+
			"tick them, or move them to BACKLOG.md or a new feature",
			target.Name(), open, clip(target.OpenTasks()[0], 60))
	}

	if unwritten := target.Unwritten(); len(unwritten) > 0 {
		return nil, fmt.Errorf("%s has no plan to submit: ## %s",
			target.Name(), strings.Join(unwritten, ", ## "))
	}

	// Completion requires the same prerequisites the board and claim enforce.
	if unmet := r.UnmetNeeds(target); len(unmet) > 0 {
		return nil, fmt.Errorf("%s waits on %s: not integrated into this checkout yet\n"+
			"integrate those first, or correct needs: to what was actually required",
			target.Name(), strings.Join(unmet, ", "))
	}

	// Only the owning checkout may submit an active claim.
	if claims := r.Claims(id); len(claims) > 0 && !r.Mine(id) {
		return nil, fmt.Errorf("%s is claimed by %s, which is not this checkout\n"+
			"submit it from that worktree. If the branch is a leftover of yours, release "+
			"the claim first: kit release "+target.ID, target.Name(), strings.Join(claims, " and "))
	}

	// Whatever is still lying around here was made on the way to submitting: the last box
	// is ticked in the commit that implements it, so a clean tree is the state the submit gate
	// describes. Submitting over debris either commits it under a status change or leaves
	// it for whoever works in this checkout next.
	dirty, err := r.DirtyFiles()
	if err != nil {
		return nil, err
	}
	dirty = slices.DeleteFunc(dirty, func(f string) bool { return newDoc != "" && f == newDoc })
	if len(dirty) > 0 {
		shown := dirty
		if len(shown) > 3 {
			shown = append(shown[:3:3], fmt.Sprintf("and %d more", len(dirty)-3))
		}
		return nil, fmt.Errorf("this checkout has uncommitted or untracked files:\n  %s\n"+
			"commit what belongs to the feature and remove the rest, then submit",
			strings.Join(shown, "\n  "))
	}

	if !r.Mine(id) {
		return nil, fmt.Errorf("submit %s from its feature branch %s — submission on the trunk or a detached checkout bypasses review", id, target.Branch())
	}
	if err := r.refuseNotOwner(target, r.HeadBranch(), "submit"); err != nil {
		return nil, err
	}
	// The commit carrying a harvested doc is the one creating its claim, so it names the
	// owner the way a claim receipt does (0100).
	actor := ""
	if newDoc != "" {
		if actor, err = Actor(); err != nil {
			return nil, err
		}
	}

	raw, err := os.ReadFile(target.Path)
	if err != nil {
		return nil, err
	}
	body := Normalise(string(raw))
	stamped := today.UTC().Format(DateLayout)

	updated, ok := SetStatus(body, StatusSubmitted)
	if !ok {
		return nil, fmt.Errorf("%s has no status: line in its frontmatter to set",
			target.Name())
	}
	// AddField writes inside the frontmatter, including the insert for a doc carrying no
	// submitted: key at all. That insert was a document-wide strings.Replace on the first
	// `status: Submitted`, which is a frontmatter *value* before it is the status line — a
	// doc whose title quotes a status had the date spliced into its title.
	// SetStatus above has already proved there is a frontmatter, so this cannot fail.
	updated = RemoveField(updated, "shipped")
	updated, _ = AddField(updated, "submitted", stamped)
	if err := replaceFile(target.Path, updated); err != nil {
		return nil, err
	}

	res := &SubmitResult{Doc: target.Rel, Was: target.Status, HasRemote: len(r.remotes()) > 0}
	// The trunk already holding the claim branch is the merge-early case: the work landed
	// before the stamp, so the commit made below is not in the trunk and the instruction
	// to push and wait means something different. Containment rather than authorship —
	// agents here share the operator's git identity, so a branch's author names nobody.
	if trunk := r.trunkRef(); trunk != "" {
		for _, branch := range r.Claims(id) {
			if r.reaches(branch, trunk) {
				res.Merged, res.Trunk = branch, trunk
				break
			}
		}
	}
	res.TechDoc = r.Rel(r.Tech)
	if r.Tech == "" {
		// A fallback, not where the file comes from: `kit init` writes the as-built
		// doc with the rest of the layout, so this only catches a project set up
		// before it did — where "move durable facts across" would otherwise name a
		// file that is not there.
		if created, err := createTechDoc(templates, r); err == nil {
			res.TechDoc, res.TechCreated = created, true
		}
	}

	// The stamp is committed here rather than left for whoever ships to notice. A doc
	// carrying `status: Submitted` only in the working tree is one session away from being
	// read as debris and discarded, and `audit` reads the tree, so it reports agreement
	// while `HEAD` still says Draft. The dirty-tree refusal above is what makes this
	// safe: nothing else is in the tree, so the commit is the stamp and the as-built doc
	// in the one case where submitting created it.
	paths := []string{target.Path}
	if res.TechCreated {
		paths = append(paths, filepath.Join(r.Root, res.TechDoc))
	}
	if r.HasHistory() {
		res.Commit = "Submit " + target.ID
		message := res.Commit
		if gated != "" {
			message += "\n\n" + gateTrailer + gated
		}
		if actor != "" {
			if gated == "" {
				message += "\n"
			}
			message += "\n" + actorTrailer + actor
		}
		if err := r.commitPaths(message, paths...); err != nil {
			// The write already happened, so the error says where the stamp is. Silence
			// here would leave the loss this closes, one layer down.
			return nil, fmt.Errorf("%s is stamped Submitted in %s, and committing it failed:\n%v\n"+
				"commit that file yourself — the doc is submitted only once the commit exists",
				target.Name(), target.Rel, err)
		}
	}

	return res, nil
}

// createTechDoc writes the as-built template into a project that arrived without one.
//
// Callers reach this only when the project has no as-built doc, so the O_EXCL is
// not a second guard on that: it covers two agents submitting different features at
// once, both finding none and both trying to create it. The loser fails the create
// and simply does not report having made one.
func createTechDoc(templates fs.FS, r *Repo) (string, error) {
	dest := filepath.Join(r.Root, "docs", "TECH.md")
	raw, err := fs.ReadFile(templates, "templates/TECH.md")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	file, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}
	if _, err := file.Write(raw); err != nil {
		_ = file.Close()
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	return r.Rel(dest), nil
}

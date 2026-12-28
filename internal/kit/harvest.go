package kit

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Harvested records what a harvest wrote and what it committed.
type Harvested struct {
	Branch   string
	Baseline string // initial trunk containing only an empty review base
	Path     string
	ID       string
	Remote   string // "" when the project has no remote and nothing reserved the ID
	Commit   string // the commit message the work landed under
	Files    []string
}

// harvestDoc is the doc a harvest writes. The template `kit new` writes is a plan for work
// not done; this is the same headings with the halves inverted. The boxes are the
// operator's and arrive ticked, because work that is finished has no unticked box to
// offer. `## Problem`, `## Design` and `## Log` are questions, because they hold what the
// code cannot say and the kit must not invent — and a section carrying only a comment
// reads as unwritten to every parser here, so `unfilled-template` keeps the doc out of
// `audit --strict` until they are answered.
const harvestDoc = `---
id: {{id}}
title: {{title}}
status: Draft
created: {{created}}
submitted:
needs:
---

## Problem

<!-- What was this for? The tension that made it worth doing, in one to three sentences.
     The diff says what was built and cannot say why it was worth building. -->

## Non-goals

<!-- What this deliberately does not do, and where that lives instead. Delete the section
     if nothing was ruled out. -->

## Design

<!-- What was chosen and what it beat: an alternative rejected, a constraint that shaped
     the answer, a cost accepted. Only what a reader cannot recover from the code. -->

## Tasks

{{tasks}}

## Log

<!-- Changes to the plan only: a box rewritten, a premise falsified, a decision reversed.
     Delete this comment before finishing. -->
`

// Harvest gives finished work a doc and a branch named for it.
//
// The doc is written and not committed: `finish` commits it with the status in one Submit,
// so recording work costs one bookkeeping commit. The work itself keeps the commits that
// name what it does. Only a repository with no history, where there was nowhere to
// commit, gets its work committed here, under the first box.
func Harvest(r *Repo, title string, boxes []string, today time.Time) (*Harvested, error) {
	if strings.TrimSpace(title) == "" {
		return nil, fmt.Errorf("a title is required")
	}
	for _, text := range append([]string{title}, boxes...) {
		if !SingleLine(text) {
			return nil, fmt.Errorf("a title or box is one line with no control characters")
		}
	}
	slug := Slug(title)
	if slug == "" {
		return nil, fmt.Errorf("title %q has no usable characters", title)
	}
	if r.FeaturesDir == "" {
		return nil, fmt.Errorf("not set up yet — run: kit init %s", r.Root)
	}

	// The same refusal `kit new` makes: a branch citing an id claims that feature, so a
	// doc written here would claim one it has nothing to do with.
	if held := r.HeldClaim(); held != "" {
		return nil, fmt.Errorf("this checkout is on %s, whose name cites %s — a branch "+
			"citing an id claims that feature, so a doc harvested here would claim it too\n"+
			"move the work to a branch of its own with no id (four or more digits) in the name",
			r.HeadBranch(), held)
	}
	branch := r.HeadBranch()
	if strings.HasPrefix(branch, "plan/") {
		return nil, fmt.Errorf("a planning branch cannot be harvested to bypass approval; finish its planning review first")
	}
	if branch == "" {
		return nil, fmt.Errorf("harvest needs a working branch — create a spike branch before harvesting")
	}
	if r.HasHistory() && branch == r.Trunk() {
		return nil, fmt.Errorf("this checkout is on %s, the trunk, and harvest commits the "+
			"whole working tree — which nobody could review there\n"+
			"move the work to a branch of its own: git switch -c <name>, with no "+
			"id (four or more digits) anywhere in it", branch)
	}

	established := r.HasHistory()
	files, err := r.DirtyFiles()
	if err != nil {
		return nil, err
	}
	// The boxes are the operator's: no order of work can be recovered from a tree, and a
	// commit message is not an outcome. The refusal carries the files as the raw material
	// for naming them, which is the one mechanical half of this there is.
	if len(boxes) == 0 {
		return nil, fmt.Errorf("name what this work delivered: --box \"<outcome>\", once per box\n"+
			"the working tree holds %s", describeFiles(files))
	}
	// Product work keeps its own commits, named for what they do; harvest writes only the
	// doc. A repository with no history has nowhere to commit yet, so there harvest makes
	// the first commit itself, under the first box.
	if established && len(files) > 0 {
		return nil, fmt.Errorf("commit the work first, under a subject naming what it does — "+
			"harvest writes only the doc\nuncommitted: %s", describeFiles(files))
	}

	remote, err := pickRemote(r)
	if err != nil {
		return nil, err
	}
	id := NextID(r)
	if remote != "" {
		if id, err = reserveID(r, remote, title); err != nil {
			return nil, err
		}
	}

	var ticked []string
	for _, box := range boxes {
		ticked = append(ticked, "- [x] "+strings.TrimSpace(box))
	}
	filled := fill(harvestDoc, map[string]string{
		"id":      id,
		"title":   title,
		"created": today.UTC().Format(DateLayout),
		"tasks":   strings.Join(ticked, "\n"),
	})

	path := filepath.Join(r.FeaturesDir, id+"-"+slug+".md")
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return nil, err
	}
	if _, err := file.WriteString(filled); err != nil {
		_ = file.Close()
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}

	res := &Harvested{Path: path, ID: id, Remote: remote, Files: files}
	res.Branch = id + "-" + slug
	if !established {
		if err := r.harvestBaseline(branch); err != nil {
			return nil, fmt.Errorf("%s is written; creating its empty review base failed: %w", r.Rel(path), err)
		}
		res.Baseline = branch
		if _, err := r.gitRun("switch", "-c", res.Branch); err != nil {
			return nil, fmt.Errorf("the empty base is on %s; creating %s failed: %w", branch, res.Branch, err)
		}
		if len(files) > 0 {
			product := make([]string, 0, len(files))
			for _, f := range files {
				product = append(product, filepath.Join(r.Root, f))
			}
			res.Commit = strings.TrimSpace(boxes[0])
			if err := r.commitPaths(res.Commit, product...); err != nil {
				return nil, fmt.Errorf("%s is written, and committing the work failed:\n%v\n"+
					"commit the work yourself under a subject naming what it does", r.Rel(path), err)
			}
		}
	} else if _, err := r.gitRun("branch", "-m", res.Branch); err != nil {
		return nil, fmt.Errorf("%s is written; naming its submission branch failed: %w", r.Rel(path), err)
	}
	r.trackOwnBranch(res.Branch, remote)
	return res, nil
}

// harvestBaseline creates the review base without adding any staged product files.
// The ref must still be unborn, so a concurrent first commit cannot be overwritten.
func (r *Repo) harvestBaseline(branch string) error {
	tree, err := r.gitFed("", "mktree")
	if err != nil {
		return err
	}
	commit, err := r.gitRun("commit-tree", strings.TrimSpace(tree), "-m", "Initialize review base")
	if err != nil {
		return err
	}
	_, err = r.gitRun("update-ref", "refs/heads/"+branch, strings.TrimSpace(commit), "")
	return err
}

// HarvestNothing records what a spike showed and takes no id.
//
// Trying something and discarding it has to stay as cheap as it is, or it stops happening.
// The entry is the one durable output, so it is committed on its own: the work it came
// from is being thrown away, and committing that too would defeat the point.
func HarvestNothing(r *Repo, what string, today time.Time) (*Harvested, error) {
	if strings.TrimSpace(what) == "" {
		return nil, fmt.Errorf("say what the spike showed: kit harvest --nothing \"<what it showed>\"")
	}
	if r.Backlog == "" {
		return nil, fmt.Errorf("no BACKLOG.md to append to — run: kit init %s", r.Root)
	}
	// The trigger is left open rather than guessed at. An entry the backlog cannot promote
	// is one it deletes, and saying so beside the entry is what keeps that honest.
	entry := fmt.Sprintf("- **%s** — from a spike, %s. Promote when: nothing yet, and this "+
		"is deleted rather than kept if nothing ever does.\n",
		strings.TrimSpace(what), today.UTC().Format(DateLayout))

	old, err := os.ReadFile(r.Backlog)
	if err != nil {
		return nil, err
	}
	lead := ""
	if len(old) > 0 && !strings.HasSuffix(string(old), "\n") {
		lead = "\n"
	}
	if err := refuseSymlink(r.Backlog); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(r.Backlog, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	_, err = f.WriteString(lead + entry)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}

	res := &Harvested{Path: r.Backlog, Commit: "Backlog what a spike showed"}
	if err := r.commitPaths(res.Commit, r.Backlog); err != nil {
		return nil, fmt.Errorf("%s carries the entry, and committing it failed:\n%v\n"+
			"commit that file yourself — it is the only thing the spike leaves behind",
			r.Rel(r.Backlog), err)
	}
	return res, nil
}

// BacklogEntries names what docs/features/BACKLOG.md is holding, in file order.
//
// Both shapes the kit has written are read: the template's bullet, `- **Title** — …`, and
// the `## Title` section its own backlog grew into. Neither is wrong and a project may
// hold both, so this reads what is there rather than deciding which one it should be.
func BacklogEntries(r *Repo) []string {
	if r.Backlog == "" {
		return nil
	}
	raw, err := os.ReadFile(r.Backlog)
	if err != nil {
		return nil
	}
	var out []string
	for _, line := range strings.Split(Normalise(string(raw)), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "## "):
			out = append(out, strings.TrimSpace(strings.TrimPrefix(line, "## ")))
		case strings.HasPrefix(line, "- **"):
			if rest := line[4:]; strings.Contains(rest, "**") {
				out = append(out, strings.TrimSpace(rest[:strings.Index(rest, "**")]))
			}
		}
	}
	return out
}

// describeFiles is the working tree as raw material: the paths, or how many when there are
// more than a screen's worth.
func describeFiles(files []string) string {
	switch {
	case len(files) == 0:
		return "nothing uncommitted — there may be nothing here to harvest"
	case len(files) > 8:
		return fmt.Sprintf("%d changed files, starting %s",
			len(files), strings.Join(files[:3], ", "))
	}
	return strings.Join(files, ", ")
}

// trackOwnBranch points a renamed branch's upstream at its own name on the remote. A
// rename keeps the old upstream — usually the trunk — so a bare pull merged the trunk in.
// Config rather than --set-upstream-to, which refuses a remote branch not pushed yet.
func (r *Repo) trackOwnBranch(branch, remote string) {
	if remote == "" {
		_, _ = r.gitRun("branch", "--unset-upstream", branch)
		return
	}
	// --replace-all: a second existing value makes a plain set fail and leaves the old
	// upstream in place.
	_, _ = r.gitRun("config", "--replace-all", "branch."+branch+".remote", remote)
	_, _ = r.gitRun("config", "--replace-all", "branch."+branch+".merge", "refs/heads/"+branch)
}

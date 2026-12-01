package kit

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// DropResult is what dropping changed, for reporting.
type DropResult struct {
	Doc        string
	Was        string
	Claims     []string // branches still named after the doc, which nothing here deletes
	Dependants []string // features declaring this id in needs:, which nothing here edits
	Commit     string   // the commit the status landed in, empty when there is no history to commit onto
	// Retired is set when the doc never reached the trunk, so its reservation now records
	// the drop too: deleting the branch afterwards leaves no orphan behind.
	Retired bool
	// RetireErr is why that could not happen; the drop itself still stands.
	RetireErr string
}

// Drop retires a feature that will not be built.
//
// It exists because drafts live on the default branch now. Under the old flow an
// unwanted proposal was a branch you deleted and it was gone; a doc on the trunk
// cannot be removed that way, and left alone it sits on the board for ever — `next`
// offers it, and every agent reads it as work nobody has started.
//
// Same reasoning as `submit`: the edit is one frontmatter field, and doing it by hand is
// where `submitted-no-date` came from. A command that cannot get it wrong beats a check
// that reports it afterwards.
//
// Submitted is refused rather than dropped. A submitted doc is frozen history and the work
// is in the repo; retiring it would make the record say the feature was never built.
// today is passed in rather than read here, the same way Submit takes it, so a test can
// assert the date the log entry gets instead of guessing at the one the clock produced.
func Drop(r *Repo, id, why string, today time.Time) (*DropResult, error) {
	target, err := r.WriteTarget(id)
	if err != nil {
		return nil, err
	}
	// A doc absent from the trunk was never integrated, so neither its plan nor its
	// submission is history yet. Unknown integration counts as integrated.
	statuses := r.integratedStatuses()
	_, onTrunk := statuses[target.Rel]
	unmerged := statuses != nil && !onTrunk
	switch target.Status {
	case StatusSubmitted, StatusLegacyShipped:
		if !unmerged {
			return nil, fmt.Errorf("%s is Submitted — it is frozen history, not a plan to retire",
				target.Name())
		}
	case "Dropped":
		return nil, fmt.Errorf("%s is already Dropped", target.Name())
	}

	if claims := r.Claims(id); len(claims) > 0 && !r.Mine(id) {
		return nil, fmt.Errorf("%s is claimed by %s, which is not this checkout\ndrop it from that worktree",
			target.Name(), strings.Join(claims, " and "))
	}

	raw, err := os.ReadFile(target.Path)
	if err != nil {
		return nil, err
	}
	updated, ok := SetStatus(Normalise(string(raw)), "Dropped")
	if !ok {
		return nil, fmt.Errorf("%s has no status: line in its frontmatter to set", target.Name())
	}
	// The reason goes in the ## Log, which is where every other durable decision lives.
	// A dropped feature with no reason is the same defect as a submitted one with no log:
	// the next person reads a dead doc and cannot tell whether it was wrong or forgotten.
	if why != "" {
		entry := "- " + today.UTC().Format(DateLayout) + " — dropped: " + why
		// A doc with no ## Log gets one. This used to drop the line on the floor, while
		// the only warning printed fires when *no* reason was given — so the operator
		// who supplied one was never told it had been thrown away.
		updated = appendLog(updated, entry)
	}
	if err := replaceFile(target.Path, updated); err != nil {
		return nil, err
	}

	// Committed here for `submit`'s reason: a status only the working tree carries is one
	// session from being read as debris, and `audit` reads the tree, so nothing would say
	// so. Only this doc's path, and `drop` makes no dirty-tree refusal — a retired plan is
	// often edited in the same breath, and those edits are what is being retired.
	res := &DropResult{
		Doc:        target.Rel,
		Was:        target.Status,
		Claims:     r.Claims(id),
		Dependants: dependants(r, id),
	}
	if r.HasHistory() {
		res.Commit = "Drop " + target.ID
		if err := r.commitPaths(res.Commit, target.Path); err != nil {
			return nil, fmt.Errorf("%s is stamped Dropped in %s, and committing it failed:\n%v\n"+
				"commit that file yourself — the feature is retired only once the commit exists",
				target.Name(), target.Rel, err)
		}
	}
	if unmerged && why != "" {
		if remote, err := pickRemote(r); err == nil && remote != "" {
			if held, fresh := reservationFor(r, target.ID); fresh && held != nil && held.Retired == "" {
				if err := retireReservation(r, remote, held, why); err != nil {
					res.RetireErr = err.Error()
				} else {
					res.Retired = true
				}
			}
		}
	}
	return res, nil
}

// RetiredID is a reservation whose id was dropped without a doc. Distinct from Released,
// which is what `kit release` gives back: a claim on a feature that exists.
type RetiredID struct {
	ID     string
	Title  string // "" for a reservation made before one recorded anything
	Remote string
}

// RetireID drops an id no doc holds by recording the reason on its reservation.
//
// The ref is rewritten, never deleted. Deleting it lost the only record of what the id
// was for and freed nothing: `kit new` counts from the highest id held, so a released
// number below it was never handed out again, and one above it would have been handed out
// twice. A retired ref keeps the number out of circulation for good, so there is no
// horizon to wait out — a draft still in flight elsewhere cannot lose its number to
// somebody else, only find its reservation already marked dropped.
//
// Two refusals, each a way the number is still somebody's. A doc on any branch's tree
// holds it, merged or not. And a list read from the last fetch may miss a reservation, so
// a stale list refuses rather than guesses.
func RetireID(r *Repo, typed, why string) (*RetiredID, error) {
	n, err := strconv.Atoi(strings.TrimSpace(typed))
	if err != nil || n <= 0 {
		return nil, fmt.Errorf("no feature %q, and it is not a number a reservation "+
			"could hold either", typed)
	}
	id := fmt.Sprintf("%04d", n)
	if strings.TrimSpace(why) == "" {
		return nil, fmt.Errorf("say why %s is dropped: the reservation is the only place the reason can live", id)
	}
	remote, err := pickRemote(r)
	if err != nil {
		return nil, err
	}
	if remote == "" {
		return nil, fmt.Errorf("no feature %s, and this project has no remote — a "+
			"reservation is a ref on one, so there is none here to retire", id)
	}
	held, fresh := reservationFor(r, id)
	if !fresh {
		return nil, fmt.Errorf("the reservations could not be read from %s, and one read "+
			"from the last fetch may be out of date.\nRun kit drop again when the remote answers", remote)
	}
	if held == nil {
		return nil, fmt.Errorf("no feature %s, and %s holds no reservation for it", id, remote)
	}
	if held.Retired != "" {
		return nil, fmt.Errorf("%s is already dropped: %s", id, held.Retired)
	}
	branches, err := r.DocBranches(id)
	if err != nil {
		return nil, err
	}
	if len(branches) > 0 {
		return nil, fmt.Errorf("%s is held by a doc on %s, so it is a draft rather than a "+
			"number nobody used.\nDrop that doc with kit drop %s \"<why>\" instead",
			id, strings.Join(branches, " and "), id)
	}
	if err := retireReservation(r, remote, held, why); err != nil {
		return nil, err
	}
	return &RetiredID{ID: id, Title: held.Title, Remote: remote}, nil
}

// retireReservation replaces a reservation's commit with one recording why its id was
// dropped, leasing the tip it read so a concurrent change is not overwritten.
func retireReservation(r *Repo, remote string, held *Reservation, why string) error {
	tree, err := r.emptyTree()
	if err != nil {
		return err
	}
	subject := held.ID
	if held.Title != "" {
		subject += " " + held.Title
	}
	why = strings.Join(strings.Fields(why), " ")
	out, err := r.gitRun("commit-tree", tree, "-p", held.tip, "-m", subject, "-m", retiredTrailer+why)
	if err != nil {
		return err
	}
	object := strings.TrimSpace(out)
	ref := idRef(held.ID)
	if _, err := r.gitRun("push", "--porcelain", "--force-with-lease="+ref+":"+held.tip, remote, object+":"+ref); err != nil {
		return err
	}
	// The mirror moves with it, or the next read here reports the id as still open.
	_, _ = r.gitRun("update-ref", ref, object, held.tip)
	held.tip, held.Retired = object, why
	return nil
}

// reservationFor finds one id in the list, and reports whether the list was read from the
// remote rather than from a past fetch.
func reservationFor(r *Repo, id string) (*Reservation, bool) {
	all, fresh := r.Reservations()
	for i := range all {
		if all[i].ID == id {
			return &all[i], fresh
		}
	}
	return nil, fresh
}

// dependants names the features declaring this id in needs:.
//
// Reported rather than refused: a feature that will not be built is exactly when you want
// to know who was waiting on it, and refusing would leave the dropped doc stuck open.
// Nothing here edits them — what replaces a dropped plan is a judgement the kit does not
// have — but leaving it unsaid is how they got stranded: `audit` reported `needs-unknown`
// afterwards and `next` went on promising a wait that can never end.
func dependants(r *Repo, id string) []string {
	var out []string
	for _, f := range r.Features {
		if f.ID == id {
			continue
		}
		for _, need := range f.Needs {
			if need == id {
				out = append(out, f.Name())
				break
			}
		}
	}
	return out
}

// appendLog puts an entry in `## Log`, creating the section when a doc predates it.
// `drop` is the one command that writes a Log entry, because retiring a feature is a
// change to the plan that nothing else records.
func appendLog(body, entry string) string {
	if logged, ok := AppendToSection(body, "Log", entry); ok {
		return logged
	}
	return strings.TrimRight(body, "\n") + "\n\n## Log\n" + entry + "\n"
}

// roundIDs lists the ids whose docs a range of commits added, in id order.
func (r *Repo) roundIDs(base, tip string) []string {
	dir := "docs/features"
	if r.FeaturesDir != "" {
		dir = r.Rel(r.FeaturesDir)
	}
	out, err := r.gitRun("log", "--diff-filter=A", "--name-only", "-z", "--format=", base+".."+tip, "--", dir+"/")
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var ids []string
	for _, path := range gitPaths(out) {
		if m := idPrefixRe.FindStringSubmatch(filepath.Base(path)); m != nil && !seen[m[1]] {
			seen[m[1]] = true
			ids = append(ids, m[1])
		}
	}
	sort.Strings(ids)
	return ids
}

// retireUnheld records why on every open reservation among ids whose doc no branch holds,
// and answers the ids it retired. Best effort: an id it cannot read or retire is left for
// orphan-reservation, which names the command.
func (r *Repo) retireUnheld(ids []string, why string) []string {
	remote, err := pickRemote(r)
	if err != nil || remote == "" || len(ids) == 0 {
		return nil
	}
	var retired []string
	for _, id := range ids {
		held, fresh := reservationFor(r, id)
		if !fresh || held == nil || held.Retired != "" {
			continue
		}
		if branches, err := r.DocBranches(id); err != nil || len(branches) > 0 {
			continue
		}
		if retireReservation(r, remote, held, why) == nil {
			retired = append(retired, id)
		}
	}
	return retired
}

// RoundReleased is a planning round given up before review.
type RoundReleased struct {
	Branch  string
	Tip     string   // where the round's branch pointed, so it can be restored
	Remote  string   // "" when the round was never published
	Retired []string // ids whose docs lived only on the round
}

// ReleaseRound abandons an unmerged planning round: its branch goes on both sides and the
// ids it reserved are retired with the reason, rather than left as orphans for an audit to
// report on every later run.
func ReleaseRound(r *Repo, branch, why string) (*RoundReleased, error) {
	if !strings.HasPrefix(branch, "plan/") || !safeRef(branch) {
		return nil, fmt.Errorf("%s is not a planning round", branch)
	}
	if strings.TrimSpace(why) == "" {
		return nil, fmt.Errorf("say why the round is abandoned: its ids record the reason")
	}
	if r.HeadBranch() == branch {
		return nil, fmt.Errorf("this checkout is on %s; release it from a trunk checkout", branch)
	}
	remote, err := pickRemote(r)
	if err != nil {
		return nil, err
	}
	local := r.hasRef("refs/heads/" + branch)
	tip := ""
	if local {
		tip = strings.TrimSpace(r.git("rev-parse", "refs/heads/"+branch))
	}
	remoteTip, published := "", false
	if remote != "" {
		if _, ok := r.remoteHeads(); !ok {
			return nil, fmt.Errorf("remote branches are unreadable; reconnect before releasing a round")
		}
		remoteTip, published = r.remoteTip(remote, branch)
	}
	if !local && !published {
		return nil, fmt.Errorf("no round %s here or on the remote", branch)
	}
	if tip == "" {
		tip = remoteTip
	}
	trunk := r.trunkRef()
	if trunk == "" {
		return nil, fmt.Errorf("cannot read the trunk, so the round's own docs cannot be told apart")
	}
	if r.reaches(tip, trunk) {
		return nil, fmt.Errorf("%s has merged; its docs are on the trunk — drop them with kit drop", branch)
	}
	ids := r.roundIDs(trunk, tip)
	res := &RoundReleased{Branch: branch, Tip: tip}
	if published {
		if _, err := r.gitRun("push", "--porcelain", "--force-with-lease=refs/heads/"+branch+":"+remoteTip, remote, ":refs/heads/"+branch); err != nil {
			return nil, err
		}
		res.Remote = remote
	}
	if local {
		if _, err := r.gitRun("branch", "-D", branch); err != nil {
			return nil, fmt.Errorf("%s is gone from %s but not from here: %w", branch, remote, err)
		}
	}
	fresh, err := Open(r.Root)
	if err != nil {
		return res, err
	}
	res.Retired = fresh.retireUnheld(ids, "round "+branch+" abandoned: "+why)
	return res, nil
}

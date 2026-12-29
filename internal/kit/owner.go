package kit

import (
	"fmt"
	"os"
	"strings"
)

// A claim belongs to the agent named at acquisition (0100). The name is self-asserted:
// it keeps honest agents sharing a clone out of each other's claims and proves nothing.

// ActorEnv names the agent running kit. Unset or empty, kit binds a claim to the clone
// that made it, as it did before actors existed.
const ActorEnv = "KIT_ACTOR"

// CodeNotOwner is the stable code for a claim whose recorded owner is another actor.
const CodeNotOwner = "not_owner"

// actorTrailer records the owner in the commit that creates a claim: the claim receipt,
// or the Submit that first commits a harvested doc.
const actorTrailer = "Kit-Actor: "

// Actor is the caller's name from KIT_ACTOR, "" when unset. A name that cannot be written
// as one trailer line is refused rather than trimmed into somebody else's.
func Actor() (string, error) {
	actor := os.Getenv(ActorEnv)
	if actor == "" {
		return "", nil
	}
	if strings.TrimSpace(actor) != actor || !SingleLine(actor) {
		return "", fmt.Errorf("%s=%q is not a usable name: one line, no surrounding space", ActorEnv, actor)
	}
	return actor, nil
}

// withActor appends the owner trailer to a commit message when an actor is named.
func withActor(message, actor string) string {
	if actor == "" {
		return message
	}
	return message + "\n\n" + actorTrailer + actor
}

// actorFormat prints each commit's id, subject and Kit-Actor trailer values: subjects and
// trailers only, so an unbounded walk reads no bodies.
const actorFormat = "--format=%H%x00%s%x00%(trailers:key=Kit-Actor,valueonly,separator=%x1f)%x1e"

// actorOn is the owner a commit's message records, "" when it records none.
func (r *Repo) actorOn(rev string) string {
	out, err := r.gitRun("log", "-1", actorFormat, rev)
	if err != nil {
		return ""
	}
	for _, c := range actorCommits(out) {
		return c.actor
	}
	return ""
}

type actorCommit struct{ sha, subject, actor string }

func actorCommits(out string) []actorCommit {
	var commits []actorCommit
	for _, record := range strings.Split(out, "\x1e") {
		fields := strings.SplitN(strings.TrimLeft(record, "\n"), "\x00", 3)
		if len(fields) != 3 {
			continue
		}
		actor, _, _ := strings.Cut(fields[2], "\x1f")
		commits = append(commits, actorCommit{fields[0], fields[1], strings.TrimSpace(actor)})
	}
	return commits
}

// claimCommit is the commit that created the claim on id at rev: the newest claim receipt
// for id on rev's first-parent line, or the newest Submit of id naming an actor, which is
// how a harvested claim records its owner. First-parent, so a trunk merged into the claim
// cannot lend it another feature's receipt. Unbounded by the trunk, so a claim merged into
// it as a checkpoint keeps its owner; the commits since the trunk are read first, and only
// a claim with no receipt there costs the whole line. Subjects are compared here, never
// with --grep, whose meaning user config changes. Empty when none is found, which is also
// the answer for a revision this clone cannot read.
func (r *Repo) claimCommit(id, rev string) (sha, subject, owner string) {
	if rev == "" {
		return "", "", ""
	}
	ranges := []string{rev}
	if trunk := r.trunkRef(); trunk != "" {
		ranges = []string{trunk + ".." + rev, rev}
	}
	for _, span := range ranges {
		out, err := r.gitRun("log", "--first-parent", actorFormat, span)
		if err != nil {
			return "", "", ""
		}
		for _, c := range actorCommits(out) {
			if strings.HasPrefix(c.subject, claimSubject(id)) || (c.subject == "Submit "+id && c.actor != "") {
				return c.sha, c.subject, c.actor
			}
		}
	}
	return "", "", ""
}

// claimSubject opens the subject of every claim receipt for id.
func claimSubject(id string) string { return "Kit claim " + id + " " }

// ClaimOwner is the actor that owns the claim branch on f, as this clone last saw it: ""
// for a claim made without one, made before actors existed, or that this clone cannot read.
func (r *Repo) ClaimOwner(f *Feature, branch string) string {
	_, _, owner := r.claimCommit(f.ID, r.claimProgressRev(branch))
	return owner
}

// ownedByAnother reports whether the caller and a claim's owner both name actors, and
// different ones.
func (r *Repo) ownedByAnother(owner string) bool {
	actor, err := Actor()
	return err == nil && actor != "" && owner != "" && owner != actor
}

// checkReceipt is run on the exact receipt a claim is about to reuse, so no acquisition
// can slip between the check and the reuse. Another actor's receipt is not_owner; it
// reports whether the receipt names the caller. A caller naming no actor, or a receipt
// naming none, keeps recovery bound to the clone.
func (r *Repo) checkReceipt(f *Feature, attempt, actor string) (bool, error) {
	if actor == "" {
		return false, nil
	}
	owner := r.actorOn(attempt)
	if owner != "" && owner != actor {
		return false, coded(CodeNotOwner, &NotYours{
			fmt.Sprintf("%s is claimed by %s for %s, and %s is %s", f.Name(), f.ClaimBranch(), owner, ActorEnv, actor),
			"run kit next and choose other work — the claim is that agent's, even in this clone"})
	}
	return owner == actor, nil
}

// remoteOwner reads the owner at a claim's current remote tip, fetching the tip when this
// clone lacks it. exists is false when the remote has no such branch. A remote or tip that
// cannot be read is remote_unreachable: unknown ownership is never read as none.
func (r *Repo) remoteOwner(f *Feature, remote, branch string) (owner, tip string, exists bool, err error) {
	if _, ok := r.remoteHeads(); !ok {
		return "", "", false, coded(CodeRemoteUnreachable, fmt.Errorf("the remote did not answer, so who owns %s is unknown — retry when it does", branch))
	}
	if tip, exists = r.remoteTip(remote, branch); !exists {
		return "", "", false, nil
	}
	if !r.hasObject(tip) {
		if _, ferr := r.gitRun("fetch", "--no-tags", remote, "refs/heads/"+branch); ferr != nil || !r.hasObject(tip) {
			return "", tip, true, coded(CodeRemoteUnreachable, fmt.Errorf("%s/%s could not be fetched to read its owner — retry when the remote answers: %v", remote, branch, ferr))
		}
	}
	_, _, owner = r.claimCommit(f.ID, tip)
	return owner, tip, true, nil
}

// behindRemote refuses resuming a named claim whose local branch lacks the remote tip:
// another checkout of the same actor has pushed since, and launching here would build on
// an obsolete branch. Not fast-forwarded, because the local branch may carry its own work.
func (r *Repo) behindRemote(f *Feature, remote, tip string) error {
	branch := f.ClaimBranch()
	if !r.hasRef("refs/heads/"+branch) || r.reaches(tip, "refs/heads/"+branch) {
		return nil
	}
	return fmt.Errorf("%s here does not contain %s/%s — another checkout of this claim pushed since\n"+
		"merge %s/%s into it, preserving any local work, then retry kit start %s", branch, remote, branch, remote, branch, f.ID)
}

// adoptOwnClaim resumes, from a clone holding no receipt, a claim whose receipt names the
// caller: a worker restarted on another machine picks its claim back up. The branch and
// worktree come from the remote tip, and the receipt found there becomes this clone's, so
// every later command treats the claim as one this clone made. Anything else falls
// through to the ordinary claim, which reports the branch as somebody else's.
func (r *Repo) adoptOwnClaim(f *Feature, remote, actor string) (*Claimed, bool, error) {
	if remote == "" || actor == "" || r.attempt(f.ID) != "" {
		return nil, false, nil
	}
	branch := f.ClaimBranch()
	tip, exists := r.remoteTip(remote, branch)
	if !exists {
		return nil, false, nil
	}
	if !r.hasObject(tip) {
		// Unread, the owner is unknown, and reporting the claim as somebody else's would
		// send its owner off its own work.
		if _, err := r.gitRun("fetch", "--no-tags", remote, "refs/heads/"+branch); err != nil {
			return nil, true, coded(CodeRemoteUnreachable, fmt.Errorf("%s could not be fetched to read its owner — retry kit start %s: %w", branch, f.ID, err))
		}
	}
	receipt, subject, owner := r.claimCommit(f.ID, tip)
	if owner != actor || !strings.HasPrefix(subject, claimSubject(f.ID)) {
		return nil, false, nil
	}
	local := "refs/heads/" + branch
	if r.hasRef(local) {
		if !r.reaches(tip, local) {
			return nil, true, fmt.Errorf("%s here is not ahead of %s/%s — preserve its work and reconcile it with the remote before resuming", branch, remote, branch)
		}
	} else if _, err := r.gitRun("branch", branch, tip); err != nil {
		return nil, true, err
	}
	for _, claim := range r.Claims(f.ID) {
		if claim != branch {
			return nil, true, fmt.Errorf("%s also claims %s — settle the split claim before resuming", claim, f.ID)
		}
	}
	if _, err := r.gitRun("update-ref", attemptRef(f.ID), receipt, ""); err != nil {
		return nil, true, fmt.Errorf("another local claim attempt started — retry kit start %s: %w", f.ID, err)
	}
	r.trackOwnBranch(branch, remote)
	res, err := r.finishClaim(branch, remote)
	return res, true, err
}

// refuseNotOwner stops a kit write on a claim whose recorded owner is another actor.
// A caller naming no actor, and a claim recording none, keep the rules each command
// already has.
func (r *Repo) refuseNotOwner(f *Feature, branch, verb string) error {
	actor, err := Actor()
	if err != nil || actor == "" {
		return err
	}
	remote, err := pickRemote(r)
	if err != nil {
		return err
	}
	owner, exists := "", false
	// The remote tip decides: a stale local copy may predate the claim somebody holds now.
	if remote != "" {
		if owner, _, exists, err = r.remoteOwner(f, remote, branch); err != nil {
			return err
		}
	}
	if !exists {
		owner = r.ClaimOwner(f, branch)
	}
	if owner != "" && owner != actor {
		return coded(CodeNotOwner, fmt.Errorf("%s is claimed by %s for %s, and %s is %s — only its owner may %s it\n"+
			"leave it to that agent; a worker that died is restarted under its own name",
			f.Name(), branch, owner, ActorEnv, actor, verb))
	}
	return nil
}

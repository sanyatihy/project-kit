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

// actorOn is the owner a commit's message records, "" when it records none.
func (r *Repo) actorOn(rev string) string {
	out, err := r.gitRun("log", "-1", "--format=%B", rev)
	if err != nil {
		return ""
	}
	return actorIn(out)
}

// actorIn reads the owner trailer from a message here rather than with %(trailers), whose
// reading follows the user's trailer.* config.
func actorIn(message string) string {
	for _, line := range strings.Split(message, "\n") {
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), actorTrailer); ok {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// receipt is the commit that created a claim and the owner it records.
type receipt struct{ sha, subject, owner string }

// receiptAt finds the commit that created the claim on id at rev: the newest claim receipt
// for id in rev's whole ancestry, or the newest Submit of id naming an actor, which is how
// a harvested claim records its owner. Topological order, because a re-acquisition always
// descends from any older receipt, and the whole ancestry, because a checkpoint merge and
// the fast-forward after it leave the receipt off the claim's first-parent line. Commits
// since the trunk are read first; only a claim with no receipt there costs the rest.
// Subjects are compared here, never with --grep, whose meaning user config changes.
//
// found is false for a claim with no receipt: made before actors existed, or a harvest not
// yet published. An error means the owner is unknown — a tip this clone has not fetched,
// or a shallow history that may end before the receipt — which is never the same as none.
func (r *Repo) receiptAt(id, rev string) (rc receipt, found bool, err error) {
	if rev == "" || !r.hasObject(rev) {
		return receipt{}, false, fmt.Errorf("the claim's tip is not in this clone, so its owner is unknown — run git fetch, then retry; %s", keepActor)
	}
	ranges := []string{rev}
	if trunk := r.trunkRef(); trunk != "" {
		ranges = []string{trunk + ".." + rev, rev}
	}
	for _, span := range ranges {
		out, err := r.gitRun("log", "--topo-order", "--format=%x1e%H%x00%B", span)
		if err != nil {
			return receipt{}, false, fmt.Errorf("the claim's history cannot be read, so its owner is unknown: %w", err)
		}
		for _, record := range strings.Split(out, "\x1e") {
			sha, message, ok := strings.Cut(record, "\x00")
			if !ok {
				continue
			}
			subject, _, _ := strings.Cut(strings.TrimSpace(message), "\n")
			owner := actorIn(message)
			if strings.HasPrefix(subject, claimSubject(id)) || (subject == "Submit "+id && owner != "") {
				return receipt{strings.TrimSpace(sha), subject, owner}, true, nil
			}
		}
	}
	if strings.TrimSpace(r.git("rev-parse", "--is-shallow-repository")) == "true" {
		return receipt{}, false, fmt.Errorf("this clone is shallow and the history it has holds no receipt for %s, so the claim's owner is unknown — run git fetch --unshallow, then retry; %s", id, keepActor)
	}
	return receipt{}, false, nil
}

// ownerAt is the owner receiptAt reads: "" with no error for a claim recording none.
func (r *Repo) ownerAt(id, rev string) (string, error) {
	rc, _, err := r.receiptAt(id, rev)
	return rc.owner, err
}

// claimSubject opens the subject of every claim receipt for id.
func claimSubject(id string) string { return "Kit claim " + id + " " }

// ClaimOwner is the actor that owns the claim branch on f, as this clone last saw it: ""
// for a claim made without one, made before actors existed, or whose owner is unknown here.
func (r *Repo) ClaimOwner(f *Feature, branch string) string {
	owner, _ := r.ownerAt(f.ID, r.claimProgressRev(branch))
	return owner
}

// keepActor is said wherever an agent meets a claim it may not act on: the name is the
// one whoever started the agent gave it.
const keepActor = "never change " + ActorEnv + " to get past this — it is set by whoever started you"

// leaveIt tells the agent meeting another's claim to leave it, and leaves a dead owner to
// the orchestrator that runs it.
func leaveIt(owner string) string {
	who := owner + "'s"
	if owner == "" {
		who = "an agent's that named no " + ActorEnv
	}
	return "leave it — the claim is " + who + "; never change " + ActorEnv + " to take it over.\n" +
		"  If that agent died, restarting it under its own name is the orchestrator's job, not yours"
}

// ownerRefusal is the one ownership decision: nil when the caller may treat a claim as its
// own, given the owner read for it and whether that read failed. A caller naming no actor
// always may, which is how kit behaved before actors existed. A named caller may not take
// another actor's claim, nor one whose owner is unknown.
func ownerRefusal(actor, owner string, unknown error) error {
	switch {
	case actor == "":
		return nil
	case unknown != nil:
		return unknown
	case owner != "" && owner != actor:
		return coded(CodeNotOwner, fmt.Errorf("it records %s, and %s is %s", owner, ActorEnv, actor))
	}
	return nil
}

// yoursOnBoard is heldBy's verdict alone, which costs nothing for a caller naming no actor.
func (r *Repo) yoursOnBoard(f *Feature, branch string) bool {
	if os.Getenv(ActorEnv) == "" {
		return true
	}
	_, yours, _ := r.heldBy(f, branch)
	return yours
}

// heldBy is how the board decides a claim: the owner it reads, and whether the caller may
// count the claim as its own. why says what to do when the owner is unknown.
func (r *Repo) heldBy(f *Feature, branch string) (owner string, yours bool, why string) {
	owner, unknown := r.ownerAt(f.ID, r.claimProgressRev(branch))
	actor, err := Actor()
	if err != nil {
		return owner, false, err.Error()
	}
	if refusal := ownerRefusal(actor, owner, unknown); refusal != nil {
		if unknown != nil {
			why = unknown.Error()
		}
		return owner, false, why
	}
	return owner, true, ""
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
	if ownerRefusal(actor, owner, nil) != nil {
		return false, coded(CodeNotOwner, &NotYours{
			fmt.Sprintf("%s is claimed by %s for %s, and %s is %s", f.Name(), f.ClaimBranch(), owner, ActorEnv, actor),
			leaveIt(owner) + "\n  run kit next and choose other work"})
	}
	return owner == actor, nil
}

// remoteOwner reads the owner at a claim's current remote tip, fetching the tip when this
// clone lacks it. exists is false when the remote has no such branch. A remote or tip that
// cannot be read is remote_unreachable: unknown ownership is never read as none.
func (r *Repo) remoteOwner(f *Feature, remote, branch string) (owner, tip string, exists bool, err error) {
	if _, ok := r.remoteHeads(); !ok {
		return "", "", false, coded(CodeRemoteUnreachable, fmt.Errorf("the remote did not answer, so who owns %s is unknown — retry when it does; %s", branch, keepActor))
	}
	if tip, exists = r.remoteTip(remote, branch); !exists {
		return "", "", false, nil
	}
	if !r.hasObject(tip) {
		if _, ferr := r.gitRun("fetch", "--no-tags", remote, "refs/heads/"+branch); ferr != nil || !r.hasObject(tip) {
			return "", tip, true, coded(CodeRemoteUnreachable, fmt.Errorf("%s/%s could not be fetched to read its owner — retry when the remote answers; %s: %v", remote, branch, keepActor, ferr))
		}
	}
	if owner, err = r.ownerAt(f.ID, tip); err != nil {
		return "", tip, true, err
	}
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
	rc, _, err := r.receiptAt(f.ID, tip)
	if err != nil {
		return nil, true, err
	}
	if rc.owner != actor || !strings.HasPrefix(rc.subject, claimSubject(f.ID)) {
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
	if _, err := r.gitRun("update-ref", attemptRef(f.ID), rc.sha, ""); err != nil {
		return nil, true, fmt.Errorf("another local claim attempt started — retry kit start %s: %w", f.ID, err)
	}
	r.trackOwnBranch(branch, remote)
	res, err := r.finishClaim(branch, remote)
	return res, true, err
}

// refuseNotOwner stops a kit write on a claim that is not the caller's, before anything
// is touched. Every copy of the claim this command could act on is read: the remote tip,
// which a stale local copy may predate, and this clone's branch and receipt, which a
// release would delete. A named caller must own all of them; a caller naming no actor, and
// a claim recording none, keep the rules each command already has.
func (r *Repo) refuseNotOwner(f *Feature, branch, verb string) error {
	actor, err := Actor()
	if err != nil || actor == "" {
		return err
	}
	remote, err := pickRemote(r)
	if err != nil {
		return err
	}
	type reading struct {
		owner   string
		unknown error
	}
	var readings []reading
	if remote != "" {
		owner, _, exists, err := r.remoteOwner(f, remote, branch)
		if err != nil {
			return err
		}
		if exists {
			readings = append(readings, reading{owner, nil})
		}
	}
	if r.hasRef("refs/heads/" + branch) {
		owner, unknown := r.ownerAt(f.ID, "refs/heads/"+branch)
		readings = append(readings, reading{owner, unknown})
	}
	if attempt := r.attempt(f.ID); attempt != "" && branch == f.ClaimBranch() {
		readings = append(readings, reading{r.actorOn(attempt), nil})
	}
	for _, read := range readings {
		if refusal := ownerRefusal(actor, read.owner, read.unknown); refusal != nil {
			if read.unknown != nil {
				return fmt.Errorf("%s is claimed by %s and only its owner may %s it, which is unknown here: %w", f.Name(), branch, verb, refusal)
			}
			return fmt.Errorf("%s is claimed by %s and only its owner may %s it: %w\n%s",
				f.Name(), branch, verb, refusal, leaveIt(read.owner))
		}
	}
	return nil
}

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
	message, err := r.gitRun("log", "-1", "--format=%B", rev)
	if err != nil {
		return ""
	}
	return actorIn(message)
}

func actorIn(message string) string {
	for _, line := range strings.Split(message, "\n") {
		if value, ok := strings.CutPrefix(strings.TrimSpace(line), actorTrailer); ok {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// claimCommit is the commit that created the claim on id at rev: the oldest commit on
// rev's first-parent line since the trunk whose subject is the claim receipt or the Submit
// of that id. First-parent, so a trunk merged into the claim cannot lend it another
// feature's receipt. Empty when none is found, which is also the answer for a revision
// this clone cannot read.
func (r *Repo) claimCommit(id, rev string) (sha, subject, owner string) {
	trunk := r.trunkRef()
	if trunk == "" || rev == "" {
		return "", "", ""
	}
	out, err := r.gitRun("log", "--first-parent", "--reverse", "--format=%x1e%H%x00%B", trunk+".."+rev)
	if err != nil {
		return "", "", ""
	}
	for _, record := range strings.Split(out, "\x1e") {
		sha, message, found := strings.Cut(record, "\x00")
		if !found {
			continue
		}
		subject, _, _ := strings.Cut(strings.TrimSpace(message), "\n")
		if strings.HasPrefix(subject, claimSubject(id)) || subject == "Submit "+id {
			return strings.TrimSpace(sha), subject, actorIn(message)
		}
	}
	return "", "", ""
}

// claimSubject opens the subject of every claim receipt for id.
func claimSubject(id string) string { return "Kit claim " + id + " " }

// ClaimOwner is the actor that owns the claim branch on f, "" for a claim made without
// one, made before actors existed, or that this clone cannot read.
func (r *Repo) ClaimOwner(f *Feature, branch string) string {
	rev := r.claimProgressRev(branch)
	if sha, _, owner := r.claimCommit(f.ID, rev); sha != "" {
		return owner
	}
	// A claim merged into the trunk as a checkpoint has its receipt there, out of reach
	// of the walk above; the clone that made it still holds the receipt.
	if branch == f.ClaimBranch() {
		if attempt := r.attempt(f.ID); attempt != "" && rev != "" && r.reaches(attempt, rev) {
			return r.actorOn(attempt)
		}
	}
	return ""
}

package main

import (
	"errors"
	"fmt"

	"github.com/sanyatihy/project-kit/internal/kit"
)

// startOutcome is `kit start <id> --json`, one object for every outcome. Acquisition and
// readiness are separate facts: a won claim whose worktree failed is still won, and
// checkout_ready false tells a dispatcher not to launch an agent there.
type startOutcome struct {
	Outcome       string `json:"outcome"` // won, recovered, not_yours or refused
	ID            string `json:"id"`
	Branch        string `json:"branch"`
	Worktree      string `json:"worktree"`
	CheckoutReady bool   `json:"checkout_ready"`
	Code          string `json:"code,omitempty"`
	Fix           string `json:"fix,omitempty"`
}

// startJSON claims one feature and prints its outcome. The exit codes are the prose
// command's: 0 the claim is held, 1 it is not yours, 2 the command could not run.
func startJSON(arg string) int {
	out := startOutcome{ID: arg}
	repo, err := kit.Open(kit.ProjectRoot("."))
	if err != nil {
		return out.refused(err)
	}
	id, err := kit.ResolveID(repo, arg)
	if err != nil {
		return out.refused(err)
	}
	out.ID = id
	claimed, err := kit.ClaimFeature(repo, id)
	if err != nil {
		var taken *kit.NotYours
		if errors.As(err, &taken) {
			out.Outcome, out.Code, out.Fix = "not_yours", "other", taken.Why+" — "+taken.Then
			return out.print(1)
		}
		return out.refused(err)
	}
	out.Outcome = "won"
	if claimed.Recovered {
		out.Outcome = "recovered"
	}
	out.Branch, out.Worktree = claimed.Branch, claimed.Worktree
	out.CheckoutReady = claimed.WorktreeErr == nil
	if claimed.WorktreeErr != nil {
		out.Code = "other"
		out.Fix = fmt.Sprintf("the claim is yours, but its worktree could not be made: %v — make it at %s and work there", claimed.WorktreeErr, claimed.Worktree)
	}
	return out.print(0)
}

func (o startOutcome) refused(err error) int {
	o.Outcome, o.Code, o.Fix = "refused", "other", err.Error()
	return o.print(2)
}

func (o startOutcome) print(code int) int {
	if emit(o) != 0 {
		return 2
	}
	return code
}

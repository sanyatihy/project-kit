package kit

import (
	"context"
	"errors"
	"os"
	"strings"
)

// The stable failure codes of `start --json` and `finish --json`. A code exists only where
// a caller acts differently on it; every other failure is CodeOther, and its wording is
// not an interface.
const (
	CodeClaimed                = "claimed"                 // another claimant holds the feature
	CodeStaleCheckout          = "stale_checkout"          // this trunk checkout differs from the published trunk
	CodeRemoteUnreachable      = "remote_unreachable"      // the remote did not answer
	CodePublicationUnconfirmed = "publication_unconfirmed" // a push was sent and its outcome is unknown
	CodeOther                  = "other"
)

// codedError attaches a stable code to an error without changing its message.
type codedError struct {
	code string
	err  error
}

func (e *codedError) Error() string { return e.err.Error() }
func (e *codedError) Unwrap() error { return e.err }

func coded(code string, err error) error {
	if err == nil {
		return nil
	}
	return &codedError{code, err}
}

// ErrorCode is the stable code an error carries, and CodeOther when it carries none.
func ErrorCode(err error) string {
	var c *codedError
	if errors.As(err, &c) {
		return c.code
	}
	return CodeOther
}

// The publication states of a failed finish, for the candidate it would hand off.
const (
	PublicationConfirmed    = "confirmed"
	PublicationUnconfirmed  = "unconfirmed"
	PublicationNotAttempted = "not_attempted"
)

// publicationError records the candidate a finish checked or pushed, and how far its
// publication got, where HEAD at the failure could name another commit.
type publicationError struct {
	state, candidate string
	err              error
}

func (e *publicationError) Error() string { return e.err.Error() }
func (e *publicationError) Unwrap() error { return e.err }

// FinishFailure says what a failed finish left behind: the candidate it checked or
// pushed, and whether that push is confirmed, unconfirmed or was never attempted.
func FinishFailure(r *Repo, err error) (candidate, publication string) {
	var p *publicationError
	if errors.As(err, &p) {
		return p.candidate, p.state
	}
	return strings.TrimSpace(r.git("rev-parse", "HEAD")), PublicationNotAttempted
}

// foundationCode classifies foundationProblem's answer: a remote that did not answer, a
// trunk checkout that differs from the published trunk, or anything else.
func (r *Repo) foundationCode() string {
	if len(r.remotes()) > 0 {
		if _, ok := r.remoteHeads(); !ok {
			return CodeRemoteUnreachable
		}
	}
	if branch := r.HeadBranch(); (branch == "" || r.isTrunk(branch)) && r.integrationRef() != "" {
		return CodeStaleCheckout
	}
	return CodeOther
}

// CheckoutReady reports whether path is an existing checkout of branch. Git keeps the
// registration of a worktree whose directory was moved or deleted, and that is nowhere an
// agent can work.
func (r *Repo) CheckoutReady(branch, path string) bool {
	if info, err := os.Stat(path); err != nil || !info.IsDir() || r.worktreeBranch(path) != branch {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	out, err := gitCommand(ctx, path, "symbolic-ref", "--quiet", "--short", "HEAD").Output()
	return err == nil && strings.TrimSpace(string(out)) == branch
}

// remoteAnswers refuses a claim while a configured remote does not answer. Integration and
// ownership are then unknown, so an unmet need or a foreign claim read from local state
// must not reach the caller as "not yours": that tells it to abandon work it may hold.
func (r *Repo) remoteAnswers() error {
	if len(r.remotes()) == 0 {
		return nil
	}
	if _, ok := r.remoteHeads(); !ok {
		return coded(CodeRemoteUnreachable, errors.New("the remote did not answer, so the published trunk and its claims are unknown — reconnect, run git fetch, then retry"))
	}
	return nil
}

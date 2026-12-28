package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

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
			out.Outcome, out.Code, out.Fix = "not_yours", kit.ErrorCode(err), taken.Why+" — "+taken.Then
			return out.print(1)
		}
		return out.refused(err)
	}
	out.Outcome = "won"
	if claimed.Recovered {
		out.Outcome = "recovered"
	}
	out.Branch, out.Worktree = claimed.Branch, claimed.Worktree
	out.CheckoutReady = claimed.WorktreeErr == nil && repo.CheckoutReady(claimed.Branch, claimed.Worktree)
	switch {
	case claimed.WorktreeErr != nil:
		out.Code = kit.CodeOther
		out.Fix = fmt.Sprintf("the claim is yours, but its worktree could not be made: %v — make it at %s and work there", claimed.WorktreeErr, claimed.Worktree)
	case !out.CheckoutReady:
		out.Code = kit.CodeOther
		out.Fix = fmt.Sprintf("the claim is yours, but %s is not a checkout of %s — if its directory was moved or deleted, run git worktree prune, then retry kit start %s", claimed.Worktree, claimed.Branch, id)
	}
	return out.print(0)
}

func (o startOutcome) refused(err error) int {
	o.Outcome, o.Code, o.Fix = "refused", kit.ErrorCode(err), err.Error()
	return o.print(2)
}

func (o startOutcome) print(code int) int {
	if emit(o) != 0 {
		return 2
	}
	return code
}

// finishFailure is `kit finish --json` when it fails: what landed, so a dispatcher knows
// whether review can already see the candidate.
type finishFailure struct {
	Code        string `json:"code"`
	Fix         string `json:"fix"`
	Candidate   string `json:"candidate"`
	Publication string `json:"publication"` // confirmed, unconfirmed or not_attempted
}

func finishFailedJSON(r *kit.Repo, err error) int {
	out := finishFailure{Code: kit.ErrorCode(err), Fix: err.Error(), Publication: kit.PublicationNotAttempted}
	if r != nil {
		out.Candidate, out.Publication = kit.FinishFailure(r, err)
	}
	emit(out)
	return 2
}

// jsonMode reports whether a command's own arguments ask for --json, so that a usage
// failure answers in JSON too. It parses a throwaway copy of the command's flags, naming
// those that take a value, so `--work --json` is a work outcome and `--json=false` is
// prose. Only when parsing fails does it scan, skipping each value flag's argument. An
// explicit help flag stays prose.
func jsonMode(args []string, valueFlags ...string) bool {
	if slices.ContainsFunc(args, isHelpFlag) {
		return false
	}
	fs := flag.NewFlagSet("", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	want := fs.Bool("json", false, "")
	for _, name := range valueFlags {
		fs.String(name, "", "")
	}
	if _, err := parseJSONArgs(fs, args); err == nil {
		return *want
	}
	on := false
	for i := 0; i < len(args); i++ {
		if args[i] == "--" {
			break
		}
		if !strings.HasPrefix(args[i], "-") {
			continue
		}
		name, value, hasValue := strings.Cut(strings.TrimLeft(args[i], "-"), "=")
		switch {
		case slices.Contains(valueFlags, name) && !hasValue:
			i++
		case name == "json" && !hasValue:
			on = true
		case name == "json":
			on, _ = strconv.ParseBool(value)
		}
	}
	return on
}

// parseJSONArgs is parseArgs that returns a bad flag instead of printing usage and exiting.
func parseJSONArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	fs.Init(fs.Name(), flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return positional, err
		}
		if fs.NArg() == 0 {
			return positional, nil
		}
		positional = append(positional, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

func usageError(err error, usage string) error {
	if err != nil {
		return fmt.Errorf("%w; usage: %s", err, usage)
	}
	return errors.New("usage: " + usage)
}

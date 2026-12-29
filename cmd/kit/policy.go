package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/sanyatihy/project-kit/internal/kit"
)

// gateCommand is the one place the trunk's policy is enforced, before any command runs.
// refused is true when the command must not run, and code is then its exit status.
func gateCommand(cmd string, args []string) (code int, refused bool) {
	before := args
	if cmd == "finish" {
		if i := slices.Index(args, "--"); i >= 0 {
			before = args[:i]
		}
	}
	// Asking how a command works is never a write.
	if helpOnly(cmd, before) {
		return 0, false
	}
	op, positional := cmd, ""
	if cmd == "start" {
		op, positional = startOp(args)
	}
	if !kit.Gated(op) {
		return 0, false
	}
	repo, err := kit.Open(kit.ProjectRoot("."))
	if err != nil {
		return 0, false // the command itself reports what cannot be opened
	}
	err = kit.Authorize(repo, op, os.Getenv(kit.RoleEnv))
	if err == nil {
		if cmd == "start" {
			warnReview(repo)
		}
		return 0, false
	}
	switch {
	case cmd == "start" && jsonMode(args, "plan", "work"):
		return startOutcome{ID: positional}.refused(err), true
	case cmd == "finish" && jsonMode(before):
		return finishFailedJSON(repo, err), true
	}
	fmt.Fprintf(os.Stderr, "kit %s: refused (%s): %v\n", cmd, kit.ErrorCode(err), err)
	return 2, true
}

// gatedFlags are each gated command's own flags, split by whether they take a value,
// so helpOnly parses arguments exactly as the command will.
var gatedFlags = map[string]struct{ bools, values []string }{
	"start":   {[]string{"json"}, []string{"plan", "work"}},
	"finish":  {[]string{"json"}, nil},
	"drop":    {[]string{"reservation"}, nil},
	"release": {[]string{"discard"}, nil},
	"reopen":  {[]string{"repair"}, nil},
	"harvest": {nil, []string{"box", "nothing"}},
}

// helpOnly reports whether the command would only print its help: its own parse meets a
// help flag as a flag, never as a flag's value or as an argument after `--`. Anything
// else is gated, including arguments the command then rejects.
func helpOnly(cmd string, args []string) bool {
	if cmd == "new" {
		// runNew's own rule: a help flag before any other dash argument.
		for _, a := range args {
			if isHelpFlag(a) {
				return true
			}
			if strings.HasPrefix(a, "-") {
				return false
			}
		}
		return false
	}
	fs := flag.NewFlagSet("", flag.ContinueOnError)
	for _, name := range gatedFlags[cmd].bools {
		fs.Bool(name, false, "")
	}
	for _, name := range gatedFlags[cmd].values {
		fs.String(name, "", "")
	}
	_, err := parseJSONArgs(fs, args)
	return errors.Is(err, flag.ErrHelp)
}

// startOp is the operation `kit start` would perform with these arguments: plan, work or
// claim. A usage error is left ungated; the command refuses it on its own.
func startOp(args []string) (op, positional string) {
	fs := flag.NewFlagSet("", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	plan := fs.String("plan", "", "")
	work := fs.String("work", "", "")
	fs.Bool("json", false, "")
	rest, err := parseJSONArgs(fs, args)
	switch {
	case err != nil:
		return "", ""
	case *plan != "":
		return "start --plan", ""
	case *work != "":
		return "start --work", ""
	}
	if len(rest) > 0 {
		positional = rest[0]
	}
	return "start", positional
}

// warnReview tells an agent starting work that review is full or its room unknown. It
// refuses nothing: the cap is advice, and admission belongs to the orchestrator.
func warnReview(repo *kit.Repo) {
	if c := kit.ReviewState(repo); c != nil && c.State != kit.ReviewRoom {
		fmt.Fprintf(os.Stderr, "kit start: warning — %s; kit next says wait while review is full\n", c.Advice())
	}
}

// printReviewCap is the board's line for the review queue, when the trunk has a policy.
func printReviewCap(c *kit.ReviewCap) {
	switch {
	case c == nil:
	case c.State == kit.ReviewUnknown:
		fmt.Printf("\n  review: unknown — %s\n", c.Why)
	default:
		fmt.Printf("\n  review: %d awaiting, %d review slots (%s)\n", c.Awaiting, c.Slots, c.State)
	}
}

package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/sanyatihy/project-kit/internal/kit"
)

// gatedOps names the role-gated operation each write command performs. Commands absent
// here — init, next, audit, help, version — are never gated.
var gatedOps = map[string]string{
	"claim": "claim", "new": "new", "harvest": "harvest", "release": "release",
	"drop": "drop", "park": "park", "activate": "activate", "reopen": "reopen",
	"block": "block", "pause": "pause", "submit": "submit", "finish": "finish",
}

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
	if slices.ContainsFunc(before, isHelpFlag) {
		return 0, false
	}
	op, positional := gatedOps[cmd], ""
	if cmd == "start" {
		op, positional = startOp(args)
	}
	if op == "" {
		return 0, false
	}
	repo, err := kit.Open(kit.ProjectRoot("."))
	if err != nil {
		return 0, false // the command itself reports what cannot be opened
	}
	err = kit.Authorize(repo, op)
	if err == nil {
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

---
id: 0092
title: Every kind of work starts in its own worktree from the published trunk
status: Draft
created: 2026-12-01
submitted:
needs:
---

## Problem

`kit start <id>` gives a claim its own worktree, but `--work` and `--plan` switch the
checkout they run in and refuse any HEAD that is not the trunk. A detached HEAD is refused
with an empty branch name. Three projects got sibling checkouts built with raw
`git worktree add`, and one feature lost its recorded intent that way.

## Non-goals

- Removing in-place starts for an empty repository. The first PR carries setup files from
  the checkout they were written in.
- Cleaning up custom checkouts. `release` already preserves them.

## Design

- **Worktree for every route.** `--work` and `--plan` create `.worktrees/<branch>` the way a
  claim does, and print the checkout to enter. The invoking checkout is untouched.
  Rejected: relaxing the trunk check in place, which still moves a shared checkout under
  another agent.
- **Base is the published trunk.** The new branch starts at the fetched remote trunk, not
  the local HEAD, so a stale or detached invoking checkout does not matter. Without a
  remote, the local trunk is the base.
- **Resuming.** Re-running the same start returns the existing worktree, keeping the 0078
  retry guarantee.
- **Refusal text.** Any refusal names the branch or state it found; "detached HEAD" is said
  as such.
- **Harvest upstream.** A harvest rename sets the upstream to `<remote>/<new branch>`.
  Today it keeps the old one, usually `main`, so a bare pull merges the trunk in.

Files: `internal/kit/start.go`, `internal/kit/claim.go`, `internal/kit/harvest.go`,
`cmd/kit/conformance_start_test.go`, `templates/AGENTS-section.md`, `docs/TECH.md`.

## Tasks

- [ ] kit start --work and --plan create a worktree from the published trunk, from any checkout state, and re-running returns it
- [ ] Start refusals name the state they found, including a detached HEAD
- [ ] Harvest sets the renamed branch's upstream to its own remote branch
- [ ] The protocol, help and TECH say every route works in the worktree it prints

## Log

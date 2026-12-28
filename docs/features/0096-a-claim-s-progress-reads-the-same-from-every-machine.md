---
id: 0096
title: A claim's progress reads the same from every machine
status: Draft
created: 2026-12-27
submitted:
needs:
---

## Problem

A claim is pushed once, carrying only its doc. After that, the work stays local until
review. `stalled`, `Moved` and the board's task count are true only on the machine holding
the claim. Seen from anywhere else, a dead agent and a busy one look the same. The
backlog's trigger, "a second machine joins", has fired: the operator is adding an
orchestrator that dispatches agents to a second Mac and a GB10. It decides from
`kit next --json` read on a machine other than the worker's.

## Non-goals

- Fetching from `next` or `audit`. Both stay read-only. A fetch writes refs and objects,
  and the operator or the orchestrator runs it.
- Leases, expiry or automatic release of a quiet claim. Kit reports liveness. Whether to
  reclaim is the orchestrator's decision or the human's.
- Process liveness. An orchestrator watches its own sessions; kit's liveness is the
  claim's, as git records it.
- A heartbeat finer than one push per Tasks box. A box is the unit of progress the doc
  already counts.

## Design

- **The push is the heartbeat.** The protocol makes the box commit a push: "tick it in the
  commit implementing it, then `git push`". `kit start` sets the claim branch's upstream,
  so a bare `git push` is right in every claim worktree.
  Rejected:
  - a `post-commit` hook. Hooks are per clone and unversioned, and they run inside an
    agent's sandbox, which may have no network.
  - a new `kit tick` command. It adds a verb to do what git already does.
- **Kit enforces the push by noticing a missing one.** On the claim's own checkout,
  `kit next` names the push as the next action when the local branch carries box commits
  that the remote branch lacks. `audit` reports `claim-unpushed` (Medium) on that
  checkout. Only the holder can see unpushed work, and the holder is the one who can fix
  it.
- **Age is read from the remote tip.** `stalled` and `Moved` read the date of the commit
  the remote branch points at (`claimRev` already prefers the remote tip). This reverses
  0081's choice of the local head: a local head carrying more than the remote is now
  `claim-unpushed`, not progress.
- **Unknown is reported, not hidden.** A remote tip this clone cannot read (never fetched)
  makes the item read `liveness: "unknown"`, with the fix `git fetch`. Before, it was
  silent, which looks exactly like a live agent.
- **One field for a script.** Items in `yours` and `taken` gain
  `liveness: live | stalled | paused | unknown`. `stalled` uses the existing
  `StalledDays`. A script uses this field and does not recompute it from `moved`.
- **Degrades without a remote.** With `--offline`, or with no remote, liveness comes from
  the local branch as it does today. The item reads `unknown` from any other checkout.
- **Files:** `internal/kit/audit.go`, `internal/kit/next.go`, `internal/kit/claims.go`,
  `internal/kit/claim.go`, `internal/kit/action.go`, `templates/AGENTS-section.md`,
  `docs/TECH.md`.

## Tasks

- [ ] `kit start` sets the claim branch's upstream, and a bare `git push` from the claim worktree updates the claim
- [ ] the work protocol pushes each box commit, and `kit init` refreshes it in adopting projects
- [ ] `kit next` on a claim checkout with unpushed box commits names the push as its action
- [ ] `audit` reports `claim-unpushed`, registered, with conformance cases for both firing and staying quiet
- [ ] `stalled` and `moved` age a claim from its remote tip, proven by a two-clone conformance test
- [ ] `yours` and `taken` items carry `liveness`, and a never-fetched remote tip reads `unknown` with a fetch fix
- [ ] the backlog entry is gone and `docs/TECH.md` records the remote-tip rule

## Log

---
id: 0097
title: A script can take a feature from claim to review handoff without parsing prose
status: Submitted
created: 2026-12-27
submitted: 2026-12-28
needs:
---

## Problem

Every orchestrator shape claims features and places agents in worktrees. `next` and a
successful `finish` speak JSON; `start` and every failure speak prose. A script that
scrapes prose breaks the next time the wording improves, and wording is what kit revises
most.

## Non-goals

- The orchestrator. Kit stays one binary with no daemon (VISION).
- JSON for `start --plan`, `start --work` or commands only the worker runs, until a
  dispatcher needs them.
- Retry policy. Whether and when to retry depends on the dispatcher's deadline.

## Design

- **`kit start <id> --json`.** It prints `outcome` (`won`, `recovered`, `not_yours`,
  `refused`), `id`, `branch`, `worktree` and `checkout_ready`, and on failure `code` and
  `fix`. Exit codes stay 0, 1 and 2.
- **Acquisition and readiness are separate facts.** A won claim whose worktree failed
  still exits 0, because the claim is held. `checkout_ready: false` tells a dispatcher
  not to launch an agent.
- **Codes only where a caller acts differently.** The stable codes are `claimed`,
  `stale_checkout`, `remote_unreachable` and `publication_unconfirmed`, plus `other` with
  the human-readable diagnostic. Rejected: an exhaustive registry, which binds wording
  nobody branches on.
- **A failed finish says what landed.** `finish --json` on failure carries the candidate
  and `publication: confirmed | unconfirmed | not_attempted`, because the final audit can
  fail after the push.
- **The worktree is local to the host that ran `start`.** A dispatcher runs `start` on
  the destination host and deduplicates its own launches.
- **The contract and the boundary are written down.** `templates/compatibility.md` binds
  the new fields and codes. `kit help dispatch` gives the loop and what is not kit's:
  merges and answers are the human's through the forge, and stopping agents is the
  orchestrator's.
- **Files:** `internal/kit/start.go`, `internal/kit/claim.go`, `internal/kit/finish.go`,
  `cmd/kit/main.go`, `cmd/kit/help.go`, `templates/compatibility.md`, `README.md`.

## Tasks

- [x] `kit start <id> --json` prints the outcome object for every outcome, with exit codes unchanged
- [x] failures of `start` and `finish` carry a stable code or `other`, and a failed `finish` reports its candidate and publication state
- [x] `compatibility.md` binds the fields and codes, and `kit help dispatch` documents the loop and the boundary
- [x] a conformance test drives next, start, commit and finish through JSON alone, including a lost claim, a missing checkout, an unreachable remote and a publish followed by a failed audit
- [x] `checkout_ready` is true only for an existing checkout of the claim branch, never a stale worktree registration
- [x] A claim refuses with `remote_unreachable` before any check could answer "not yours" from local state
- [x] In JSON mode, usage and flag errors of `start` and `finish` print the failure object
- [x] A failed finish names the candidate the gate started on, even when the gate moved HEAD
- [x] The dispatch loop opens a pull request only on `published: true`, and `not_attempted` means only that this run pushed nothing
- [x] `checkout_ready` proves the checkout is this repository's, at its top level, on `refs/heads/<branch>`, comparing real paths
- [x] JSON mode is decided by real flag parsing: a value flag's argument is never read as `--json`, and `--json=false` is prose

## Log

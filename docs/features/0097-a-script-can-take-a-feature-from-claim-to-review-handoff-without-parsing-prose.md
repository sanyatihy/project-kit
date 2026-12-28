---
id: 0097
title: A script can take a feature from claim to review handoff without parsing prose
status: Draft
created: 2026-12-27
submitted:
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

- [ ] `kit start <id> --json` prints the outcome object for every outcome, with exit codes unchanged
- [ ] failures of `start` and `finish` carry a stable code or `other`, and a failed `finish` reports its candidate and publication state
- [ ] `compatibility.md` binds the fields and codes, and `kit help dispatch` documents the loop and the boundary
- [ ] a conformance test drives next, start, commit and finish through JSON alone, including a lost claim, a missing checkout, an unreachable remote and a publish followed by a failed audit

## Log

- 2026-12-28 — after external review: a failed finish reports publication certainty,
  and the guidance no longer claims a locked trunk stops every write.
- 2026-12-28 — after the third review: `retryable`, `overlaps` in `start`, the
  exhaustive registry and JSON for `--plan` and `--work` were cut or deferred.

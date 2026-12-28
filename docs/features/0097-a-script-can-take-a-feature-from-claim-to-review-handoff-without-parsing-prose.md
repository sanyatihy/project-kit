---
id: 0097
title: A script can take a feature from claim to review handoff without parsing prose
status: Draft
created: 2026-12-27
submitted:
needs:
---

## Problem

The operator is adding an orchestrator whose shape is not yet settled. It may be a
script loop, a lead agent or several tiers, but every shape claims features and places
agents in worktrees. `next` and a successful `finish` speak JSON; `start` and every
failure speak prose. A script that scrapes prose breaks the next time the wording
improves, and wording is what kit revises most.

## Non-goals

- The orchestrator. Kit stays one binary with no daemon (VISION).
- Choosing an agent, model or machine for a feature. That is the orchestrator's policy.
- `--json` on commands only the worker runs, such as `block` and `pause`, until a feature
  needs it.

## Design

- **`kit start --json`.** It prints `outcome` (`won`, `recovered`, `not_yours`,
  `refused`), `id`, `branch`, `worktree`, `checkout_ready`, `overlaps`, and on failure
  `code`, `retryable` and `fix`. Exit codes stay 0, 1 and 2. `--plan` and `--work` take it
  too.
- **Acquisition and readiness are separate facts.** A won claim whose worktree failed
  still exits 0, because the claim is held. `checkout_ready: false` tells a dispatcher
  not to launch an agent into a missing checkout.
- **Stable codes, not sentences.** Every refusal and failure gets a code from one
  registry, such as `claimed`, `stale_checkout`, `remote_unreachable` or
  `publication_unconfirmed`. `kit help dispatch` prints the registry, the way
  `kit help checks` prints audit's. `finish --json` uses the same shape on failure, with the candidate and
  `publication: confirmed | unconfirmed | not_attempted`, because a final audit can fail
  after the push has landed.
- **The worktree is local to the machine that ran `start`.** The dispatcher runs `start`
  on the destination host. The path is absolute there and meaningless anywhere else, and
  `kit help dispatch` says so.
- **The compatibility contract grows.** `templates/compatibility.md` already binds JSON
  meanings. It gains the `start` object and the code registry. A new field or code is
  compatible; renaming or repurposing one is breaking.
- **`kit help dispatch` documents the loop and what is not kit's.** Merges and answers are
  the human's, enforced by forge rulesets and CODEOWNERS. A locked trunk stops
  integration, but claim and slot refs stay writable, so stopping agents belongs to the
  orchestrator. The dispatcher deduplicates its own launches; kit refuses a second claim
  but cannot tell two launches of one actor apart.
- **Files:** `internal/kit/start.go`, `internal/kit/claim.go`, `internal/kit/finish.go`,
  `cmd/kit/main.go`, `cmd/kit/help.go`, `templates/compatibility.md`, `README.md`.

## Tasks

- [ ] `kit start --json` prints the outcome object for every outcome, with exit codes unchanged
- [ ] refusals and failures of `start` and `finish` carry a code from one registry, with `retryable` and `fix`, and a failed `finish` reports its candidate and publication state
- [ ] `compatibility.md` binds the `start` object and the code registry
- [ ] `kit help dispatch` documents the loop, the code registry and what belongs to the orchestrator and the forge
- [ ] a conformance test drives next, start, commit and finish through JSON alone, including a lost claim, a stale checkout and an unreachable remote

## Log

- 2026-12-28 — after external review: a failed finish reports publication certainty,
  and the guidance no longer claims a locked trunk stops every write.

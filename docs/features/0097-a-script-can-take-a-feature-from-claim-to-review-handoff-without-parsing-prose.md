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
agents in worktrees. `next` and
`finish` already speak JSON. `start` does not. The worktree a won claim prints, the
overlap warning and the reason for a refusal reach a script only as prose. A script that
scrapes prose breaks the next time the wording improves, and wording is what kit revises
most.

## Non-goals

- The orchestrator itself. Kit stays one binary with no daemon (VISION), and the loop
  lives outside it.
- `--json` on every command. `block`, `pause` and `release` are run by the worker agent,
  which reads their text. `start` and `finish` are the two a dispatcher runs.
- Choosing which agent, model or machine takes a feature. That is the orchestrator's
  policy, and kit has no field for it.

## Design

- **`kit start <id> --json`.** It prints one object: `outcome` (`won`, `not_yours`,
  `refused`), `id`, `branch`, an absolute `worktree`, `overlaps` in the shape `next` uses,
  and `reason` and `fix` when the claim was not won. The worktree is absolute because a
  dispatcher hands it to another process. Exit codes stay 0, 1 and 2. Rejected: a
  `--porcelain` format, a second format to keep stable beside the JSON.
- **`--plan` and `--work` take `--json` too,** with the same fields and no id. A
  dispatcher that starts a planning round or a spike learns its checkout the same way.
- **The JSON is the stable interface; the prose is not.** `kit help compatibility` lists
  the `start`, `next` and `finish` JSON fields as stable. Adding a field is compatible.
  Renaming or removing one is a breaking change under that contract.
- **`kit help dispatch` documents the loop.** It names the commands a dispatcher runs,
  the fields it reads and the exit codes that stop it. It says what stays human: merges
  and answers to `block`. It forbids merging, releasing a claim the dispatcher did not
  make, and pulling into a worktree an agent holds. It is embedded, because VISION keeps
  everything a caller needs in `kit help`.
- **A conformance test is the proof.** A Go test acts as a dispatcher: `next --json`,
  then `start --json`, then commits in the returned worktree, then `finish --json`. It
  matches no prose, so rewording any message cannot break it.
- **Files:** `internal/kit/start.go`, `internal/kit/claim.go`, `cmd/kit/main.go`,
  `cmd/kit/help.go`, `templates/compatibility.md`, `README.md`.

## Tasks

- [ ] `kit start <id> --json` prints the outcome object for won, not-yours and refused claims, with the exit codes unchanged
- [ ] `kit start --plan` and `--work` accept `--json` with the same fields
- [ ] `kit help compatibility` names the stable JSON fields of `start`, `next` and `finish`
- [ ] `kit help dispatch` documents the dispatcher loop and its prohibitions
- [ ] a conformance test drives next, start, commit and finish through JSON alone

## Log

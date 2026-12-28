---
id: 0099
title: A lead can split a claimed feature across helpers without losing their work
status: Parked
created: 2026-12-28
submitted:
needs: 0097, 0100
---

## Problem

Orchestrators run teams: Pi Roam subagents, Claude agent teams, Gas City pools. Kit's rule
is one feature, one claim, one worktree, so a helper's branch that cites the id reads as a
rival claim. A helper working anywhere else is invisible, and its work can be left out of
a submission without anything noticing.

## Non-goals

- Assigning, spawning, supervising or messaging helpers. The orchestrator does that. Kit
  records which branches belong to a claim and refuses to submit work that leaves one
  behind.
- Helpers of helpers. A claim is at most two levels deep.
- Merging helpers' work for the lead. The lead integrates it like a review.

## Design

- **One classifier for branch names.** Claims, helpers, plans and spikes are told apart in
  one function that every command uses. `HeldClaim`, `Mine` and `release` disagree about
  names today, so a helper branch is read as a claim by one and refused by another.
- **Helpers are named, not numbered.** `kit start <id> --helper <name>` is run by the
  claim's owner (0100). It creates `help/<id>/<name>` from the claim tip by exclusive
  push and prints a worktree. A name containing four digits is refused, because it would
  cite another feature.
- **A helper is bound to its owner's claim.** A helper branch whose claim has changed
  owner (0100) reads as orphaned, so it neither counts as progress nor blocks a new
  owner's `finish` until that owner adopts or closes it.
- **The lead ticks boxes.** A helper commits on its branch. The lead ticks the box in the
  commit that integrates the helper's work, which satisfies "one box, one implementing
  commit" at the claim.
- **Nothing is left behind at finish.** `finish` refuses while a helper branch carries
  changes the claim lacks. `git cherry` decides this, so a squash or cherry-pick counts
  as integrated. `kit release --helper <name>` closes a helper whose work was abandoned,
  recording why in Log.
- **A helper cannot start helpers.** `--helper` is refused on a helper branch.
- **Files:** `internal/kit/claims.go`, `internal/kit/start.go`, `internal/kit/claim.go`,
  `internal/kit/finish.go`, `internal/kit/release.go`, `cmd/kit/main.go`,
  `templates/AGENTS-section.md`.

## Tasks

- [ ] one classifier names every branch kind, and `HeldClaim`, `Mine`, `release` and the board agree through it
- [ ] `kit start <id> --helper <name>` creates a helper branch and worktree by exclusive push, owner only, refusing nested helpers and four-digit names
- [ ] `finish` refuses while a helper branch carries unintegrated changes, judged by `git cherry`, naming each branch
- [ ] `kit release --helper` closes an abandoned helper with a Log entry, and helpers of a handed-on claim read as orphaned
- [ ] the work protocol and `kit help dispatch` describe helpers, with JSON output for `--helper`

## Open questions

- [x] 2026-12-28 · May a helper start helpers of its own? Decided: not yet; one level only.

## Log

- 2026-12-28 — parked after the second external review, until the operator's first
  orchestrator experiment shows how teams actually share a feature. Before activation,
  resolve: closure of every helper against an observed tip, since a helper can push after
  `finish` inspects it; integration modes, since `git cherry` misses multi-commit
  squashes; orphaned helpers blocking `finish` until adopted or abandoned; and whether
  only a lead may create helpers.

- 2026-12-28 — per the operator, helpers cannot start helpers; this may relax later.
- 2026-12-28 — after external review: handoff moved to 0100 and routed questions to 0101.
  Helpers became named branches created by exclusive push, with one branch classifier, a
  `git cherry` test at finish and orphan handling after a handoff.
- 2026-12-28 — parked: Teams depend on how the first orchestrator shares a feature; open review findings are listed in Log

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
  one function that every command uses. Today `HeldClaim`, `Mine` and `release` read
  names differently, so one command treats a helper branch as a claim and another
  refuses it.
- **Helpers are named.** `kit start <id> --helper <name>` is run by the claim's owner
  (0100). It creates `help/<id>/<name>` from the claim tip by exclusive push and prints a
  worktree. A name containing four digits is refused, because it would cite another
  feature.
- **The lead ticks boxes.** A helper commits on its branch. The lead ticks the box in the
  commit that integrates the helper's work.
- **Nothing is left behind at finish.** `finish` refuses while a helper branch carries
  changes the claim lacks. `kit release --helper <name>` closes an abandoned helper and
  records why in Log.
- **A helper cannot start helpers.** `--helper` is refused on a helper branch.
- **Files:** `internal/kit/claims.go`, `internal/kit/start.go`, `internal/kit/claim.go`,
  `internal/kit/finish.go`, `internal/kit/release.go`, `cmd/kit/main.go`,
  `templates/AGENTS-section.md`.

## Tasks

- [ ] one classifier names every branch kind, and `HeldClaim`, `Mine`, `release` and the board agree through it
- [ ] `kit start <id> --helper <name>` creates a helper branch and worktree by exclusive push, owner only, refusing nested helpers and four-digit names
- [ ] `finish` refuses while a helper branch carries unintegrated changes, naming each branch
- [ ] `kit release --helper` closes an abandoned helper with a Log entry
- [ ] the work protocol and `kit help dispatch` describe helpers, with JSON output for `--helper`

## Open questions

- [x] 2026-12-28 · May a helper start helpers of its own? Decided: not yet; one level only.
- [ ] 2026-12-28 · How does `finish` close a helper that pushes after it was inspected? Leaning: close each helper against the tip `finish` observed.
- [ ] 2026-12-28 · How is a multi-commit squash recognised as integrated? `git cherry` compares single patches and misses it.
- [ ] 2026-12-28 · May any claim owner create helpers, or only a lead? Leaning: only a lead.

## Log

- 2026-12-28 — parked: teams depend on how the first orchestrator shares a feature.

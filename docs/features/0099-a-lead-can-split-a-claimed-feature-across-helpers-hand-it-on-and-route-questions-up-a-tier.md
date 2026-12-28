---
id: 0099
title: A lead can split a claimed feature across helpers, hand it on, and route questions up a tier
status: Draft
created: 2026-12-28
submitted:
needs: 0098
---

## Problem

Today one feature means one claim, one worktree and one agent. A team under a lead has no
legal way to work inside it: a second branch citing the id reads as a competing claim. A
tier above a stalled worker can only `release` and race to reclaim. And every question
goes to the human, even one a lead agent could answer, so a deep fleet stalls on the
operator for decisions that are not the operator's.

## Non-goals

- Splitting a feature into features. Coherent outcomes stay one doc (protocol rule 2).
  Helpers share the lead's claim.
- Agents answering product questions. A question addressed to the human stays the
  human's.
- Spawning, supervising or messaging helpers. The orchestrator does that (Pi Roam
  subagents, Claude agent teams, Gas City). Kit records only which branches belong to a
  claim.
- Merging helpers' work automatically. The lead integrates it, like any review.

## Design

- **Helpers.** `kit start <id> --helper "<box>"` is run by the claim holder. It cuts
  `help/<id>/<n>` from the claim branch's tip and prints a worktree. Kit reads
  `help/<id>/*` as part of the claim, never as a rival claim. A helper cannot start
  helpers, so a claim is at most two levels deep.
- **Helpers return work to the lead.** A helper commits on its branch, and only the lead
  ticks boxes on the claim branch. `finish` refuses while a helper branch carries commits
  the claim branch lacks. Rejected: helpers sharing the lead's worktree, which the
  protocol already forbids because two agents in one checkout overwrite each other.
- **Handoff.** `kit hand <id> <actor> "<why>"` passes a live claim to another actor in
  one push and records it in Log, with no release-and-reclaim race. The holder may run
  it, and a lead may run it on a `stalled` claim. Rejected: reclaiming
  through `release`, which lets a third agent take the feature in between.
- **Questions name a tier.** `kit block <id> "<q>" --to lead|human` writes the box with
  its addressee, defaulting to `human`. `next` routes the box to that tier
  (`action.actor: lead`). The lead's answer reaches the doc only through a reviewed merge,
  like any answer, so it settles the question without bypassing the human. `audit` reports `answered-above-rank` (High) when a box
  addressed to `human` is ticked by an actor POLICY.md does not name as human.
- **Files:** `internal/kit/start.go`, `internal/kit/claims.go`, `internal/kit/claim.go`,
  `internal/kit/finish.go`, `internal/kit/questions.go`, `internal/kit/next.go`,
  `internal/kit/audit.go`, `cmd/kit/main.go`, `templates/AGENTS-section.md`.

## Tasks

- [ ] `kit start <id> --helper` cuts a helper branch and worktree that the board counts as the lead's claim
- [ ] `finish` refuses while a helper branch carries unintegrated commits, naming each branch
- [ ] `kit hand` passes a claim to another actor in one push, guarded by holder or policy, and logged
- [ ] `kit block --to lead|human` routes a question to that tier, and `next` names the tier that must answer
- [ ] `audit` reports `answered-above-rank`, registered, with firing and quiet cases
- [ ] the work protocol and `kit help dispatch` describe helpers, handoff and routed questions

## Open questions

- [x] 2026-12-28 · May a helper start helpers of its own? Leaning: no, one level only; deeper tiers use kit hand, so a claim never grows an unbounded tree.
- [x] 2026-12-28 · May a lead tick a question addressed to lead with no operator review? Leaning: yes; only boxes addressed to human need an operator.

## Log

- 2026-12-28 — per the operator: helpers cannot start helpers, and a lead cannot tick a
  question on its own, so its answer goes through review. Both may relax later.

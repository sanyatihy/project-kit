---
id: 0093
title: A change that needs no feature doc has a recorded route
status: Draft
created: 2026-12-01
submitted:
needs:
---

## Problem

The protocol says a small change can go "through the spike route", but `finish` always
harvests a spike into a numbered doc. The operator's rule is "no micro features", so roughly
a third of recent PRs went through raw branches that the kit cannot tell from a bypass.
That includes answering a plan's open question, which the protocol says to commit without
naming a branch. The operator decided a no-doc route belongs in the kit.

## Non-goals

- Kit-upgrade PRs. 0095 builds on this route.
- Refusing plan-sized spikes. The operator chose a warning.

## Design

- **No doc by default.** `kit finish -- <gate>` on a recorded spike that was not harvested
  runs the gate and pushes `spike/<slug>`. The recorded outcome becomes the PR title. No id
  is reserved and no doc is written. `kit harvest` stays the explicit way to give work a
  doc. Rejected: a separate `--plain` flag, which makes the common small change the
  longer command.
- **Plan maintenance is a spike.** Answering a question, ticking it and correcting a plan run
  `kit start --work "<outcome>"` and `finish`. Editing a pending plan's prose this way is
  allowed. Building it still needs `kit start <id>`. The existing refusal of a spike that
  matches a plan's title stays.
- **Plan-sized warning.** `finish` on an unharvested spike warns, without refusing, above
  twenty commits or twenty changed files, and names `kit harvest` and the planning route. Rejected: a refusal, per the operator.
- **Board.** A pushed, unmerged spike shows under awaiting review by its outcome.
- **One route in the protocol.** Steps 6 and 16 name `kit start <id>` and `kit finish` only.
  `kit claim` and the gate → audit → submit → push sequence stay in `kit help` as the
  individual steps.

Files: `internal/kit/finish.go`, `internal/kit/start.go`, `internal/kit/next.go`,
`internal/kit/action.go`, `internal/kit/handoff.go`, `templates/AGENTS-section.md`,
`docs/TECH.md`.

## Tasks

- [ ] kit finish publishes an unharvested recorded spike with no doc and no id, and the board shows it awaiting review
- [ ] finish warns when an unharvested spike is plan-sized and names kit harvest
- [ ] Answering a question and editing a pending plan run through the spike route, and building it does not
- [ ] Protocol steps 5, 6, 8 and 16 name one route each, and TECH and help match

## Log

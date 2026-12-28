---
id: 0101
title: A question reaches the tier that must answer it, and a lead's answer waits for the human
status: Parked
created: 2026-12-28
submitted:
needs: 0098, 0100
---

## Problem

`kit block` commits a question and never pushes it, so a board on another machine shows
nothing blocked. Every question goes to the human, even one a lead could answer. And a
box ticked locally unblocks at once, so nothing ensures the human sees an agent's answer
before work builds on it.

## Non-goals

- Notifying anyone. Inboxes, pushes to a phone and escalation chains belong to the
  orchestrator, which reads kit's routing from `next --json`.
- Leads settling questions on their own. Per the operator, not yet.
- Proving who ticked a box. The forge's review of the pull request is the authority.

## Design

- **A question names its tier.** `kit block <id> "<q>" --to lead|human` defaults to
  `human`, and the box records its addressee. `next` reads questions from claim tips as
  well as the local doc, and routes each to its tier: `action.actor: lead`.
- **A lead proposes; the human settles.** `kit answer <id> "<answer>"` run by a lead
  writes the answer under the box and leaves it unticked, marked as proposed. `next` then
  routes the box to the human to confirm. The feature stays blocked until the box is
  ticked.
- **The human ticks wherever is easiest.** That includes the forge's web or mobile UI on
  the draft pull request that `block` and `pause` open. `kit answer --confirm` refuses for
  any actor with `KIT_ROLE` set. A raw tick by an agent is a raw-git bypass, which TECH
  already leaves to the forge.
- **The reviewer sees every agent answer.** `finish --json` lists questions answered by a
  lead and confirmed, so the implementation review can check them.
- **Files:** `internal/kit/questions.go`, `internal/kit/next.go`, `internal/kit/finish.go`,
  `cmd/kit/main.go`, `cmd/kit/help.go`, `templates/AGENTS-section.md`,
  `templates/features-TEMPLATE.md`.

## Tasks

- [ ] `block --to lead|human` records the addressee, and `next` routes each question to its tier
- [ ] a lead's `kit answer` proposes without unblocking, and `next` routes the proposal to the human
- [ ] `kit answer --confirm` refuses for an actor with `KIT_ROLE` set, and `finish --json` lists lead-answered questions
- [ ] the work protocol and template describe routed questions and proposed answers

## Open questions

- [x] 2026-12-28 · May a lead tick a question addressed to lead with no operator review? Decided: not yet; the lead proposes and the human confirms.

## Log

- 2026-12-28 — publishing questions moved to 0096. Parked after the second external
  review, until the operator's first orchestrator experiment shows how tiers answer
  questions. Before activation, resolve: an answer only counts once a reviewed tick is on
  the protected trunk and integrated into the claim, so `answer --confirm` and its
  role check go; and a lead needs a route to propose on a claim it does not own, with
  stable question ids and handling for conflicting or retargeted answers; and `block` and `pause` open no pull request, so the forge-UI route
  needs the agent to open one.

- 2026-12-28 — split from 0099 after external review. The answer moved from a trailer
  check to a proposal the human confirms, because trailers cannot prove who ticked a box.
- 2026-12-28 — parked: Tiered answers depend on how the first orchestrator routes questions; open review findings are listed in Log

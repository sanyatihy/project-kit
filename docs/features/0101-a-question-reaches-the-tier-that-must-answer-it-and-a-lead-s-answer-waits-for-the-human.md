---
id: 0101
title: A question reaches the tier that must answer it, and a lead's answer waits for the human
status: Parked
created: 2026-12-28
submitted:
needs: 0096, 0098, 0100
---

## Problem

Every question goes to the human, even one a lead could answer, so a deep fleet waits on
the operator for decisions that are not the operator's. And a box ticked locally unblocks
at once, so nothing ensures the human sees an agent's answer before work builds on it.

## Non-goals

- Notifying anyone. Inboxes, pushes to a phone and escalation chains belong to the
  orchestrator, which reads kit's routing from `next --json`.
- Leads settling questions on their own. Per the operator, not yet.
- Proving who ticked a box. The forge's review of the pull request is the authority.

## Design

- **A question names its tier.** `kit block <id> "<q>" --to lead|human` defaults to
  `human`, and the box records its addressee. `next` routes each published question
  (0096) to its tier, for example `action.actor: lead`.
- **A lead proposes; the human settles.** `kit answer <id> "<answer>"` run by a lead
  writes the answer under the box and leaves it unticked, marked as proposed. `next`
  routes the proposal to the human.
- **An answer counts once it is reviewed.** The feature stays blocked until the ticked
  box is on the protected trunk and integrated into the claim. The forge's review is the
  authority, and kit reads the result.
- **The reviewer sees every agent answer.** `finish --json` lists questions a lead
  answered, so the implementation review can check them.
- **Files:** `internal/kit/questions.go`, `internal/kit/next.go`, `internal/kit/finish.go`,
  `cmd/kit/main.go`, `cmd/kit/help.go`, `templates/AGENTS-section.md`,
  `templates/features-TEMPLATE.md`.

## Tasks

- [ ] `block --to lead|human` records the addressee, and `next` routes each question to its tier
- [ ] a lead's `kit answer` proposes without unblocking, and `next` routes the proposal to the human
- [ ] a question unblocks only when its ticked box is on the trunk and integrated into the claim
- [ ] `finish --json` lists lead-answered questions, and the work protocol and template describe routed questions

## Open questions

- [x] 2026-12-28 · May a lead tick a question addressed to lead with no operator review? Decided: not yet; the lead proposes and the human confirms.
- [ ] 2026-12-28 · How does a lead propose an answer on a claim it does not own? Every claim write is the owner's (0100).
- [ ] 2026-12-28 · How are questions identified, so that conflicting, deleted or retargeted answers resolve? Leaning: a stable id per box.

## Log

- 2026-12-28 — parked: tiered answers depend on how the first orchestrator routes questions.

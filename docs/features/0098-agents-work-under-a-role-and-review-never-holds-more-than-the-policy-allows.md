---
id: 0098
title: Agents work under a role, and review never holds more than the policy allows
status: Draft
created: 2026-12-28
submitted:
needs:
---

## Problem

An autonomous fleet of any shape can produce work faster than one human can review it.
Kit has no notion of who may plan and who only builds, so every agent can draft, drop or
park plans. The human's attention is the scarcest resource (VISION), and nothing bounds
how much a fleet can put in front of it.

## Non-goals

- Proving who an actor is. Kit's refusals guard honest agents; protected branches,
  CODEOWNERS, required reviews and a forge identity per tier guard against everything
  else.
- A permissions language. Two fixed roles cover today's tiers, and a third is added when
  a real tier needs it.
- Concurrency, claim caps and a stop switch. An orchestrator sets how many agents run and
  stops its sessions. A ruleset locking the trunk stops every write, including raw git.

## Design

- **Two roles, fixed in code.** `KIT_ROLE` is `worker` or `lead`. A worker claims, builds,
  pauses, blocks and submits. A lead may also plan, drop, park and activate.
  Authorization is one table keyed by operation, aliases included.
- **POLICY.md switches roles on.** Without `docs/POLICY.md`, roles change nothing. With
  it, an actor that sets no `KIT_ROLE` is a worker, so a forgotten variable never grants
  more.
- **The policy is read from the trunk.** The effective policy is the approved one, never
  a branch's copy, so an agent cannot raise its own limits. Changes go through review,
  and `kit help policy` recommends a CODEOWNERS entry for the file.
- **A strict, tiny format.** It has one `key: value` line per setting, and `review slots`
  is the only key today. An unknown key, a malformed value or an unreadable trunk copy
  refuses every write with a code. Rejected: TOML, which goes against "state is markdown
  and git".
- **Review slots are refs, taken atomically.** `finish` takes a slot by exclusively
  creating `refs/kit/review/<n>` pointing at its candidate. That is the same push race
  `claim` already wins or loses (`claim.go:213`), so concurrent finishes cannot exceed
  the cap.
- **When a slot is freed.** A slot frees once its candidate is integrated or its feature
  is dropped, and any `finish` may delete a freed slot with a lease. Revising a
  submission that holds a slot moves that slot and never needs a new one.
- **Unknown capacity refuses.** If the slot refs cannot be read, `finish` refuses with
  `review_capacity_unknown` rather than assuming room. `start` and `next` warn early when
  slots are full, but the slot is taken at publication.
- **The default is 3.** `kit init` writes `review slots: 3`. Plans and harvested spikes
  take slots too, because they also wait on the same person.
- **A full queue never traps an answer.** A finish that only ticks question boxes or
  revises prose takes no slot, because a human's answer must land when every slot is
  waiting on that same human. Recovery and revisions are exempt for the same reason.
- **Files:** `internal/kit/policy.go` (new), `internal/kit/finish.go`,
  `internal/kit/claim.go`, `internal/kit/git.go`, `internal/kit/next.go`,
  `internal/kit/scaffold.go`, `cmd/kit/main.go`, `templates/POLICY.md` (new),
  `docs/TECH.md`.

## Tasks

- [ ] `docs/POLICY.md` is parsed strictly from the trunk, and an invalid or unreadable policy refuses writes with a code
- [ ] roles gate operations from one table, an unset role is a worker, and no policy file means no gate
- [ ] `finish` takes a review slot atomically, revisions keep theirs, and freed slots are reclaimed under a lease
- [ ] concurrent finishes past the cap lose cleanly, proven by a conformance test racing two clones, and an answer-only finish lands with every slot taken
- [ ] `start` and `next` warn when slots are full, and `kit init` writes the default policy
- [ ] `kit help policy` documents roles, slots and the forge settings that protect the trunk and the policy

## Open questions

- [x] 2026-12-28 · Which roles does kit know? Decided: `worker` and `lead`, adding more when a tier needs one.
- [x] 2026-12-28 · With docs/POLICY.md present, what is an actor that sets no KIT_ROLE? Decided: a worker.
- [x] 2026-12-28 · Which limits does the default POLICY.md set? Decided: 3 review slots and no claim cap.

## Log

- 2026-12-28 — roles settled as `worker` and `lead` only, per the operator. The cap on
  live claims in total was dropped as orchestrator concurrency.
- 2026-12-28 — an unset role is a worker, and the default policy caps the review queue at
  3, per the operator.
- 2026-12-28 — after external review: actor identity and ownership moved to 0100 and
  routed questions to 0101. `kit freeze`, the humans list, the claim cap and the
  identity-based audit checks were cut: the forge enforces human authority and
  orchestrators stop sessions. The review cap became atomic slots, because checking it at
  `start` let a burst of finishes exceed it.

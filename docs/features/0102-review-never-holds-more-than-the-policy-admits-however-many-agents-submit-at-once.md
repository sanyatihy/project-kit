---
id: 0102
title: Review never holds more than the policy admits, however many agents submit at once
status: Parked
created: 2026-12-28
submitted:
needs: 0098
---

## Problem

An autonomous fleet of any shape can finish work faster than one human can review it, and
the human's attention is the scarcest resource (VISION). 0098 advises a cap, which
twenty agents reading "two waiting" can all beat at once. No forge offers a "most PRs
awaiting review" rule, so the kit that publishes the work is the place to admit it.

## Non-goals

- Counting open pull requests. That is the forge's view, which an orchestrator reads.
  Kit admits the candidates it publishes.
- Queueing or scheduling refused work. A refused `finish` leaves the branch as it was,
  and the orchestrator decides what the agent does next.

## Design

- **A slot is a ref published together with its candidate.** `finish` pushes the
  candidate branch and `refs/kit/review/<n>`, pointing at the candidate, in one
  `git push --atomic` that creates the slot exclusively. Both refs land or neither does,
  so a slot never outlives a failed publish and no candidate escapes admission. An
  ambiguous result is settled by reading both refs back, never by assuming.
- **`review slots` in the policy sets the count,** 3 by default (0098).
- **Revisions keep their slot.** A finish on a branch that already holds a slot moves the
  slot to the new candidate in the same atomic push, with a lease.
- **A full queue never traps an answer.** A finish whose diff touches only
  `## Open questions` in feature docs takes no slot, because the human's answer must land
  when every slot is waiting on that same human. Plans and harvested spikes take slots,
  since they wait on the same person.
- **Slots free from evidence.** A slot is free once its candidate is integrated (squash
  detection included), its feature is dropped, or its branch is gone from the remote. Any
  `finish` reclaims a free slot by deleting it with a lease. So an abandoned PR frees its
  slot when its branch is deleted.
- **Unadmitted work is named.** A Submitted branch published without a slot, for example
  by `submit` plus a raw push, is `unadmitted` in `next` and in `audit` (Medium), with
  the fix `kit finish`. When a policy is in force, the protocol's push instruction after
  `submit` becomes `kit finish`.
- **Unknown capacity refuses.** If `refs/kit/*` cannot be read, `finish` refuses with
  `review_capacity_unknown`. `start` and `next` warn early when slots are full, but
  admission happens only at publication.
- **Files:** `internal/kit/review.go` (new), `internal/kit/finish.go`,
  `internal/kit/submit.go`, `internal/kit/git.go`, `internal/kit/next.go`,
  `internal/kit/audit.go`, `templates/AGENTS-section.md`, `docs/TECH.md`.

## Tasks

- [ ] `finish` publishes the candidate and its slot in one atomic push, settling ambiguous results by reading both refs
- [ ] two clones racing past the cap leave exactly the cap admitted, proven by a conformance test
- [ ] revisions move their slot, and an answer-only finish lands with every slot taken
- [ ] integrated, dropped and branch-deleted candidates free their slots, reclaimed under a lease
- [ ] `unadmitted` is reported by `next` and `audit`, registered with firing and quiet cases, and unreadable slots refuse with `review_capacity_unknown`

## Open questions

- [ ] 2026-12-28 · How does a lowered cap stay exact? Concurrent publishers can each take a free lower slot.
- [ ] 2026-12-28 · How does a slot identify its branch? A candidate OID can sit on two branches.
- [ ] 2026-12-28 · What happens to the local Submitted commit when a publish loses the slot race?
- [ ] 2026-12-28 · Which answer finishes are exempt? Recording an answer also edits the plan, not only `## Open questions`.

## Log

- 2026-12-28 — parked: hard review admission belongs to the orchestrator for now.

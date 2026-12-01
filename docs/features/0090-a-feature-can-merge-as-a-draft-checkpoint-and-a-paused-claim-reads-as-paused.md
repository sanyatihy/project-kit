---
id: 0090
title: A feature can merge as a Draft checkpoint, and a paused claim reads as paused
status: Draft
created: 2026-12-01
submitted:
needs:
---

## Problem

Projects that apply infrastructure on merge land one feature in several Draft merges. The
kit treats each merge as a mistake and tells the owner to release the claim mid-feature.
Pause, the kit's own route for work waiting on the operator, is ignored by `stalled`, and
it is forgotten once a paused branch merges. The operator decided a Draft may merge.

## Non-goals

- One PR per feature as a rule. The operator chose checkpoints.
- Cross-repo waits as dependencies. A pause with its reason covers them.

## Design

- **Checkpoint.** A Draft merged with open boxes is a checkpoint, not an error. The claim
  stays live. `merged-before-submit` and the `release_merged_claim` action for Drafts are
  retired. A checkpointed claim resumes by merging the trunk, which needs no reopen
  since 0088. Rejected: narrowing the finding to "nothing follows the merge", which a
  checkpoint reached yesterday also satisfies.
- **Liveness after a checkpoint.** `stalled` ages a checkpointed claim from its newest
  commit citing the id, so an abandoned feature is still reported. Today a merged branch
  "carries no work" and is silent for ever.
- **Pause is liveness.** `stalled` is quiet while the claim tip is a Pause commit. Its fix
  names `kit pause` beside `kit block`: a question goes to `block`, a wait the operator
  schedules goes to `pause`.
- **A pause outlives its branch.** An unclaimed Draft whose newest Log entry is a pause, with
  no commit citing the id since, shows that reason on the board and stays free. A
  dependent's blocker reads "needs 0054 submitted", not "to merge".
- **Size.** `doc-long` reports a Tasks list above twelve boxes, because independent outcomes
  bundled into one claim hold finished work hostage. Rejected: a refusal, since a
  long-running "bugs as reported" feature is legitimate.

Files: `internal/kit/audit.go`, `internal/kit/pause.go`, `internal/kit/handoff.go`,
`internal/kit/action.go`, `internal/kit/next.go`, `internal/kit/claims.go`,
`templates/AGENTS-section.md`, `docs/TECH.md`.

## Tasks

- [ ] A Draft merged with open boxes keeps its claim, and no output advises releasing it
- [ ] stalled ages a checkpointed claim from its last citing commit and stays quiet on a paused tip, naming kit pause in its fix
- [ ] A pause recorded on a merged Draft shows on the board, and a dependent's blocker says "submitted"
- [ ] doc-long reports a Tasks list above twelve boxes
- [ ] The protocol's merge-as-Draft rule, TECH and kit help checks describe checkpoints

## Log

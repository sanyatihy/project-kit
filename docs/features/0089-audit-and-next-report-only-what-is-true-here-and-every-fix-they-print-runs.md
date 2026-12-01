---
id: 0089
title: Audit and next report only what is true here, and every fix they print runs
status: Draft
created: 2026-12-01
submitted:
needs:
---

## Problem

`audit` must be believed, and across seven adopting projects it currently is not: a checkout
that is merely behind the trunk gets a HIGH `frozen-doc` whose fix would dirty `main`, two
printed fixes exit 2, and LOW findings fire for ever on plans nobody may edit. Agents learn
to skip findings, which is the failure the vision names.

## Non-goals

- Reservation semantics behind `orphan-reservation`. 0091 changes them; this only makes the
  printed command run.
- Liveness of paused and checkpointed claims. 0090.
- Cross-repo dependencies. The operator decided the kit stays one repo; a wait on another
  project is a `kit pause` with its reason.

## Design

- **Frozen docs.** `frozen-doc` diffs `merge-base(HEAD, trunk)` against the worktree, so only
  this checkout's own edits count. Rejected: skipping files missing here, which hides a
  local deletion of a frozen doc.
- **A stale checkout is one line.** A trunk checkout behind or diverged from the published
  trunk is reported once per checkout, in both `next` and `audit`, with counts and
  `git pull --ff-only`. It is not a per-feature blocker. Being ahead on a claim or spike
  branch is normal and never reported. Claims still refuse a stale trunk.
  Rejected: the current per-feature blocker, which truncates and blames a feature.
- **Printed fixes run.** Every kit command printed as a `fix:` or `command:` is built from
  that command's own flag set. A conformance test parses each one against the flag set.
  Rejected: asserting the text, which is how `drop --repair` shipped.
- **Plan prose is judged when it is published.** `doc-long` and a new leftover
  template-guidance check run in `finish` on the docs it submits or publishes, and in
  `audit` only on docs not yet on the trunk. A plan on the trunk is approved, and
  rewriting it for style is an unreviewed plan change. Rejected: a date cutoff, which
  hard-codes history.
- **Retained merged claims.** `next` lists a claim whose tip has merged and whose doc is
  Submitted on the trunk, with `kit release <id>`. It does so for Drafts today.
- **Empty board.** "Nothing is planned yet" only when no doc exists. A board where every
  doc is terminal says the planned work has landed.

Files: `internal/kit/audit.go`, `internal/kit/handoff.go`, `internal/kit/next.go`,
`internal/kit/action.go`, `internal/kit/finish.go`, `cmd/kit/conformance_audit_test.go`,
`templates/AGENTS-section.md`, `docs/TECH.md`.

## Tasks

- [ ] A checkout behind the trunk gets one line in next and audit, and frozen-doc reports only this checkout's own edits
- [ ] Every command audit and next print parses against that command's flags, enforced by a conformance test
- [ ] doc-long and leftover template guidance are judged when a doc is submitted or published, never on an approved plan
- [ ] next lists retained merged claims with kit release, and a board of landed work is not called unplanned
- [ ] TECH, kit help checks and the protocol describe the changed checks; "a id" reads "an id"

## Log

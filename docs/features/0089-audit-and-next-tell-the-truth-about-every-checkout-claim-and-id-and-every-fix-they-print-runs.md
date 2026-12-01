---
id: 0089
title: Audit and next tell the truth about every checkout, claim and id, and every fix they print runs
status: Submitted
created: 2026-12-01
submitted: 2026-12-01
needs:
---

## Problem

`audit` has to be believed, and across seven adopting projects it currently is not.
- A checkout that is merely behind gets a HIGH whose fix would dirty `main`.
- Two printed fixes exit 2.
- Checkpoint merges and pauses read as abandonment.
- Retired ids stay MEDIUM for ever.
Agents learn to skip findings, and that is the failure the vision names. Generated CI cannot
enforce an audit like that.

## Non-goals

- Cross-repo dependencies. The operator decided the kit stays one repo; a wait on another
  project is a `kit pause` with its reason.
- One PR per feature as a rule. The operator chose to allow Draft checkpoints.
- Reusing an id. Ids are handed out once since 0058, and retiring keeps it that way.

## Design

- **Frozen docs.** `frozen-doc` diffs `merge-base(HEAD, trunk)` against the worktree, so only
  this checkout's edits count. Rejected: skipping files missing here, which hides a local
  deletion.
- **A stale checkout is one line.** It is reported once per checkout in `next` and `audit`,
  with counts and `git pull --ff-only`, never as a per-feature blocker. Being ahead on a
  claim or spike branch is never reported. Claims still refuse a stale trunk. A board
  whose docs are all terminal is not "nothing planned".
- **Printed fixes run.** Every printed kit command is built from that command's flag set. A
  conformance test parses each one against the flag set. Rejected: asserting the text,
  which is how `drop --repair` shipped.
- **Checkpoints.** A Draft merged with open boxes keeps its claim. `merged-before-submit`
  and the Draft `release_merged_claim` action are retired. `stalled` ages a merged claim from
  its newest commit citing the id. Rejected: advising release when nothing follows the merge,
  which a checkpoint from yesterday also matches.
- **Pause is liveness.** `stalled` is quiet on a Pause tip and names `kit pause` beside
  `kit block`. An unclaimed Draft whose newest Log entry is a pause shows that reason on the
  board. A dependent's blocker reads "needs N submitted".
- **Ids are retired, never deleted.** `kit drop <id> --reservation "<why>"` rewrites the ref's
  commit to record the reason, the title and the date, and `orphan-reservation` skips it.
  - No horizon: retiring frees no number, so a draft in flight elsewhere keeps its id.
  - An empty reason is refused.
  - A Submitted doc that never reached the trunk can be dropped without a reopen.
  - An abandoned round or a deleted draft needs no command of its own: once no branch
    holds the doc, `orphan-reservation` prints the `kit drop --reservation` that retires it.
  Rejected: deletion, which loses the record and frees nothing, since `kit new` counts from
  the highest id.
- **Prose is judged when it is published.**
  - `doc-long` runs in `finish` on the docs it submits or publishes, and in `audit` only on
    docs not yet on the trunk. A plan on the trunk is approved, and rewriting it for style
    is an unreviewed change.
  - `doc-long` reports leftover template guidance, and a Tasks list above twelve boxes.
- **Retained merged claims.** `next` lists a merged claim whose doc is Submitted on the trunk,
  with `kit release <id>`.
- **CI enforces the audit.** Generated Go and Python CI install the kit version that generated
  them and run `kit audit --strict`. The pin is bumped by hand, like the linter's beside it.
  Rejected: `@latest`, under which a kit release changes an unrelated PR's check.

Files: `internal/kit/audit.go`, `internal/kit/handoff.go`, `internal/kit/next.go`,
`internal/kit/action.go`, `internal/kit/pause.go`, `internal/kit/claims.go`,
`internal/kit/newdoc.go`, `internal/kit/drop.go`, `internal/kit/release.go`,
`internal/kit/finish.go`, `internal/kit/scaffold.go`, `cmd/kit/main.go`,
`cmd/kit/conformance_audit_test.go`, `templates/stacks/go/check.yml`,
`templates/stacks/python/check.yml`, `templates/AGENTS-section.md`, `docs/TECH.md`,
`docs/features/BACKLOG.md`.

## Tasks

- [x] A behind checkout gets one line in next and audit, frozen-doc reports only this checkout's edits, and every printed command parses against its flags
- [x] A Draft may merge as a checkpoint and keep its claim, and stalled and the board read checkpoints and pauses as live
- [x] A reserved id is retired with its reason instead of deleted, and an unmerged submission can be dropped without a reopen
- [x] Plan prose is judged when it is published, and next lists retained merged claims
- [x] Generated CI runs the pinned kit audit --strict, and TECH, help, the protocol and BACKLOG match
- [x] Review: the round-release, auto-retire and pin-refresh paths are gone, and trunk lag is one pure count instead of three flags

## Log

- 2026-12-01 — folded 0090 (checkpoints), 0091 (reservations) and 0095's CI half in: one outcome, a board and audit that agents believe.
- 2026-12-01 — the retirement horizon is gone, not narrowed: a retired ref is never handed out again, so the duplicate-id risk the horizon guarded against cannot arise.
- 2026-12-01 — review cut `release plan/<round>`, retirement inside `drop` and `finish`, and `init` moving the CI pin: once retiring needs no horizon, the printed `kit drop --reservation` covers each, and a pin bumped by hand matches the linter's.

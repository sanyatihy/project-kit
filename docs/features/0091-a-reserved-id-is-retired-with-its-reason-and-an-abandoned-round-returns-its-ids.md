---
id: 0091
title: A reserved id is retired with its reason, and an abandoned round returns its ids
status: Draft
created: 2026-12-01
submitted:
needs:
---

## Problem

Every `orphan-reservation` in the field came from a planning round closed unmerged or a
doc dropped on its own branch, and three projects carry them as permanent MEDIUMs. The
cleanup refuses for three days, deletes the only record of the id's title, and discards
the reason. Agents then delete the ref with raw git. BACKLOG has carried this as fired
since 2026-09-01.

## Non-goals

- Reusing an id. Ids are never handed out twice since 0058; retiring keeps it that way.
- A `--force` past the horizon. Retiring needs none.

## Design

- **Retire, never delete.** `kit drop <id> --reservation "<why>"` replaces the ref's commit
  with one recording `Dropped: <why>`, the original title and the date. `orphan-reservation`
  skips a retired reservation. Rejected: deleting the ref, which loses the record and
  frees nothing, because `kit new` counts from the highest id held.
- **No horizon for a provably dead id.** Retiring is allowed at once when no branch, local or
  remote, holds a doc with that id. The horizon remains only where a doc may still be
  written in another checkout.
- **The reason is required.** An empty `<why>` is refused, since the ref is the only place
  it can live.
- **Dropping an unmerged doc retires its id.** `kit drop` on a doc that exists only on its own
  unmerged branch also retires the reservation, without the reopen a Submitted doc needs today.
- **Abandoning a round.** `kit release` on a `plan/*` branch deletes the branch on both sides
  and retires every reservation whose doc lives only there, with the release reason.
  Rejected: a new `abandon` command, since release already means "give work back".

Files: `internal/kit/newdoc.go`, `internal/kit/drop.go`, `internal/kit/release.go`,
`internal/kit/audit.go`, `cmd/kit/main.go`, `docs/TECH.md`, `docs/features/BACKLOG.md`.

## Tasks

- [ ] kit drop --reservation retires the ref with its reason and title, at once when no doc holds the id, and audit skips retired ids
- [ ] Dropping a doc that lives only on its unmerged branch retires its id without a reopen
- [ ] kit release on a planning branch retires the round's unheld ids
- [ ] TECH, help and BACKLOG reflect retirement, and the fired backlog entry is removed

## Log

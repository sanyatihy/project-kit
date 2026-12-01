---
id: 0095
title: A kit upgrade reaches a project in one reviewed PR, and its CI runs the audit
status: Draft
created: 2026-12-01
submitted:
needs: 0093
---

## Problem

`protocol-stale` and `inbox-retired` print `kit init .` without naming a branch, so nobody
runs the fix. Three projects have followed superseded rules for up to 33 days and kept a
retired INBOX for up to 82. `init` cannot remove the retired kit files it once wrote, and
generated CI skips `kit audit`, although the module is now public and the BACKLOG trigger
for that has fired.

## Non-goals

- Upgrading the installed binary. `go install …@latest` stays the operator's step.
- Deleting a file the project edited. It is reported, never removed.

## Design

- **Upgrade route.** The fixes for `protocol-stale` and `inbox-retired` print
  `kit start --work "Refresh the kit protocol"`, then `kit init .`, then `kit finish`.
  They rely on 0093's no-doc route, so the refresh is one PR with no id.
- **Retiring files kit wrote.** `init` deletes `docs/INBOX.md`, `docs/features/README.md` and
  `docs/features/TEMPLATE.md` when their content matches a version the kit once shipped,
  recorded as hashes in the binary. An edited copy is reported by a new `retired-file`
  check. Rejected: deleting by name, which destroys questions a project still holds.
- **init says what it pushes.** `BackfillIDs` pushes reservation refs. `init` names them in
  its output, because "overwrites nothing you wrote" otherwise reads as local-only.
- **CI runs the audit.** Generated Go and Python CI install the kit version that generated
  them and run `kit audit --strict`. `init` updates the pin on refresh. Rejected: `@latest`,
  under which a kit release changes an unrelated PR's check.

Files: `internal/kit/scaffold.go`, `internal/kit/audit.go`, `templates/stacks/go/check.yml`,
`templates/stacks/go/gitlab-ci.yml`, `templates/stacks/python/check.yml`,
`templates/stacks/python/gitlab-ci.yml`, `docs/TECH.md`, `docs/features/BACKLOG.md`.

## Tasks

- [ ] protocol-stale and inbox-retired print the refresh route, and init names the refs it pushes
- [ ] init removes retired kit files it can prove it wrote, and retired-file reports edited ones
- [ ] Generated CI installs the pinned kit and runs kit audit --strict, and init refreshes the pin
- [ ] TECH, help and BACKLOG reflect the upgrade route, and the fired CI entry is removed

## Log

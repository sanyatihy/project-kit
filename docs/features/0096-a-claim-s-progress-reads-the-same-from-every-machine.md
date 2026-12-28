---
id: 0096
title: A claim's progress reads the same from every machine
status: Draft
created: 2026-12-27
submitted:
needs:
---

## Problem

A claim is pushed once, carrying only its doc, and its work stays local until review. So
`stalled`, `moved` and the board's task count are true only on the machine holding the
claim. From anywhere else, a dead agent and a busy one look the same. The backlog trigger
"a second machine joins" has fired: orchestrators will dispatch agents to a second Mac and
a GB10, and read `kit next --json` from a machine other than the worker's.

## Non-goals

- Process liveness. An orchestrator watches its own sessions; kit reports the claim's
  liveness as git records it.
- Fetching from `next` or `audit`. Claim inspection adds no fetch. The operator or the
  orchestrator fetches, and the existing reservation refresh is unchanged.
- Reclaiming a quiet claim automatically. Age is evidence for whoever decides, never proof
  of abandonment.

## Design

- **The push is the heartbeat.** The protocol pushes each box commit, and `kit start` sets
  the claim branch's upstream so a bare `git push` is right. Rejected: a `post-commit`
  hook (per clone, unversioned, may run in a sandbox with no network); a `kit tick` verb
  for what git already does.
- **Existing fields keep their meaning.** `done`, `total` and `moved` read as 0081
  decided, including a trunk checkout that shares the worker's local refs. New fields
  `published_done` and `published_moved` read the remote tip.
- **A missing push is named only when provable.** On a checkout whose local claim is
  strictly ahead of the remote tip, `next` names the push and `audit` reports
  `claim-unpushed` (Medium). If they diverge, that is `liveness_reason: diverged`, not
  a push instruction.
- **Shared liveness comes from the remote tip.** That includes a claim with no work beyond
  its doc, the agent that died right after claiming, which `stalled` skips today. Age is
  the tip commit's date, which is commit time and not push time, so it is advisory.
- **Unknown names its cause.** Items in `yours`, `taken` and `blocked` gain
  `liveness: live | stalled | paused | unknown`. An `unknown` item also carries
  `liveness_reason: unfetched | unreachable | diverged | offline`, each with its fix. Today
  these are silent, which reads exactly like a live agent.
- **A question is published.** `block` pushes the claim branch after committing its
  question, as `pause` already does. Today the question stays local, so another
  machine's board hands the blocked feature on as if nothing were asked.
- **Files:** `internal/kit/audit.go`, `internal/kit/next.go`, `internal/kit/claims.go`,
  `internal/kit/claim.go`, `internal/kit/action.go`, `internal/kit/questions.go`,
  `templates/AGENTS-section.md`,
  `docs/TECH.md`.

## Tasks

- [ ] `kit start` sets the claim branch's upstream, and a bare `git push` from the claim worktree updates the claim
- [ ] the work protocol pushes each box commit, and `kit init` refreshes it in adopting projects
- [ ] a local claim strictly ahead of its remote tip makes `next` name the push and `audit` report `claim-unpushed`, registered with firing and quiet cases
- [ ] other checkouts age a claim from its remote tip, including a claim with no work, proven by a two-clone conformance test
- [ ] `yours`, `taken` and `blocked` items carry `published_done`, `published_moved`, `liveness` and, when unknown, `liveness_reason` with its fix, and existing fields are unchanged
- [ ] `block` publishes its question, and another clone's `next` shows the feature blocked
- [ ] the backlog entry is gone and `docs/TECH.md` records both readings

## Log

- 2026-12-28 — after external review: existing progress fields keep 0081's reading and
  published progress gets its own fields, so no JSON meaning changes. Publishing a
  question moved here from 0101, because it is the same cross-machine gap.

---
id: 0100
title: A claim belongs to one named agent, wherever it runs
status: Submitted
created: 2026-12-28
submitted: 2026-12-29
needs: 0097
---

## Problem

A claim belongs to a clone, not an agent. Orchestrators put several agents in one clone
(Pi Roam threads share a folder), and a second agent retrying `kit start` is told the claim
is its own and walks into the first agent's worktree. And an agent restarted on another
machine cannot pick its own claim back up.

## Non-goals

- Proving identity. `KIT_ACTOR` is self-asserted; separate forge credentials per tier are
  the boundary.
- Handing a claim to a different agent. That is in the backlog until an orchestrator
  needs it; a dead worker is restarted under its own name instead.
- Per-commit attribution. Git already records authors.

## Design

- **The actor is named once, at acquisition.** With `KIT_ACTOR` set (for example
  `worker-3@gb10`), the claim commit carries `Kit-Actor:`, and so does a harvest commit
  that creates a claim. `next --json` items carry `owner`.
- **Recovery follows the actor, not the clone.** A retried `start` recovers only when the
  caller's `KIT_ACTOR` matches the claim's owner. Any other actor gets `not_yours`
  (exit 1), even in the same clone. The same actor on another machine recovers by
  creating its worktree from the remote tip, so a restarted worker resumes its claim.
  An actor name is one agent at a time; running it twice is the orchestrator's bug, and
  `kit help dispatch` says so.
- **Kit writes check the owner.** `pause`, `release`, `submit` and `finish` on a claim
  refuse `not_owner` when the caller is not its owner, naming the claim.
- **No actor, no change.** Without `KIT_ACTOR`, and for claims made before this feature,
  recovery stays bound to the clone as today. `kit help dispatch` says orchestrators must
  set a distinct `KIT_ACTOR` per agent and finish older claims before running a fleet.
- **Files:** `internal/kit/claim.go`, `internal/kit/claim_attempt.go`,
  `internal/kit/claims.go`, `internal/kit/harvest.go`, `internal/kit/release.go`,
  `internal/kit/pause.go`, `internal/kit/submit.go`, `internal/kit/finish.go`,
  `internal/kit/next.go`, `docs/TECH.md`.

## Tasks

- [x] claim and harvest commits carry `Kit-Actor:` when `KIT_ACTOR` is set, and `next --json` items carry `owner`
- [x] a retried `start` recovers only for the owning actor, proven by two actors in one clone
- [x] the owning actor recovers its claim from another clone, proven by a two-clone conformance test
- [x] kit writes on a claim refuse `not_owner` for any other actor, and unnamed actors and older claims keep today's rules
- [x] review: a retried claim checks the exact receipt it reuses, a named receipt is trusted only while the remote tip records the same owner, a named claim behind its remote refuses to resume, and writes read the owner at the remote tip
- [x] review: a claim checkpoint-merged into the trunk keeps its owner in every clone
- [x] review: `next` never reports another actor's claim as the reader's
- [x] review: one ownership decision reads the owner from the claim's whole ancestry whatever the config, treats an unfetched or shallow owner as unknown, decides every board section, and a release checks every copy it would delete
- [x] review: a refusal over another actor's claim, or an unknown owner, tells the agent to leave it and never change `KIT_ACTOR`, and leaves restarting a dead owner to the orchestrator
- [x] review: the protocol's role rule also covers `KIT_ACTOR`: set by whoever started the agent, never changed by it, one name one agent

## Log

- 2026-12-29 — the owner rules live in `internal/kit/owner.go` rather than `claims.go`,
  and the harvest trailer is written by the Submit that first commits a harvested doc,
  because harvest itself commits nothing in a repository with history.

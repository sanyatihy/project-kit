---
id: 0100
title: A claim belongs to one named agent across clones, and can be handed on safely
status: Draft
created: 2026-12-28
submitted:
needs: 0096, 0097, 0098
---

## Problem

A claim belongs to a clone, not an agent. Orchestrators put several agents in one clone
(Pi Roam threads share a folder), and a second agent retrying `kit start` is told the claim
is its own and walks into the first agent's worktree. Identity is the git author, and on
this repo four agents shared the operator's. A tier above a stalled worker can only
release and race to reclaim.

## Non-goals

- Proving identity. `KIT_ACTOR` is self-asserted; separate forge credentials per tier are
  the boundary.
- Deciding that a claim is abandoned. An orchestrator or a lead decides; kit makes the
  transfer safe.
- An ownership store. The owner is read from the claim branch, and no file or service
  holds it.

## Design

- **The actor.** `KIT_ACTOR` names the agent, for example `worker-3@gb10`. With
  `docs/POLICY.md` present, every write refuses without it, because the email-plus-host
  fallback collapses every agent on one machine. Without a policy file, the fallback
  stays as today.
- **Attribution.** Every commit kit writes carries `Kit-Actor:` and `Kit-Role:`
  trailers, and `next --json` items carry `owner`. Trailers name; they do not
  authorize.
- **The owner is the newest ownership commit.** Walking first-parent from the claim's
  remote tip, the newest claim or hand commit names the owner. A hand commit names its
  recipient in `Kit-Hand-To:`, separate from the `Kit-Actor` who made it. The commit's
  OID is the claim's generation. Rejected: a counter, which the chain already provides.
- **Receipts bind to the generation.** A clone's receipt records the generation it won.
  So an A to B to A handoff leaves A's first receipt stale, and A adopts afresh. A rebase
  that rewrites the chain changes the generation too, and the owner re-adopts through
  `kit start`.
- **Legacy claims keep today's rules.** A claim with no ownership trailers reads
  `owner: legacy` and stays bound to its clone, as now, until it is handed on.
- **Recovery is bound to the actor and the generation.** A retried `start` recovers only
  for the current owner at the current generation; any other actor in the same clone
  gets `not_yours` (exit 1). Every kit write on
  a claim checks the remote owner first and refuses `owner_changed` when it is not the
  caller.
- **`kit hand <id> <actor> "<why>"`.** It pushes a hand commit with a lease on the tip
  the caller observed, so it fails if the old holder pushed in between. An ambiguous push
  is retried by reading the tip again, never by assuming. The owner may run it, and a
  lead may run it on a claim whose `liveness` is `stalled` (0096).
- **Old work is never discarded.** The displaced holder's kit commands refuse with
  `owner_changed` and name its unpushed commits and dirty files, and its checkout is never
  reused or touched. The new owner adopts through `kit start` into a worktree path that
  carries its actor, so two owners in one clone never share a checkout.
- **`kit hand --json`** reports the outcome, the new generation and the publication state
  in 0097's shape.
- **Files:** `internal/kit/claim.go`, `internal/kit/claim_attempt.go`,
  `internal/kit/claims.go`, `internal/kit/release.go`, `internal/kit/pause.go`,
  `internal/kit/finish.go`, `internal/kit/next.go`, `cmd/kit/main.go`, `docs/TECH.md`.

## Tasks

- [ ] kit commits carry `Kit-Actor:` and `Kit-Role:`, `next --json` items carry `owner`, and a policy project refuses writes without `KIT_ACTOR`
- [ ] a retried `start` recovers only for the current owner and generation, proven by two actors in one clone and by an A to B to A handoff
- [ ] claims without ownership trailers read `owner: legacy` and keep today's clone-bound rules
- [ ] kit writes on a claim refuse `owner_changed` when the remote owner is someone else, naming the caller's local commits
- [ ] `kit hand` transfers under a lease with JSON output, retries an ambiguous push by rereading, and the new owner adopts into its own worktree without touching the old one
- [ ] a lead may hand a stalled claim and a worker may not, proven by a two-clone conformance test

## Log

- 2026-12-28 — after external review: the newest ownership commit's OID is the
  generation, and receipts bind to it. Hand commits name their recipient, legacy claims
  keep today's rules, and a new owner in the same clone gets its own worktree.

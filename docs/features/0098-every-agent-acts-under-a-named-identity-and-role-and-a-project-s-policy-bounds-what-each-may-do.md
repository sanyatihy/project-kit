---
id: 0098
title: Every agent acts under a named identity and role, and a project's policy bounds what each may do
status: Draft
created: 2026-12-28
submitted:
needs:
---

## Problem

The operator will run orchestrators whose shape is not settled: one loop, many parallel
agents, teams under a lead, or several tiers. Kit cannot tell those agents apart. Today
identity is the git author, and on this repo four agents shared the operator's, so it
separated none of them. Nothing stops a fleet from flooding review or a worker from
drafting plans. Kit must bound every shape of fleet from the first day one runs.

## Non-goals

- Modelling an orchestrator, its tiers or its scheduling. Kit knows actors, roles and
  limits. Any topology is built from those.
- Security against a dishonest agent. Kit refuses its own commands; raw git bypasses it.
  Forge permissions, required checks and distinct forge identities per tier are the
  boundary, as TECH already says.
- Scheduling, concurrency and session control. Those belong to the orchestrator
  (VISION). Kit limits only what it owns: claims and the review queue.
- An agent registry or a service. Identity comes from the environment and is recorded in
  git.

## Design

- **Actor.** Taken from `KIT_ACTOR` (free-form, e.g. `worker-3@gb10`). If that is unset,
  it falls back to git `user.email` plus the hostname. Rejected: a registry, which is state
  outside git.
- **Recorded on every write.** Each commit kit makes carries `Kit-Actor:` and `Kit-Role:`
  trailers, so any clone can read who claimed, submitted, blocked or paused. `next --json`
  items gain `actor`. Rejected: branch config, which never leaves the machine.
- **Two roles: `worker` and `lead`.** Read from `KIT_ROLE`; an actor who sets none is a
  worker, so a forgotten variable never grants more. By default a worker claims,
  builds, blocks, pauses and submits, and a lead also plans, hands claims on and starts
  helpers. With no policy file, roles change nothing.
- **The human is not a role.** `docs/POLICY.md` names the human actors, and only they may
  freeze, thaw or change the policy. Rejected: an `operator` role, which any agent could
  claim by setting one variable.
- **Policy.** `docs/POLICY.md`, written by `kit init`, owned by the human and changed only
  through review. It maps each role to the kit commands it may run, and sets limits.
  `audit` reports `policy-changed-by-agent` (High) when a commit by an actor not named
  as human touches the file. Rejected: a TOML file, which goes against "state is markdown and git".
- **Limits.** The policy can cap live claims per actor and submissions awaiting review.
  A cap on agents in total is the orchestrator's concurrency, so kit leaves it out. The
  default policy enforces at most 3 submissions awaiting review and no claim cap. `kit start` refuses with exit 1 at a cap, and `next` names
  the cap that holds. The review cap guards the scarcest resource, the human's attention
  (VISION).
- **Freeze.** A human's `kit freeze "<why>"` pushes `refs/kit/freeze`, and while it
  exists `start`, `new` and `finish` refuse and `next` tells every holder to `kit pause`.
  `kit thaw` removes the ref. Rejected: an orchestrator's stop, which halts only the
  agents that orchestrator runs; and a file on trunk, too slow for a runaway fleet.
- **Refusals carry the rule.** A refusal names the policy line that caused it and who may
  change it, so an agent stops instead of working around it.
- **Files:** `internal/kit/policy.go` (new), `internal/kit/claim.go`, `internal/kit/start.go`,
  `internal/kit/finish.go`, `internal/kit/next.go`, `internal/kit/audit.go`,
  `internal/kit/scaffold.go`, `templates/POLICY.md` (new), `docs/TECH.md`.

## Tasks

- [ ] every commit kit writes carries `Kit-Actor:` and `Kit-Role:` trailers, and `next --json` items carry `actor`
- [ ] `docs/POLICY.md` is parsed, `kit init` writes a default that changes nothing, and each refused command names the role and the rule
- [ ] claim and review-queue limits refuse `kit start` with exit 1, and `next` names the limit that holds
- [ ] `kit freeze` and `kit thaw` stop and resume every write command across clones, proven by a two-clone conformance test
- [ ] `audit` reports `policy-changed-by-agent`, registered, with firing and quiet cases
- [ ] `kit help policy` documents roles, limits, freeze and the honest boundary against raw git

## Open questions

- [x] 2026-12-28 · Which roles does kit know? Leaning: operator, planner, lead, worker; add reviewer only when a review tier exists.
- [x] 2026-12-28 · With docs/POLICY.md present, what is an actor that sets no KIT_ROLE? Leaning: worker, the least privilege, so a forgotten variable never grants more.
- [x] 2026-12-28 · Which limits does the default POLICY.md set? Leaning: none enforced, with a suggested 'awaiting review: 3' left commented so adoption changes nothing.

## Log

- 2026-12-28 — roles settled as `worker` and `lead` only, per the operator; more are
  added when a real tier needs one. The human is named in POLICY.md rather than given a
  role. The cap on live claims in total was dropped as orchestrator concurrency.
- 2026-12-28 — an unset role is a worker, and the default policy caps the review queue at
  3, per the operator. This replaces the leaning that adoption changes nothing.

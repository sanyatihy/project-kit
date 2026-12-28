---
id: 0098
title: Agents work under a role that a reviewed policy defines
status: Draft
created: 2026-12-28
submitted:
needs: 0097
---

## Problem

Kit has no notion of who may plan and who only builds, so every agent in a fleet can
draft, drop or park plans. Tiers of agents, whatever orchestrator runs them, need a
lead who shapes the work and workers who build it. They also need a policy the human
approves and agents cannot rewrite.

## Non-goals

- Proving who an actor is. Kit's refusals guard honest agents; protected branches,
  CODEOWNERS, required reviews and a forge identity per tier guard against everything
  else.
- A permissions language. Two fixed roles cover today's tiers, and a third is added when
  a real tier needs one.
- Concurrency, claim caps and stopping agents. The orchestrator owns those.

## Design

- **Two roles, one table.** `KIT_ROLE` is `worker` or `lead`, and authorization is one
  table keyed by operation, aliases included. A worker may claim, build, pause, block,
  release its own claim, reopen, submit, finish, do direct work and harvest. A lead may
  also plan (`start --plan`, `new`), drop, park and activate.
- **POLICY.md switches roles on.** Without `docs/POLICY.md`, roles change nothing. With
  it, an actor that sets no `KIT_ROLE` is a worker, so a forgotten variable never grants
  more. An unknown `KIT_ROLE` value refuses with `unknown_role`.
- **Adoption is a choice, never a side effect.** `kit init` writes `docs/POLICY.md` only
  when it creates the project. A routine refresh never adds it. An existing project opts
  in by committing the file through review, so no upgrade switches on restrictions
  unannounced.
- **The policy is read from the trunk.** The effective policy is the approved one, never
  a branch's copy, so an agent cannot widen its own rights. `kit help policy` recommends
  a CODEOWNERS entry for the file.
- **A strict, tiny format.** One `key: value` line per setting. An unknown key, a
  duplicate key or a malformed value refuses every write with a code from 0097's
  registry. An unreadable trunk copy refuses too, because guessing a policy is worse
  than stopping. Rejected: TOML, which goes against "state is markdown and git".
- **Files:** `internal/kit/policy.go` (new), `internal/kit/start.go`,
  `internal/kit/newdoc.go`, `internal/kit/drop.go`, `internal/kit/park.go`,
  `internal/kit/scaffold.go`, `cmd/kit/main.go`, `cmd/kit/help.go`,
  `templates/POLICY.md` (new), `docs/TECH.md`.

## Tasks

- [ ] `docs/POLICY.md` is parsed strictly from the trunk; unknown or duplicate keys, malformed values and an unreadable copy refuse writes with codes
- [ ] one table gates every operation by role, an unset role is a worker, an unknown role is refused, and no policy file means no gate
- [ ] `kit init` writes the policy for a new project only, proven by a refresh of an existing project leaving it absent
- [ ] `kit help policy` documents the roles, the format and the forge settings that protect the policy

## Open questions

- [x] 2026-12-28 · Which roles does kit know? Decided: `worker` and `lead`, adding more when a tier needs one.
- [x] 2026-12-28 · With docs/POLICY.md present, what is an actor that sets no KIT_ROLE? Decided: a worker.
- [x] 2026-12-28 · Which limits does the default POLICY.md set? Decided: 3 review slots and no claim cap.

## Log

- 2026-12-28 — roles settled as `worker` and `lead` only, per the operator. The cap on
  live claims in total was dropped as orchestrator concurrency.
- 2026-12-28 — an unset role is a worker, and the default policy caps the review queue at
  3, per the operator.
- 2026-12-28 — after external review: actor identity and ownership moved to 0100 and
  routed questions to 0101. `kit freeze`, the humans list, the claim cap and the
  identity-based audit checks were cut, since the forge enforces human authority and
  orchestrators stop sessions.
- 2026-12-28 — after the second review: the review cap moved to 0102, which has its own
  failure modes and tests. The role table now covers every operation, and the policy is
  only added by creating a project, never by a refresh.

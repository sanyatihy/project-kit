---
id: 0098
title: Agents work under a role that a reviewed policy defines
status: Submitted
created: 2026-12-28
submitted: 2026-12-29
needs: 0097
---

## Problem

Kit has no notion of who may plan and who only builds, so every agent in a fleet can
draft, drop or park plans. And nothing tells a fleet that review is already full, so it
keeps producing work for a human who is behind. Both need a policy the human approves and
agents cannot rewrite.

## Non-goals

- Proving who an actor is. Kit's refusals guard honest agents; protected branches,
  CODEOWNERS, required reviews and a forge identity per tier guard against everything
  else.
- Enforcing the review cap. Kit advises; the orchestrator that opens pull requests admits
  them. A race-proof cap inside kit is parked as 0102.
- A permissions language, concurrency or claim caps.

## Design

- **Two roles, one table.** `KIT_ROLE` is `worker` or `lead`. A worker claims, builds,
  pauses, blocks, releases its own claim, reopens, submits, finishes, does direct work and
  harvests. A lead may also plan (`start --plan`, `new`), drop, park and activate. A
  refusal names the role and the rule.
- **The policy is the approved one.** Kit reads `docs/POLICY.md` from the trunk, never a
  branch's copy, so an agent cannot widen its own rights. A new project's policy takes
  effect when its first round merges. Existing projects opt in by merging the file;
  `kit init` writes it only when it creates the project.
- **With a policy, an unset role is a worker.** A forgotten variable never grants more.
  A human planning by hand sets `KIT_ROLE=lead`.
- **A strict, tiny format.** One `key: value` line per setting, and `review slots` is the
  only key. An unknown or duplicate key, a malformed value or an unreadable trunk copy
  refuses role-gated writes with a code. The human repairs it through the forge, which
  kit's refusal does not touch.
- **The review cap is advice.** When the submissions awaiting review reach
  `review slots` (3 by default), `next` tells agents to wait instead of starting work,
  and `start` warns. If the queue cannot be read, `next` says so rather than reporting
  room.
- **Files:** `internal/kit/policy.go` (new), `internal/kit/start.go`,
  `internal/kit/newdoc.go`, `internal/kit/drop.go`, `internal/kit/park.go`,
  `internal/kit/next.go`, `internal/kit/scaffold.go`, `cmd/kit/main.go`,
  `cmd/kit/help.go`, `templates/POLICY.md` (new), `docs/TECH.md`.

## Tasks

- [x] `docs/POLICY.md` is parsed strictly from the trunk, and an invalid or unreadable copy refuses role-gated writes with a code
- [x] one table gates operations by role, an unset role is a worker, and no policy on the trunk means no gate
- [x] a full or unreadable review queue makes `next` say wait or unknown, and `start` warns
- [x] `kit init` writes the policy for a new project only, and `kit help policy` documents roles, the cap and the forge settings that protect the file
- [x] review: only a real help request skips the gate, and the policy is read from the picked remote's default branch, else local main or master, else the main worktree's branch, never the current worktree's, with each ref probed so a git failure keeps the gate shut
- [x] review: the review cap counts submissions by each claim's published tip and doc id, and an unreadable or ambiguous tip makes it unknown
- [x] final review: without a remote only local main or master carries the policy, a trunk ref that exists but cannot be read is `policy_invalid`, and an advertised claim the count cannot match makes review unknown
- [x] the protocol tells an agent never to set or change `KIT_ROLE`, to block or report on `role_refused`, and to start nothing while review is full, and the refusal addresses the agent instead of inviting it to escalate

## Open questions

- [x] 2026-12-28 · Which roles does kit know? Decided: `worker` and `lead`, adding more when a tier needs one.
- [x] 2026-12-28 · With docs/POLICY.md present, what is an actor that sets no KIT_ROLE? Decided: a worker.
- [x] 2026-12-28 · Which limits does the default POLICY.md set? Decided: 3 review slots and no claim cap.

## Log

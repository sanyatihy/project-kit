# Backlog

Ideas that are not features yet. Nothing here is scheduled — the default state is **stays
frozen**. Promote one with `kit new` only when its trigger has actually fired.

An entry earns its place by naming a value somebody would notice and a trigger that can be
observed. An entry whose trigger has never fired, or whose fix costs more than the problem,
is deleted rather than kept as an option.

A **Promote when** line reading *fired* is waiting for a round rather than for a signal:
the observation that justifies it has already been made, and it is written beside it.

## `tag-stale` reads this machine's tags, and `@latest` reads the remote's

`TagDistance` describes against the local refs, so a tag cut and never pushed silences the
check while an install still resolves to the one before it. It is `submitted-not-pushed` for
tags, and that check exists because the branch version of it happened. `make release`
pushes what it cuts, so the flow the kit defines does not produce this; a hand-cut
`git tag -a` does. The remote's tags would cost no extra process — `audit` already makes an
`ls-remote` round trip and asks it for `--heads` alone.

**Value:** the check about what `@latest` resolves to reads what `@latest` reads.
**Promote when:** a tag is cut and left unpushed, or `audit` calls a project current that
`go install` disagrees with.

## `kit new` cannot draft while its remote is unreachable

The id is reserved by a push, so a project that has a remote and cannot reach it gets exit 2
after the push times out — where before 0058 `kit new` touched no network at all and always
worked. A project with *no* remote still drafts and says what it lost, which is the case the
design covers; an unreachable one is the case it does not. `next` and `audit` both take
`--offline`, and `Repo.Offline` already exists for it.

**Value:** drafting works on a plane, at the cost the operator asked for.
**Promote when:** an agent is seen unable to draft, or a round is delayed by a remote that
was down.

## The comments already written carry the incidents their feature docs hold

21% of non-test source is comment — 2,110 lines of 10,181 on 2026-10-29 — and 104 blocks
of six lines or more hold 914 of them. `OnlyHere` spends 20 lines, seven of which restate 0039's
`## Problem`. 0073 added the rule and cut nothing, so every block written before it still
carries the incident beside the constraint.

**Value:** a reader of the code gets the constraint without the archaeology.
**Promote when:** fired — measured 2026-09-01 and again 2026-10-29, and the rule that judges it now exists.

## Review complete changes locally before publishing

The operator wants to inspect a branch diff, give an agent comments and review the fixes
before any remote publication. The first round focuses on PR review in 0078. A later
local workflow needs an empty review base, an exact reviewed commit, a clear feedback loop
and human integration without inventing an approval marker the agent can grant itself.

**Value:** the operator can review all setup and implementation locally before publishing.
**Promote when:** the operator chooses to work without PR review or before adding a remote.

## Compress battle-tested agent guidance only with paired evidence

Keep the original Go/Python checklists, AGENTS.md and embedded Work protocol. Baseline: 237ab912c288dc9722768132d17eb35e8ffafce2;
the shorter 0080 candidates are at 33ee31f. The operator deferred their compression.
Compare unchanged task fixtures and runner settings in fresh, repeated A/B sessions;
review rule coverage and task quality before considering context savings. Protocol cases
must cover human approval, claim ownership, failed checks and safe recovery.

**Value:** smaller instruction context without losing established behavior or engineering guidance.
**Promote when:** paired behavioral evidence supports a candidate and the operator chooses
guidance compression; smaller word counts or passing kit tests alone do not qualify.

## Per-claim git reads are not batched

`next` spends about four git processes per live claim and `audit` about two, plus a history
walk per claim in `stalled`. Measured 2026-10-29: 2.4 s at 3 claims, about 6 s for `next` and
12 s for `audit` at 200. Batching through `cat-file --batch` and one `log --all` pass brings
200 claims to about 3 s.

**Value:** the board stays one round trip at fleet scale.
**Promote when:** a project holds 50 live claims at once.

## A claim cannot be handed to a different agent

0100 binds a claim to its actor, and a dead worker is recovered by restarting it under
its own name. A lead or orchestrator cannot give the claim to another actor without the
human deleting the branch. A safe transfer needs an ownership generation and a separate
local branch for the recipient, because git cannot check one branch out twice in a
clone. The second external review of 0100 lists the races.

**Value:** a stalled claim moves to a different agent without a human touching git.
**Promote when:** an orchestrator needs to reassign a claim it cannot restart under the
same name.

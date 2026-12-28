---
id: 0096
title: A claim's progress reads the same from every machine
status: Submitted
created: 2026-12-27
submitted: 2026-12-28
needs:
---

## Problem

A claim is pushed once, carrying only its doc, and its work stays local until review. So
the board's progress and `stalled` are true only on the machine holding the claim, and a
question asked there never leaves it. The backlog trigger "a second machine joins" has
fired: orchestrators run agents on several machines and read `kit next --json` from
any of them.

## Non-goals

- Deciding whether an agent is alive. Kit publishes evidence, and the orchestrator
  watches its own sessions.
- Fetching from `next` or `audit`. Claim inspection adds no fetch; the existing
  reservation refresh is unchanged.
- Pushing review revisions early. After submission neither the heartbeat push nor
  `block` publishes; `finish` does, and `pause` stays the explicit unfinished handoff.

## Design

- **The push is the heartbeat, before submission only.** The protocol pushes each box
  commit while the feature is Draft, and `kit start` sets the claim's upstream so a bare
  `git push` is right. Rejected: a `post-commit` hook (per clone, unversioned, may run
  sandboxed with no network); a `kit tick` verb for what git already does.
- **Existing fields keep their meaning.** `done`, `total` and `moved` read as 0081
  decided, so no consumer's reading changes.
- **Published evidence is added beside them.** Items in `yours`, `taken` and `blocked`
  gain `published: {done, total, moved}`, read together from the remote tip so the counts
  are a fraction that existed. When the tip cannot be read, `published` is absent and
  `published_unavailable` says `unfetched`, `unreachable` or `offline`. Today that case
  is silent and reads like a live agent.
- **A forgotten push is a hint, not a finding.** `next` on the holder's checkout names
  the push when its claim is strictly ahead of the remote tip. Rejected: an audit check,
  since being ahead between commit and push is healthy.
- **A question on a claim travels with it.** On a claim's own checkout, `block` pushes
  after committing, as `pause` does. Other clones read open questions at the remote tip,
  and the agent holding the claim records the answer there. Elsewhere `block` is
  unchanged.
- **Files:** `internal/kit/next.go`, `internal/kit/claims.go`, `internal/kit/claim.go`,
  `internal/kit/action.go`, `internal/kit/questions.go`, `templates/AGENTS-section.md`,
  `docs/TECH.md`.

## Tasks

- [x] `kit start` sets the claim's upstream, and the work protocol pushes each box commit while the feature is Draft
- [x] board items carry `published` read from the remote tip, or `published_unavailable` with its cause, and existing fields are unchanged, proven by a two-clone conformance test
- [x] `next` names the push on a holder's checkout that is strictly ahead of its remote tip
- [x] `block` on a claim's checkout publishes the question, and another clone's `next` shows the feature blocked
- [x] only the board reads another claim's questions at its tip, so a holder retrying `kit start` from its trunk checkout still resumes its blocked claim
- [x] a reopened claim publishes nothing before finish: the push hint and `block`'s push need a claim never submitted, not a Draft status
- [x] every push names its refspec: the protocol and the `next` hint print `git push <remote> HEAD:refs/heads/<claim branch>`, and `block` pushes that to the remote kit picks
- [x] published progress and the push hint read the remote claims push to, so a stale second remote cannot stand in for it
- [x] the tip's doc is found by id, so a renamed doc still reads its progress and questions, and a missing one is unavailable rather than 0/0
- [x] the board blocks a claim on the union of this checkout's questions and its tip's, so it agrees with what `start` refuses over
- [x] retrying `block` with a question already asked keeps the one box, commits it if needed, and publishes it
- [x] setting a claim's upstream replaces every existing value, so a duplicated `branch.<name>.merge` cannot survive it
- [x] a submission is read from exact commit subjects, whatever the user's grep config, and the docs say `pause` remains the explicit handoff after submission

## Log

- 2026-12-28 — `published_unavailable` gains a fourth cause, `unpublished`: a claim the answering remote does not carry (a branch deleted after a checkpoint merge, or never pushed) has no tip to read, and none of the three planned causes describes it.
- 2026-12-28 — Non-goal narrowed: after submission the heartbeat push and `block` never publish, but `pause` still pushes as rule 13's explicit unfinished handoff, so "`finish` alone publishes" was too strong.

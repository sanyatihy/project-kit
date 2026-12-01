---
id: 0094
title: Recording finished work costs one bookkeeping commit, and product commits keep their names
status: Draft
created: 2026-12-01
submitted:
needs: 0093
---

## Problem

A harvested feature costs four kit commits (Start, Harvest, Problem and Design, Submit)
against a median of one product commit. Harvest buries uncommitted product work under
"Harvest NNNN". Every pre-handoff review round adds a Reopen and a Submit, and a reopen
that changed code passes with its Tasks untouched.

## Non-goals

- Squashing on merge. That is the forge's setting and the operator's call.
- The no-doc route. 0093 decides what `finish` does for a spike that has no doc.

## Design

- **Intent off the branch.** `kit start --work` records its intent in branch config, which
  holds no commit. A start commit costs a commit per spike and carries nothing the
  operator reviews. Rejected: keeping the commit, which pays for crash-safety that config
  updated after the ref also gives.
- **Harvest writes, finish commits.** `kit harvest` writes the doc and commits nothing. The
  agent fills Problem and Design, and `finish` commits the doc with its status in one
  `Submit NNNN` commit. Rejected: `--problem`/`--design` flags, which put multi-line prose
  in shell arguments.
- **Product work stays named.** Harvest and finish refuse while product files are
  uncommitted, and name the commit to make with the `--box` text. Today they sweep them
  into the bookkeeping commit.
- **Review rounds without reopen.** `finish` on an unmerged submission with new commits
  accepts them when they tick a box added after the last submission, then reruns the gate
  and writes one new Submit. Code changes with no new box are refused and named.
  `kit reopen` remains for revising the plan.
- **Log guidance.** Harvest's Log comment repeats the protocol: Log records changes to the
  plan.

Files: `internal/kit/start.go`, `internal/kit/harvest.go`, `internal/kit/finish.go`,
`internal/kit/submit.go`, `internal/kit/reopen.go`, `cmd/kit/conformance_finish_test.go`,
`templates/AGENTS-section.md`, `docs/TECH.md`.

## Tasks

- [ ] kit start --work records intent without a commit, and resuming and finish read it
- [ ] Harvest writes the doc uncommitted and refuses uncommitted product work; finish commits doc and status as one Submit
- [ ] A review change that ticks a newly added box is resubmitted by finish without a reopen, and one with no new box is refused
- [ ] Harvest's Log guidance, the protocol, help and TECH describe one bookkeeping commit per submission

## Log

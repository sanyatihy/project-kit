---
id: 0090
title: Every kind of work starts in its own worktree, and a doc and its bookkeeping cost only what the work needs
status: Submitted
created: 2026-12-01
submitted: 2026-12-01
needs:
---

## Problem

Where the kit has no route, agents fall back to raw git:
- `--work` and `--plan` cannot start outside the trunk checkout, so projects grew sibling
  checkouts by hand.
- Small changes have no doc-free route, so about a third of recent PRs bypassed the kit,
  and nobody applies a kit upgrade.
- A harvested feature costs four kit commits against a median of one product commit.

The operator decided that a no-doc route belongs in the kit.

## Non-goals

- Squashing on merge. That is the forge's setting.
- Refusing plan-sized spikes. The operator chose a warning.
- Upgrading the installed binary. `go install …@latest` stays the operator's step.

## Design

- **Worktree for every route.** `--work` and `--plan` create `.worktrees/<branch>` from the
  fetched remote trunk, as a claim does. They work from a stale, detached or busy checkout,
  and re-running returns the worktree. An empty repository still starts in place, because
  its setup files ride the first PR. Rejected: relaxing the check in place, which moves a
  shared checkout.
- **No doc by default.** `kit finish -- <gate>` on an unharvested spike runs the gate and
  pushes it. Its outcome is the PR title. No id is reserved and no doc is written.
  - Answering a plan's question and editing a pending plan take this route, but building a
    plan still needs `kit start <id>`.
  - `finish` warns above twenty commits or twenty files and names `kit harvest`.
  Rejected: a `--plain` flag, which makes the common case the longer command.
- **One bookkeeping commit.**
  - Spike intent lives in branch config, not an empty commit.
  - `kit harvest` writes the doc uncommitted, and refuses uncommitted product work, naming the
    commit to make. `finish` commits the doc and status as one `Submit NNNN`.
  - Harvest sets the renamed branch's upstream to its own remote branch.
  Rejected: `--problem`/`--design` flags, which put prose in shell arguments.
- **Review rounds without reopen.** `finish` on an unmerged submission accepts new commits that
  tick a box added since the last Submit, reruns the gate and writes one Submit. A code
  change with no new box is refused. `reopen` stays for revising the plan.
- **Upgrades travel on the route.**
  - `protocol-stale` and `inbox-retired` print `kit start --work "Refresh the kit protocol"`,
    `kit init .`, `kit finish`.
  - A new `retired-file` check reports `features/README.md` or `features/TEMPLATE.md` an
    older kit wrote, and its fix names the same route. `init` names the refs it pushes.
- **One route in the protocol.** Steps 5, 6, 8 and 16 name `kit start` and `kit finish` only.
  `claim`, `submit` and the manual sequence stay in `kit help`. Harvest's Log comment says
  Log records plan changes.

Files: `internal/kit/start.go`, `internal/kit/claim.go`, `internal/kit/harvest.go`,
`internal/kit/finish.go`, `internal/kit/submit.go`, `internal/kit/reopen.go`,
`internal/kit/next.go`, `internal/kit/action.go`, `internal/kit/scaffold.go`,
`internal/kit/audit.go`, `cmd/kit/conformance_start_test.go`,
`cmd/kit/conformance_finish_test.go`, `templates/AGENTS-section.md`, `docs/TECH.md`.

## Tasks

- [x] kit start --work and --plan create a worktree from the published trunk from any checkout state, and refusals name what they found
- [x] kit finish publishes an unharvested spike with no doc, and warns when it is plan-sized
- [x] A submission costs one bookkeeping commit, product work keeps its own commits, and a review round needs no reopen
- [x] Kit upgrades and retired kit files travel through the no-doc route
- [x] The protocol names one route per step, and TECH and help match

## Log

- 2026-12-01 — folded 0092 (worktrees), 0093 (no-doc route), 0094 (bookkeeping) and 0095's upgrade half in: they redefine the same start → finish path and could not be reviewed apart.
- 2026-12-01 — the board does not list pushed spikes: with no doc, a squash-merged spike is indistinguishable from an unmerged one, so it would sit as awaiting review for ever. Its pull request is the record.
- 2026-12-01 — `init` deletes no retired file: two projects hold four of them, and embedding the hash of every version the kit ever shipped costs more than one refresh PR deleting them by hand.

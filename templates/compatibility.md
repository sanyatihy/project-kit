# v1 compatibility and upgrades

## Supported use

macOS and Linux; git is the only runtime dependency. Go and Python scaffolds are supported.
Windows is outside v1.0 support. Verified baseline:

- git 2.39.5; GNU make 3.81 for development gates.
- Go 1.26.4 for source builds and scaffolds; golangci-lint v2.12.2.
- Python 3.12.9 with uv 0.12.10. Run make sync and commit uv.lock before CI;
  CI uses uv sync --locked. .python-version selects the 3.12 line.
- Rehearsed on macOS 15.7 and Debian 12, arm64. Older tools and other architectures
  need validation; CI supplies additional runner evidence.

Agents use separate checkouts and upgrade together. Shared human credentials cannot
enforce human-only approval; reserve merge authority outside the agent.

## Stable through v1.x

- Canonical commands, flags and exit meanings: 0 success, 1 completed negative result,
  2 refusal/incomplete operation. Claim 0 includes recovery of recorded ownership.
- Existing JSON field types and meanings; additive fields are allowed. Ignore unknown
  fields. Human-readable wording is not a machine interface.
- Audit identifiers. New checks or stricter unsafe-state validation appear in release notes.
- Feature ids, frontmatter keys and parsed headings. Keep keys, headings and statuses
  English; body prose may use another language.
- Legacy Shipped/shipped: and ship/reset aliases, with current guards and frozen history.
- Init preserves application files, feature docs and custom stack files. Only the real
  Work protocol section refreshes; keep house rules outside it.

Breaking removals or changed machine meanings need a major release. Internal Go packages,
tests, prose and branch display titles are not public APIs.

## Upgrade from v0.7 or an untagged predecessor

1. Pause writers. Commit and push valuable work; record its owning checkouts. Preserve
   those checkouts and git metadata.
2. Install the chosen release everywhere and run kit version. Old filename claims and
   new work/<id> claims cannot safely coordinate mixed writers; renaming is not migration.
3. Run kit init per project and review the protocol diff normally. Compare preserved
   Makefiles and CI against current scaffolds; init does not update existing stack files.
4. Run kit audit --strict online; fetch missing advertised objects. Resolve duplicate ids
   and malformed plans without rewriting integrated history.
5. Resume legacy work on its existing branches. New claims use immutable ids and unique
   empty receipts. Preserve local acquisition/ownership refs until release.

Changed operations:

| Previous | Current |
| --- | --- |
| ship | submit; status Submitted and submitted: date |
| reset review changes | reopen on the unmerged feature branch |
| reset invalid/missing status | reopen --repair |
| revive Dropped | new feature for human approval |
| release --force | release --discard; ownership/dirty-work guards remain |
| drop id without a doc | drop --reservation for unused-id cleanup |
| block writing docs/INBOX.md | block writing the feature's ## Open questions |
| block --fyi | removed; every open question blocks |
| inbox-stale / inbox-unparsed | question-stale / question-informal |
| shipped-not-pushed / shipped-no-date / done-not-shipped | submitted-not-pushed / submitted-no-date / done-not-submitted |

Unknown push outcome: retain the receipt and retry claim from that clone when online.
Confirmed competing winner: exit 1. Never infer ownership from matching starting commits
or delete refs by hand. Worktree creation warning: the claim is won; preserve obstructing
files and retry. Offline evidence cannot certify remote ownership, publication or integration.

## Parked plans

Upgrade every writer before parking or activating plans. Parked is a scheduling status,
not an invalid Draft. Next adds a `parked` array with reasons and no build tasks; existing
JSON fields keep their meanings. Park and activate extend the lifecycle through reviewed
planning commits; other protocol rules remain in force.

The pre-0077 binary at b8bfe7e refuses a Parked claim with exit 1. Its board treats Parked
as unknown and may suggest repair; older repair commands can erase scheduling intent.
Never repair Parked with an old binary or use mixed writers. Current reopen refuses
Parked even with --repair. A stale clone must update trunk before claiming.

Parking checks visible claims when the command runs. The new HIGH `parked-claim`
finding flags a known claim on a parked plan. Recheck next and audit before
merging the planning PR: a later claim can race a review. Git permissions and human
review enforce merge authority; these commands cannot prevent raw git changes.

## Questions in feature docs

A question now lives as an unticked box under the feature's own `## Open questions`, and
that is the only thing that blocks a claim, a submit or the board. The doc is the id, so
the line carries no feature field and nothing scans prose for one: a question naming
another feature blocks only the doc it sits in. Only the leading date is parsed.

```
- [ ] YYYY-MM-DD · <question>
```

`docs/INBOX.md` is not read. `kit init` no longer creates it and cannot delete the copy
an earlier version wrote, so the new MEDIUM `inbox-retired` names a surviving file and
counts the lines stranded in it.

Migration is to read the file once and delete it, not to move its lines. A `BLOCKING`
line against a live feature becomes a question with `kit block <id> "<question>"`.
Everything else — an `FYI`, or a line naming a Submitted or Dropped feature — goes to
`docs/features/BACKLOG.md` or nowhere: an `FYI` was cleared not to block, and moving it
into `## Open questions` would stop work a human had already released, while `block`
refuses a terminal doc outright. Keep the measurements such a line carries by putting
what stays true in `docs/TECH.md` before deleting it.

`--fyi` is removed rather than accepted and ignored, so a script passing it exits 2.
Existing prose bullets under the heading keep their meaning — they are not boxes and
never blocked — and `question-informal` reports one only in a doc still open to change.
Answering is ticking the box: the question stays in the doc as part of its history.

## Dispatch JSON

`kit start <id> --json` prints one object for every outcome. Exit codes are unchanged.

| Field | Meaning |
| --- | --- |
| `outcome` | `won` or `recovered` (exit 0), `not_yours` (exit 1), `refused` (exit 2) |
| `id`, `branch`, `worktree` | the feature, its claim branch and the checkout on this host; empty when not held |
| `checkout_ready` | the worktree exists; false on a held claim means do not launch an agent |
| `code`, `fix` | present exactly when something failed, including a held claim without its worktree |

`kit finish --json` keeps its success object. On failure it prints `code`, `fix`,
`candidate` (the commit checked or pushed) and `publication`: `confirmed`, `unconfirmed`
or `not_attempted`, which says only that this run sent no push. A confirmed publication
can still fail its final audit. Open a pull request only on `published: true`.

Stable codes, for callers that act differently on them:

| Code | Meaning |
| --- | --- |
| `claimed` | another claimant holds the feature; choose other work |
| `stale_checkout` | this trunk checkout differs from the published trunk; update it, then retry |
| `remote_unreachable` | the remote did not answer; retry when it does |
| `publication_unconfirmed` | a push was sent and its outcome is unknown; retry from this clone to reconcile |
| `not_owner` | the claim records a different `KIT_ACTOR`; choose other work, and never write to it |
| `other` | anything else; `fix` is human-readable and not an interface |

New codes may be added; treat an unknown code as `other`. `recovered` is a claim this
clone already held from an earlier attempt, or one whose `KIT_ACTOR` owner resumed it from
another clone. `kit next --json` items with a claim carry `owner`, the actor recorded at
acquisition, absent when none was. Actors are described in `kit help dispatch`.

## Release boundary

Submitted means awaiting review. After human merge, the release operator validates trunk,
publishes the version and verifies its installation. Required checks and remote merge
permissions are release conditions; local fixtures do not certify live enforcement.

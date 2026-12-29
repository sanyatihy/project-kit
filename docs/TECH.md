# TECH

Current contracts and implementation constraints. Plans live in [features/](features/);
command usage lives in `kit help <command>`.

## Structure

One Go binary; git is the only runtime dependency. Markdown and git hold all state.
There is no database, queue, service or runtime orchestration.

```
cmd/kit/       CLI dispatch, help, rendering and conformance tests
internal/kit/  feature parsing, git operations, lifecycle, board, audit, scaffolding
assets.go     embeds templates from the repository root
templates/   project documents, help topics and Go/Python scaffolds
```

`internal/kit` is one package, split by subject. All git subprocesses go through git.go.

## Enforcement

Prefer remote permissions, then command refusals, then prose. Agents can bypass kit
with raw git. A printed recovery command must preserve the refusal's guarantees:
never tell a losing claimant to delete the winner's branch. Runtime panes and restarts
belong to the agent runner, not kit.

## Documents and lifecycle

- One feature per `docs/features/NNNN-name.md`. Fields: id, title, status, created,
  submitted, needs. Frontmatter carries data only; guidance stays in HTML comments.
- Lifecycle: Parked ↔ Draft → Submitted; Dropped retires unbuilt work. Submitted on a working
  branch means awaiting review; Submitted on trunk means integrated and frozen.
  Reopen returns an unmerged submission to Draft and clears its date.
- Park and activate commit only the complete, unstarted target on a planning branch.
  They reject claims, dirty target files and unreadable remote state, and require the
  current trunk as an ancestor. Retries after a committed transition are no-ops.
  Parking preserves plan content; activation needs merge before claims become eligible.
  Parked remains document-validated, appears separately on next with its Log reason,
  and does not age as stalled work. It satisfies no implementation dependency.
  Next retains observed ownership; parked-claim fails strict audit when a claim races
  parking review. Unknown integration is reported without guessing shared availability.
- Legacy Shipped/shipped: remains readable; ship/reset alias submit/reopen with the same
  guards. Invalid-status repair requires `--repair`; Dropped cannot be reopened.
- Submit, drop, reopen, park and activate own status changes and commit them. Submit requires a clean
  tree and the feature's branch. A failed status commit names the file to preserve.
- Mutations require an unambiguous document: duplicate ids or frontmatter keys refuse.
  Read-only lookup may return the first match so diagnostics remain available.
- Next, claim and submit share plan validation. Malformed dependencies, cycles and
  ambiguous plans block work; submit also rejects blockers and unwritten sections.
  Problem, Design and at least one Tasks box are required to build. Comments and fenced
  examples do not count. Plan-completeness audits apply to committed, nonterminal docs.
- A free feature is reported with the live claims already changing a file it names in
  backticks under `## Design` or `## Tasks`. The two sides differ in kind: the claim's
  files are its branch's diff against the trunk, the feature's are author prose, so this
  warns and never refuses. A token is a path only if it names a file present in the
  checkout — measured 2026-09-10, 35 of 83 docs here name any, median one, which bounds
  what it can see. A branch carrying only its own doc has changed nothing to meet. The
  claim resolves through `claimProgressRev` before any diff, because another agent's
  claim exists here only as `refs/remotes/*`; that revision and its diff are memoised per
  read, since the board asks both once per ready feature.
- Task order is execution order; the first unticked box is next. One box is one commit.
  `needs:` declares prerequisites, satisfied only by Submitted documents on trunk and
  in the current checkout. Submission on a work branch does not unlock dependents.
  Shared files alone do not create dependencies; there is no global concurrency cap.
- A question is an unticked box under the feature's own `## Open questions`, so the doc
  is the id and nothing scans prose for one. Every open box blocks; a plain bullet is not
  a box and blocks nothing. Only the leading date is parsed, and an undated box blocks
  without ageing. `block` writes and commits under a lock beside the doc, replacing the
  file by rename: appending to a section is read-modify-write, and concurrent writers
  otherwise lose questions and expose a half-written doc. It refuses a terminal doc,
  which cannot be claimed and is frozen on trunk. Section writes locate a heading through
  the same fence and comment masking the parser uses, so a heading quoted in an example
  never receives one. Answer in the plan, tick the box and commit both before resuming.
  On a claim's own never-submitted checkout `block` then pushes the branch; a failed push
  exits 2 with the question committed, and asking it again adds no box and retries the
  push. For another checkout's claim the board adds the open questions at its remote tip
  to this checkout's own, so it never offers what `start` refuses. Commands keep this
  checkout's copy, so a holder's retried `start` still resumes. `docs/INBOX.md` is
  retired; `inbox-retired` reports one that survives, because `init` cannot delete what
  it did not write.
- Pause commits this checkout's whole tree, records `— paused: <why>` in the feature's
  `## Log`, pushes the branch and verifies the advertised tip. It keeps the claim and
  writes no status: paused work is unfinished, and a submission states the opposite. The
  reason is read back from the Log the way parking's is, and the board shows it under a
  claim that is still yours. No remote is reported, not failed — the commit is what
  protects the work. Resuming needs no command: the board reports the pause only while
  the claim's tip is still that `Pause` commit, since the Log holds every pause the
  feature ever had and cannot say which is current.
- The stack is detected from the marker file `init --stack` writes — `go.mod`,
  `pyproject.toml` — because init is not run again and nothing else records the choice.
  A won claim names that stack's checklist topic. No marker means no guess.
- VISION holds direction; TECH holds current facts; features hold plans; Log holds plan
  changes; PRs hold validation and handoff. Log may be empty; length is not a gate.
  Integrated feature history is frozen. The one-time prose compaction is recorded in 0073.

## Guided work

- Start records mode, outcome and base as JSON in `branch.<name>.kitIntent`, written
  before the branch exists; the branch carries no commit for it. Branches started before
  that read the newest first-parent `Kit-Intent:` commit. Plans use plan/<round>; direct
  work uses spike/<outcome>. Both get `.worktrees/<branch>` from the published trunk,
  fetched if absent, whatever the invoking checkout's state; a retry returns the same
  worktree. Approved ids reuse claim guards.
- With no history, start creates and publishes an empty main through exclusive ref
  creation and starts in place: the index and working files remain on the first review
  branch. Existing
  history, conflicting branches and unknown remote state refuse unsafe setup.
- Plan finish validates complete Draft or Parked plans with unticked tasks, commits only approved
  setup/document paths, audits and pushes. Implementation changes require their own route.
- Work finish on an unharvested recorded spike gates, audits and pushes it with no doc and
  no id; its outcome is the PR title. It refuses uncommitted files, and warns above 20
  product commits or 20 changed files. A spike is not listed on the board: without a doc
  a squash-merged one cannot be told from an unmerged one. A partial harvest after
  interruption is resumed. Planning branches cannot be harvested to bypass approval.
  Gate argv runs directly with a 30-minute bound; failure, changed HEAD/branch or dirty
  output stops publication.
- A harvested doc is committed by the Submit, with its status: the only uncommitted file
  finish and submit accept is a feature doc absent from HEAD. Otherwise submission may
  change only lifecycle fields; hook-created commits or other edits refuse publication.
- After submission, commits that only merge the trunk, or that tick a Tasks box absent at
  the stamp, need no reopen and write no commit: finish reruns the gate and pushes. Other
  changes refuse until a box records them or `reopen` revises the plan. Retrying finish
  reruns validation. Reopen writes no Log entry; its commit subject carries the reason.
- Finish skips the gate after a reopen when nothing but the feature doc changed since the
  commit named by the latest Submit's `Kit-Gate:` trailer, and its parsed `## Tasks` is
  identical. Only finish writes the trailer, naming the commit its passing gate ran on; a
  skip carries it forward. A bare `kit submit` writes none, so the gate runs. Audit still
  runs, and the handoff names that commit in `gate_skipped`.
- Finish supplies pr_title from the feature title or Plan: <round>; next repeats the
  feature title for pending review. Agents set the PR title explicitly instead of
  commit autofill, which can select the claim receipt.
- Handoffs report the advertised base, candidate and confirmed publication. They do not
  certify PR creation, approval or merge authority. Disposable pre-receive fixtures
  test denied trunk writes; live hosted permissions still require authenticated evidence. Agents use their forge interface,
  then continue independent approved work from an updated trunk checkout.
- Next adds an action containing actor, kind, checkout and optional argv. A Draft merged
  with open boxes is a checkpoint: its claim stays live, and `stalled` ages it from the
  newest commit citing the id. A claim this clone holds on a feature Submitted on the
  trunk is listed for `kit release`; release accepts a squash merge when a trunk commit
  touching the doc carried every file the branch changed as the branch has it.
- A trunk checkout behind or diverged from the published trunk is one line in `next`
  (action `update_trunk` when behind only) and `checkout-stale` in `audit`, never a
  per-feature blocker. Offline or unreadable state still blocks each free feature.
  A detached HEAD ahead of the trunk is a CI merge ref and is not reported.
- `stalled` is quiet while a claim's tip is its Pause commit. An unclaimed Draft whose
  newest Log entry is a pause shows that reason on the board.

## IDs, claims and recovery

- New reserves `refs/kit/ids/<id>` remotely before writing the doc. Exclusive ref creation
  allocates the id; the disk scan only chooses a starting point. Reservations outlive docs.
- Reservation objects name the id, title and date over git's empty tree; legacy backfills
  may point directly to that tree. Ask git for its hash to support SHA-256 repositories.
  Init backfills existing ids. No remote means local allocation without cross-clone safety.
- Reservation reads fetch and mirror their namespace once per repo read. Dropping an id
  rewrites its ref to a commit whose body carries `Dropped: <why>`, leasing the observed
  tip; the ref is never deleted, so the number is never handed out again and needs no
  age horizon. A doc on any branch tree refuses it. Deleted or reverted historical docs
  alone do not hold an id. A Submitted doc absent from the trunk can be dropped without a
  reopen.
- New claims use `work/<id>`, independent of title and filename. Legacy filename branches
  remain valid claims and prevent a second acquisition. Writers upgrade together.
- Acquisition pushes a unique empty receipt commit. `refs/kit/claims/<id>` preserves the
  attempt; `refs/kit/owned/<id>` preserves confirmed ownership across rebases. An unknown
  push outcome retains evidence; retry reconciles it with the remote.
- A won or resumed claim tracks its own remote branch, written as config because the
  remote-tracking ref may be absent. Pushes still name the refspec, `HEAD:refs/heads/<branch>`:
  a bare push follows `remote.*.push` and can reach the trunk. The protocol pushes
  each box commit until the first submission; after it, reopened or not, neither that
  push nor `block` publishes, while `finish` and `pause`, the explicit handoff, still do.
  A `Submit <id>` subject in HEAD's history, compared exactly rather than by `--grep`,
  marks it; unreadable history counts as submitted.
- Only a confirmed competing winner permits cleanup of an unchanged, unoccupied losing
  attempt. A worktree failure cannot undo a won claim. Receipt commits and their empty
  rebased equivalents are bookkeeping, not product work.
- Claim requires a committed plan on trunk and HEAD equal to the advertised trunk tip
  online, or local trunk offline. Board eligibility uses the same PlanLanded predicate.
- Any branch name citing an id (four or more digits) is a claim. One feature per checkout; new refuses
  a foreign claim branch. Planning uses `plan/<round>` without an id. A spike is neither
  trunk, a plan branch nor a claim; harvest assigns its id and feature branch afterward.
- Harvest writes the doc with completed task boxes and commits nothing; uncommitted
  product files refuse it. With no history it first creates an empty trunk review base
  and commits the product files under the first box. A renamed branch's upstream is set
  to its own name on the remote. Existing claims and detached HEAD refuse harvest.
- `protocol-stale`, `inbox-retired` and `retired-file` name one upgrade route: a spike
  that runs `kit init .`, commits and finishes. `retired-file` reads `features/README.md`
  and `features/TEMPLATE.md` only when they mention the kit.
- A won claim uses `.worktrees/<branch>` under the main worktree and adds `.worktrees/`
  to `.git/info/exclude`. An existing matching worktree is success; other files are preserved.
- Ownership for submit is exact branch equality, including the branch named by rebase
  state. Release instead requires a local branch created by this clone; a remote ref alone
  proves neither ownership nor permission to delete another agent's work.
- Release refuses uncommitted files and unmerged commits, including doc-only changes.
  `--discard` permits unmerged commits, never foreign ownership or dirty worktrees. The
  remote delete leases the observed tip. Current and custom worktrees are kept detached;
  local ref deletion leases the checked tip. Incomplete cleanup names a kit release retry.
  The local branch must contain the advertised remote tip before deletion.
- Reopen checks the published trunk before changing a submission; missing objects or
  unknown integration evidence refuse. Reopen, submit and drop reject foreign claims.

## Board, audit and git

- Next and audit read one repository, from any subdirectory. Every next state includes
  an instruction, shared by text and JSON. Missing `docs/features` exits 2.
- Claims and review states use advertised remote branch tips, not stale remote-tracking
  refs. Board progress and last-moved use a local head when it contains the advertised
  tip; behind or diverged heads keep the remote answer, and unfetched objects give no
  count. Other checkouts' uncommitted ticks are excluded. Review and audit retain the
  published anchor, so an unpushed submission does not enter awaiting review.
- Claimed items in yours, taken and blocked add `published: {done, total, moved}`, all
  read from the tip advertised by the remote claims push to, so it is the same from every machine and
  never uses local work. Otherwise `published_unavailable` names the cause: `offline`
  (--offline or no remote), `unreachable`, `unfetched` (tip object absent) or
  `unpublished` (the remote carries no such branch). The doc is found on the tip by id, as
  the claim may rename it; none, several or unreadable is `unfetched`, never 0/0.
  No fetch is added; `done`, `total` and `moved` keep their 0081 meaning. On the
  holder's checkout, guidance names `git push` while its never-submitted claim is strictly ahead of
  that tip. It is no audit check: being ahead between commit and push is healthy.
- Board items carry an optional `worktree` path relative to the surveyed repo root,
  from the batched NUL-delimited worktree listing. Taken entries print it; guidance
  counts held claims and names `kit release <id>` for an absent agent. A checkout path
  does not grant ownership or route another agent into that checkout.
  Read liveness from git history across branches, never document mtimes reset by merges.
  Orphan claims require positive evidence from the branch's own tree.
- Review distinguishes local revision, unpushed submission, published review and
  integration, including squash merges and retained feature branches.
- Author identity and current branch can label one's own work, but shared credentials
  defeat identity separation. Humans merge; remote permissions and required checks
  enforce that boundary against raw git. Kit can enforce only its own commands.
- Failed remote reads label cached claims and unknown handoffs. Explicit offline output
  labels its reduced coverage (`offline: true` in JSON). Neither establishes remote absence.
  Strict online audit fails on an unanswered remote; offline audit names omitted checks.
- Audit leaves project files unchanged; online reservation checks may refresh refs.
  Help is generated from the registry in audit.go.
- **Checks are a table, not a function.** `featureChecks` runs per feature and `repoChecks`
  once per project; each entry names the registry codes it can report, and a test fails the
  build if a registered check has no implementation or two claim one code.
- One defect produces one actionable finding. Severity reflects damage; age is advisory.
  Delete checks for states nobody may repair. Missing VISION and AGENTS.md share
  no-protocol; question checks skip frozen docs, whose questions nobody may correct,
  and question-stale skips Parked plans, which wait for the operator by design;
  split-claim and id-mismatch are HIGH. Keep issuer patterns in audit.go, never templates.
  `needs-unstated` is LOW because a citation alone cannot prove a dependency. It reads
  Problem and Design only for nonterminal plans. Secret checks use issuer-specific shapes.
  `doc-long` is LOW and reads Drafts only, and within them only prose the trunk does not
  already hold: a doc absent from the trunk, or a section that differs from its trunk
  copy. An approved plan is never judged for style. It flags a table rule in Problem, a
  Design prose block of more than three sentences, more than twelve task boxes, or an
  HTML comment outside fences and code spans. `finish` refuses it on the docs it
  submits or publishes. Lists, tables, quotes, fenced code and code spans are not prose.
  A sentence ends at `.`, `?` or `!` before whitespace. It never counts words.
- `frozen-doc` reports a Submitted-on-trunk doc only when it differs from both the trunk
  and the merge-base, so a doc merged after the last pull is staleness, not an edit.
- Every kit command `audit` or `next` prints is parsed against that command's `--help`
  options by a conformance test over every registered check's case.
- Unreadable docs produce HIGH findings and skip other feature checks. Terminal docs
  retain frontmatter and secret checks. Frozen-doc compares against published trunk
  online or local history offline; deleted docs and unreadable evidence remain findings.
- Status-uncommitted compares working documents with HEAD using batched tree reads.
  Submitted dates must be present, parseable and not in the future; tech-drift ignores
  future dates. A completion finding requires actual Tasks boxes.
- JSON fields keep their types and meanings: empty board groups are `[]`; unavailable
  moved timestamps are omitted; read failures populate error and exit 2. Additive fields
  are allowed; human-readable wording is not a parsing interface.
- Exit codes: 0 success; 1 completed negative result (a feature that is not yours — lost,
  or refused over its plan — or a strict HIGH finding); 2 a refusal over this checkout or
  an incomplete operation. An interrupted claim is not a confirmed loss.
- Git path output uses `-z`. Git reads are batched; adding unclaimed features must not add
  subprocesses. Remote listing and reservation refresh each run at most once per read, and
  audit runs them concurrently.
  The process-growth comparison uses 30- and 130-feature boards with identical claims.
- **`exec.CommandContext` kills git and nothing git started.** `git-remote-https` outlives
  it holding the stdout pipe, so `cmd.Output()` blocks for ever: `next` against a
  black-holed remote came back in 75s against the 15s its help promises, and in 15.05s
  once every git command set `cmd.WaitDelay`. The delay comes out of the bound, not on
  top of it.
  Remote calls are bounded at 15 seconds; other reads at 30. Commit, push and worktree
  creation run hooks and get 10 minutes. Every git runs with `GIT_TERMINAL_PROMPT=0`, and
  the reservation fetch disables gc and maintenance. A 5s timeout excluded a working SSH remote
  measured at 5.58s. Inject dates into logic.

## Scaffolding and parsing

- Init exclusively creates missing files, preserving existing files and dangling symlinks.
  No command writes through a symlink: docs and AGENTS.md are replaced by rename from a
  random temp file after an `Lstat`, and a `.worktrees` that is not a directory gets no
  worktree.
  It owns the document layout; submit's TECH creation is a legacy fallback. Only the
  Work protocol section is refreshed; house rules and following sections survive.
  Virgin projects audit clean: unfilled-vision and no-protocol wait for features.
- AGENTS.md has a project title and refresh marker; CLAUDE.md is its symlink. Protocol
  detection ignores quoted markers, fences and HTML comments. Staleness reports which
  side is newer; never refresh a newer project protocol from an older binary.
- Stack metadata declares files, entry-point globs, keep directory and pipelines. Python
  uses `src/*/__main__.py`; generated entry-point tests run outside the source tree.
  Existing applications receive neither those tests nor an interpreter pin.
- Forge selection uses explicit choice, existing CI, remote host, then project path.
  Unknown forge writes no CI and reports it. Stack scaffolds include their gitignore;
  docs-only init ignores editor and OS debris. Deployment scaffolding is excluded.
- Generated CI runs `make check`, then installs the kit at the release that generated it
  and runs `kit audit --strict` over a full-history checkout. A development or dirty
  build pins `@latest`. The pin is bumped by hand, like the linter's.
- Templates cannot be valid Go packages or nested modules: use gomod, gitignore and
  main.go.tmpl. Embed from assets.go because go:embed cannot reach a parent directory.
- Frontmatter closes only on a line exactly `---`; writes stay inside it. Trailing comments
  require two spaces before `#`. Backtick and tilde fences hide headings and task examples.
  Preserve `title: Fix #123 crash`; a setext underline must not close frontmatter.
- CLI parsing accepts flags after positional arguments. Requested help uses stdout;
  bad-flag usage uses stderr. Shipped references cite rule names, not list numbers.
- Help topics and protocol paths must resolve through embedded content or scaffolded files.
  Checklists are review aids, not executable task boxes. Tests protect reachability,
  parsing and refusals, not prose length or wording counts.
  Feature outcomes and splitting rules live in the unchanged AGENTS protocol. Optional
  check/checked predictions were removed after zero of 82 docs used them; do not restore ceremony.

## Dispatch JSON

- `start <id> --json` and failing `finish --json` print one object on stdout and nothing
  else; exit codes match the prose commands. Readiness (`checkout_ready`) is separate from
  acquisition: a worktree failure never turns a won claim into a failure.
- A stable code travels as a wrapped error (`coded` in `internal/kit/outcome.go`) set where
  the cause is known; `ErrorCode` reads it through any wrapping and defaults to `other`.
  Wording never decides a code. A foundation refusal is `remote_unreachable` when the
  remote did not answer, `stale_checkout` on a trunk checkout otherwise.
- A finish failure from the gate onward carries its candidate and publication state
  (`publicationError`), so a gate that moves HEAD still reports the commit it checked.
  Earlier failures report HEAD as `not_attempted`.

## Roles and policy

- `docs/POLICY.md` is read from the trunk as this clone last fetched it, with no network
  call: the picked remote's default branch (its `HEAD`, else main or master), else local
  main, else local master. Never a checked-out branch, in any worktree, so a plan, spike or
  claim branch neither carries its own policy nor imposes one. A project without a remote
  must name its trunk main or master for its policy to apply. Each candidate is listed
  exactly with `for-each-ref`, because one broken ref makes `show-ref` fail for all, then
  its commit is verified: a candidate that exists but cannot be read, or a git failure
  other than absent, is `policy_invalid` and never falls through to the next. No trunk
  found, or no file on it, is no policy: no gate, `KIT_ROLE` unread, review unreported. A
  merged change reaches a clone at its next fetch.
- The gate is skipped only when the command's own flag parse would print help, so
  `--help` as a flag's value or after `--` is gated.
- The format is strict: `key: value` lines, blank lines and `#` headings ignored, and
  `review slots` (a whole number from 1 to 999999, default 3) the only key. An unknown or
  duplicate key, a malformed value, or an entry that is not a regular file is
  `policy_invalid`, which refuses every gated command until a reviewed merge repairs it.
- `roleTable` in `internal/kit/policy.go` is the one table of gated operations and the
  role each needs. `gateCommand` in `cmd/kit/policy.go` is the one caller: it runs in the
  dispatcher before any command, classifies `start` by its flags, skips `--help`, and
  answers in JSON for `start <id> --json` and `finish --json`. With a policy, an unset
  `KIT_ROLE` is a worker and an unknown value is `role_refused` everywhere. Both codes live
  in policy.go, not outcome.go, and both exit 2.
- The review cap is advice. `next` adds `review: {slots, awaiting, state}` when a policy
  exists, `state` being room, full or unknown; unknown when offline, the remote did not
  answer or the policy is invalid, never room. The count is its own read, not the board's:
  each remote branch citing an unintegrated feature, at its published tip, with the doc
  found by id (`tipDoc`), Submitted and not reached by the trunk. An unfetched tip or no
  single doc for the id is unknown; an unfetched trunk merge only over-counts. With no
  remote, the board's local list is the count. An advertised branch citing an id that no
  readable feature matches is unknown too, never skipped. The count is advice and can
  over-count until a fetch. Only a board whose action would be `start`
  is turned into `wait`; claimed work is never told to stop. `start` warns on stderr,
  which costs one more remote listing only when a policy exists.
- `init` writes the policy only when `docs/features` did not exist before it ran, so a
  re-run never imposes a gate nobody reviewed. The conformance harness's `run` sets
  `KIT_ROLE=lead`, because most fixtures commit what init wrote; role tests use `runAs`.

## Actors

- `KIT_ACTOR` names the agent (0100), self-asserted and checked only as one trailer line
  with no surrounding space. Unset or empty, every rule below is skipped and a claim stays
  bound to the clone. `internal/kit/owner.go` holds all of it.
- The claim receipt, and the Submit that first commits a harvested doc, carry
  `Kit-Actor: <name>`. The owner of a harvested claim is the actor whose `finish` first
  publishes it. `receiptAt` reads the owner: the newest receipt for the id in the claim
  tip's whole ancestry in topological order, or failing one the newest `Submit <id>`
  naming an actor. A re-acquisition descends from any older receipt, and a checkpoint
  merge plus the fast-forward after it leave the receipt off the first-parent line.
  Commits since the trunk are read first. Subjects and the trailer are parsed in Go, so
  neither grep nor trailer config changes the answer.
- Unknown is not unnamed: a tip this clone has not fetched, or a shallow history holding
  no receipt, is an error naming `git fetch` or `git fetch --unshallow`.
- `ownerRefusal` is the one decision. A caller naming no actor always passes; a named
  caller is refused another actor's claim (`not_owner`) and one whose owner is unknown.
  The board decides through it (`heldBy`) for `yours`, `mine`, `claiming`, awaiting-review
  `mine` and retained claims, and reports an unknown owner in `taken` with what to fetch.
- A retried claim checks the exact receipt it reuses, in `resumeClaim` and
  `prepareClaim`. A confirmed receipt naming the caller is trusted only while the remote
  tip records the same owner, and a named claim whose local branch lacks the remote tip
  refuses to resume rather than fast-forward. In a clone with no receipt, a remote claim
  naming the caller is adopted: the branch is made at the remote tip, the receipt becomes
  this clone's `refs/kit/claims/<id>`, and the claim resumes as `recovered`.
- `pause`, `release`, `submit` and `finish` refuse before touching anything unless a named
  caller owns every copy they could act on: the remote tip (fetched when missing; an
  unreadable remote is `remote_unreachable`), this clone's branch and its receipt.
- `next --json` items with a claim carry `owner` when one is recorded and readable.

## Verification and release

```sh
make check    # fmt-check, pinned lint/vet, race tests and conformance
make gitcount # git subprocess growth across board sizes
make vuln     # pinned vulnerability scanner
make audit    # strict online audit using this checkout's source
make install  # reinstall the shared kit binary after merge
make release TAG=v1.0.0  # complete gate, validated trunk tag, verified push
```

CI runs Makefile CI_STEPS: check, vuln, audit. Missing or failed checks fail the gate.
The Go linter is pinned at v2.12.2; govulncheck at v1.7.0. Scaffolded CI is bounded at
15 minutes. Build with CGO_ENABLED=0, -trimpath and stripped ldflags.
Version falls back to Go build metadata when unstamped.

- **`CGO_ENABLED=0` must not reach `make test`.** The race detector needs cgo on
  linux/amd64 but not darwin/arm64, so a file-level export passes locally and fails CI.

**The conformance suite** (`cmd/kit/conformance*_test.go`) builds the binary once and drives
it with the test suite’s race mode against throwaway projects, asserting on stdout, stderr, exit codes and the files left
behind. In-tree, because an external script is deleted without anything noticing. Four
properties are load-bearing. `TestEveryRegisteredCheckIsExercised` compares the cases
against `kit.Checks` both ways, so a check with no test fails the build. Every audit case
starts from the same clean project, which must report nothing. Every test is independent —
own `t.TempDir()`, no `os.Chdir` or `os.Setenv`, binary built once behind `sync.Once`.
**And the binary under test gets `gitEnv()`, not `os.Environ()`**: it used to inherit the
developer's `~/.gitconfig`, so three tests — including the one written to catch the
`release` deletion bug — passed only on a machine whose `init.defaultBranch` is `main`.

Coverage of the driver process is not coverage of the tested binary; no percentage is reported.

The module is public: `go install …/cmd/kit@latest` needs no credentials and resolves to
the newest tag. After merge, reinstall and publish a tag.

Release binds the complete gate and annotated tag to one clean published trunk commit.
Retry reuses the same tag; conflicts and unreadable state refuse. Verify the remote tag
object and exact-version installation. Tag-stale currently reads local tags; its remote
visibility limitation remains in BACKLOG.

`kit help compatibility` owns supported versions, stable v1 interfaces and coordinated
upgrades. [RELEASE.md](RELEASE.md) owns the post-merge publication procedure.

# project-kit

This repo is the kit itself. **Read this routing rule before anything else.**

- **Asked to bootstrap or set up a project at another path?** Follow
  [Bootstrapping another project](#bootstrapping-another-project). Change nothing in this
  repo, and ignore the `## Work protocol` below — it governs work on the kit, not on the
  project you were asked about. You do not need to be in this directory: `kit` is on
  `$PATH`.
- **Asked to change the kit?** See [Changing the kit](#changing-the-kit), and run
  `kit next` here for the current plan.

## Bootstrapping another project

```sh
kit init /path/to/project              # docs only
kit init /path/to/project --stack go   # also Makefile, go.mod, cmd/, CI
```

**Never delete or clear the target directory first.** `kit init` creates what is missing
and overwrites nothing you wrote, so it is safe on a directory that already has files and
safe to re-run. Emptying a target to "start clean" destroys work and is never required.

Then work **inside the new project**, not here. Run `kit next` there: it names the first
step, and the `## Work protocol` in *that* project's `AGENTS.md` governs the rest. Never
invent product decisions on the human's behalf — ask with `kit block <id> "<question>"`.

## Changing the kit

```sh
make check     # fmt-check, lint, unit tests, conformance suite — the whole gate
make install   # go install ./cmd/kit
make release TAG=v0.3.0   # gate, then cut and push the tag `@latest` resolves to
```

**Run `make install` after anything lands on `main`.** `kit` on `$PATH` is one binary
shared by every project, so a merged change reaches none of them until it is reinstalled.
`docs/TECH.md` records what that cost once.

**Cut a release tag when a round lands on `main`.** An install resolves to the newest tag,
so a round that merged and was never tagged reaches nobody. This is a fact about a Go
module installed with `@latest`, not about every project, so it lives here rather than in
the protocol below.

Three constraints that are easy to trip over:

- Files under `templates/` must not be valid Go package files or a nested module, or
  `go vet ./...` compiles them. Hence `gomod`, `gitignore`, `main.go.tmpl`.
- Templates are embedded through `assets.go` at the repo root, because `go:embed` cannot
  reach a parent directory from `cmd/kit/`.
- A new check goes in the registry in `internal/kit/audit.go`, never as a bare string.
  `kit help checks` prints from it, and `TestEveryRegisteredCheckIsExercised` fails the
  build for a check with no conformance case.

<!-- The section below is written by `kit init` from the kit's own template. Edits inside
     it are lost on the next run; durable house rules go above this comment. -->
## Work protocol

Run `kit next` at the start of every session and after finishing or releasing work.
It names the feature and next task. `kit audit` reports drift; `kit help <command>`
explains a refusal. Fix its cause rather than bypassing it with raw git or hand edits.

### Planning

Plan when asked. For work that began without a plan, use the spike route below.

1. Read `docs/VISION.md` first. A feature is a verifiable improvement serving its
   outcomes or constraints: a capability added or removed, an exposure closed, a failure
   eliminated, or a measurable gain in performance, cost or maintainability. State who
   benefits and what observable result proves the improvement.
2. Prefer the largest coherent outcome a reviewer can safely assess in one pull request.
   Keep implementation layers, migration, tests and documentation as task boxes within
   that feature. Split when outcomes have independent value, need separate approval, or
   cannot be reviewed safely together. Do not split merely to give each agent a doc.
   A feature doc holds decisions worth approving before building; a small change with no
   such decision can be a task box or recorded direct work through the spike route.
   Removing an integrated feature is new work citing its frozen doc; `drop` only retires an unbuilt plan.
3. Start the round with `kit start --plan "<round>"` and work in the checkout it prints.
   For a new repo, it publishes an empty trunk base and preserves setup files for the
   first PR. Draft the whole round with `kit new "<title>"` on that `plan/<round>` branch,
   whose name contains no id (four or more digits). Fill `needs:` with prerequisite feature ids; leave
   it empty when work can start independently. Keep every draft `status: Draft`.
4. Run `kit finish` to validate, commit and push the planning round; open one PR for
   human review. Planned features require the human's approval through that merge before implementation starts. After it
   merges, return to a trunk checkout, pull with --ff-only, and run kit audit and kit next.
5. Put uncertainty in the feature's `## Open questions`. Use `kit block <id>
   "<question>"` for a decision only the human can make: it writes a dated box there
   and commits it; on its claim's checkout before the first submission, it also pushes.
   An unticked box blocks that feature and nothing else. Never invent a product decision
   to unblock yourself. Once answered, record the decision in the affected plan and tick
   the box: on the claim by the agent holding it, otherwise through
   `kit start --work "<outcome>"` and `kit finish`.
   Integrate that answer into a paused checkout before resuming.

### Taking work

6. From an updated trunk checkout, take a feature with `kit start <id>`. Read the exit code:
   - **0**: the claim is yours; work in the worktree the command names.
   - **1**: it is not yours; run `kit next` and choose different work.
   - **2**: the command could not run; fix the reported cause before retrying.
   A claimed branch or worktree belonging to another agent is not yours to clean up.
7. Each agent works in its own checkout. Do not share a working tree, index or claim.
   A branch citing an id (four or more digits) is a claim; recorded direct work and spikes cite none.
8. For directly requested changes, exploration and plan corrections, use `kit start
   --work "<outcome>"` and work in the checkout it prints. Commit under subjects naming
   what the work does; `kit finish -- <gate argv>` publishes it with no doc and no id.
   When it carries decisions a reviewer should approve, run `kit harvest "<title>" --box
   "<outcome>"` before finishing and fill Problem and Design; finish commits the doc
   with the submission. Do not turn a pending plan into a spike to bypass approval.
   `kit harvest --nothing "<what it showed>"` records a discarded spike.
9. `KIT_ROLE` and `KIT_ACTOR` are set by whoever started you; never set or change them
   yourself. One actor name is one agent. On `role_refused` or `not_owner`, do not retry
   under another role or name: ask with `kit block <id> "<question>"` or report to whoever
   started you. When `kit next` says to wait because review is full, start no new work.

### Doing the work

10. Read the feature doc for its design and `docs/TECH.md` for the system it changes.
   Read `kit help go-checklist` or `kit help python-checklist` before writing code.
11. Do the first unticked Tasks box. Tick it in the commit implementing it, then continue
    to the next box until the feature is ready for review or blocked. One box, one commit;
    the subject names the outcome. Explain only what the diff and feature doc cannot.
    Until the feature's first submission, push each box commit with `git push <remote>
    HEAD:refs/heads/<claim branch>`, as `kit next` prints it: the push is how every other
    machine reads its progress. After it, even reopened, neither these pushes nor `kit block`
    publish; `kit finish` does, and `kit pause` stays the explicit handoff.
12. State assumptions and an observable definition of done before coding; verify it.
    Change only what the task requires. Match the project's style and avoid speculative
    abstractions or adjacent cleanup.
13. Discovered work becomes a task box, a new feature, or a BACKLOG entry. Append a box
    unless it blocks the work below. Revise an incorrect task in its own commit with
    the reason in Log; never silently delete unfinished work.
14. Use `kit drop <id> "<why>"` for a plan that should not be built. Use `kit release
    <id>` to surrender untouched work. To pause work with changes, run `kit pause
    "<why>"`: it commits the tree, records the reason, pushes and names what remains,
    keeping the claim. Then open the pull request unfinished.
15. Never put real secrets in docs. Name the variable and where its value lives.
    Only `kit submit`, `kit drop`, `kit reopen`, `kit park` and `kit activate` write
    status and submitted fields.

### Finishing and review

16. Before submitting, move durable facts to `docs/TECH.md`; leave only changes to the
    plan in Log, which may be empty. Put validation and review context in the PR.
17. Run `kit finish -- <gate argv>` with the project's actual gate executable and arguments.
    It requires complete tasks and a clean tree, runs the gate and strict online audit,
    submits, and verifies the push. A failed or incomplete check is not a pass. Explicit offline
    audits cover local checks only; complete the online audit before handing off to review.
18. Push the branch, open the pull request, and hand it to the human reviewer.
    `submit` records readiness for review; the feature is integrated only after merge.
    You never merge your own work.
    With no remote or forge access, report the incomplete PR handoff and preserve the branch.
    Review waits apply to that feature. Return to a clean, updated trunk checkout, run
    `kit next`, and continue independent approved work without waiting for that merge.
19. For review changes before merge, add a Tasks box naming each change, tick it in the
    commit that makes it, and run `kit finish` again; no reopen is needed. Run `kit
    reopen <id> "<why>"` only to revise the plan itself. A prose-only revision that
    leaves Tasks and every other file untouched needs no Log entry, and `kit finish`
    skips the gate for it. A Submitted doc on the trunk is frozen history; further
    changes need a new doc citing it.
20. After any merge, return to a trunk checkout, pull with --ff-only, then run
    `kit audit` and `kit next`. Dependencies unlock only once their merged work is here.
    Release your retained merged claims with `kit release`; custom checkouts are preserved.
    A Draft may merge as a checkpoint: its claim carries on, so merge the trunk into it
    and continue; never mark missing validation complete. Duplicate ids from offline drafting must be
    resolved before either doc is claimed.

### Writing

- Keep decisions, constraints and measurements; omit narration recoverable from git.
- Give each fact one home: TECH for what remains true, the feature for its plan, Log
  for a change to that plan, and the PR for validation and handoff.
- Cite another feature by id instead of copying its reasoning.
- A comment explains a contract or constraint the code cannot express.
- Prefer enforcement in the tool to another rule in this protocol. Kit can refuse its
  own commands; remote permissions and required checks enforce who may merge.

`kit help template` gives the doc format, `kit help backlog` the deferred-entry format,
and `kit help checks` the audit checks and their limits.

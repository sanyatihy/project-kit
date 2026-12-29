# Roles and the policy

`docs/POLICY.md` is the operator's reviewed policy for a fleet of agents: who may plan, and
how much review may queue. Kit reads only the trunk's copy. Without one on the trunk there
is no gate, `KIT_ROLE` is not read, and every command behaves as before.

## Roles

`KIT_ROLE` is `worker` or `lead`. With a policy on the trunk, an unset `KIT_ROLE` is a
worker, so a forgotten variable never grants more. A human planning by hand sets
`KIT_ROLE=lead`.

    worker  start <id>, claim, start --work, harvest, pause, block, release, reopen,
            submit, finish
    lead    everything a worker may, and start --plan, new, drop, park, activate

`next`, `audit`, `init`, `help` and `version` are never gated, and neither is `--help`.
A refusal exits 2 before the command runs, names the role and the rule, and carries the
code `role_refused`, which `start <id> --json` and `finish --json` report in `code`. A
`KIT_ROLE` other than `worker` or `lead` is refused for every gated command.

## The format

One `key: value` line per setting. Blank lines and `#` headings are ignored.

    # POLICY

    review slots: 3

`review slots` is the only key: a whole number from 1 to 999999, and 3 when absent. An
unknown or duplicate key, a malformed value, or a trunk copy that is not a readable regular
file refuses every gated command with `policy_invalid` until a human repairs the file
through a reviewed merge. Kit never edits it.

## The review cap

When the submissions awaiting review reach `review slots`, `kit next` tells agents to wait
instead of starting work (`action.kind` is `wait`, `review.state` is `full`), and
`kit start` warns on stderr. It is advice: kit refuses nothing over it, and the
orchestrator that opens pull requests admits them. When the queue cannot be read —
offline, a remote that did not answer, an invalid policy — `review.state` is `unknown`,
never `room`. The count reads each claim's published tip, finding the doc by id, so local
work never changes it; a claim whose tip is not fetched, or that carries no single doc for
its id, or a claim branch no readable feature matches, makes the state `unknown` until a
fetch. Work already claimed is never told to stop.

## Where kit reads it

`kit init` writes `docs/POLICY.md` only when it creates the project, and it takes effect
when the first round merges. An existing project opts in by merging the file; re-running
`kit init` never adds it. Kit reads the trunk as this clone last fetched it — the remote's
default branch, else local `main`, else local `master` — never a checked-out branch or the
working tree, so an agent cannot widen its own rights by editing the file. A project
without a remote must name its trunk `main` or `master` for its policy to apply. Fetch to
pick up a merged change.

## Protecting the file

Kit's refusals guard honest agents; they prove nobody's identity. The forge enforces the
rest:

- Protect the trunk: require a pull request and an approving review before merging, and
  forbid direct and force pushes.
- Add a CODEOWNERS line `/docs/POLICY.md <operator>` and require code-owner review, so no
  agent's pull request changes the policy unreviewed.
- Give each tier its own forge identity, and agents no merge rights.

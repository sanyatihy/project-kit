# Dispatching agents with kit

Kit is the state a dispatcher reads and the guardrails its agents work within. It runs no
agents. Every step below speaks JSON; human-readable wording is not an interface. Fields
and codes are bound in `kit help compatibility`.

## The loop

1. On the host that will run the agent, from an updated trunk checkout:
   `kit next --json`. Free work is in `ready`, each item with its `id`.
2. `kit start <id> --json` on that same host. The worktree is local to the host that ran
   `start`, so never start on one machine and launch on another.
   - exit 0, `checkout_ready: true`: launch one agent in `worktree`. The dispatcher
     deduplicates its own launches: a `recovered` claim may already have an agent.
   - exit 0, `checkout_ready: false`: the claim is held but there is nowhere to work.
     Do not launch; `fix` says what blocks the worktree.
   - exit 1 (`not_yours`): choose other work. `not_owner` means another actor owns
     the claim, even in this clone.
   - exit 2 (`refused`): act on `code`. `stale_checkout`: update the trunk checkout
     with `git pull --ff-only`. `remote_unreachable` or `publication_unconfirmed`:
     retry from the same clone later. `other`: report `fix` to a human.
3. The agent works the feature under the protocol in `AGENTS.md`, then runs
   `kit finish --json -- <gate argv>` in its worktree.
   - exit 0 with `published: true`: open the pull request titled `pr_title` for
     `branch` against `base`. With `published: false` there is no remote to review on;
     report it.
   - exit 2: open no pull request. `publication` says what this run pushed:
     `confirmed` means `candidate` is pushed, `unconfirmed` that it may be, and
     `not_attempted` that this run sent no push; an earlier run may still have
     published. Fix the cause and retry finish until it reports `published: true`; a
     retry revalidates without a duplicate submission.

Kit has no retry policy. Whether and when to retry depends on the dispatcher's deadline.

## Naming agents

Set a distinct `KIT_ACTOR` per agent, for example `worker-3@gb10`. A claim records the
actor that made it, and only that actor recovers it: in its own clone, or on another
machine, where `start` makes its worktree from the remote tip. `pause`, `release`,
`submit` and `finish` refuse `not_owner` to any other actor. An actor name is one agent
at a time; running it twice is the orchestrator's bug, and kit cannot tell the two apart.
A dead worker is restarted under its own name; kit does not hand a claim to another.

Without `KIT_ACTOR`, and for claims made before it, a claim belongs to the clone that
made it. Finish or release those older claims before running a fleet.

## Not kit's

- Merges and answers to open questions belong to the human, through the forge.
- Starting, stopping and supervising agents, scheduling and concurrency belong to the
  orchestrator.

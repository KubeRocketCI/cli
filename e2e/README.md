# krci CLI — end-to-end test harness

This folder consolidates **all** user-facing scenarios for the `krci` CLI so
that every command, flag, alias, and output contract is exercised at least
once against a built binary.

## Goals

1. **Discover drift early.** Every documented flag in `--help`, every example
   in `docs/`, and every public JSON field is covered by at least one case.
2. **Parallelizable by construction.** Each row in `test-cases.md` is
   self-contained: given the `Command`, `Setup`, and `Expect` columns a
   single worker can run it without touching shared state.
3. **Agent-executable.** Rows are formatted so that a lightweight agent
   (Haiku) can take one row, run it, and emit a structured pass/fail report
   — no human interpretation required.

## Layout

```
e2e/
├── README.md                 — this file
├── runner.md                 — how to dispatch agents against a test file
└── <command>/
    └── test-cases.md         — one table per top-level command group
```

We use the following pattern: each top-level CLI command group owns a
folder — `pipelinerun/`, `auth/`, `project/`, `deployment/`, `sonar/`,
`version/` — and every folder contains exactly one `test-cases.md`. The
folder name matches the command group name verbatim, so
`e2e/<group>/test-cases.md` maps one-to-one to `krci <group> …`. Row IDs
inside each table follow `<GROUP-SHORT>-<SECTION>-<NN>` (e.g. `PR-H-01`
= pipelinerun / help / 01; `AU-V-03` = auth / validation / 03). Adding a
new CLI command group means creating a new folder with this shape — no
changes to `README.md` or `runner.md` required.

## How a run works

The project-scoped slash command `/e2e` wraps the whole flow. From a
Claude Code session in the repo root:

```
/e2e pipelinerun              # every row in one group
/e2e pipelinerun offline      # only offline rows
/e2e pipelinerun portal       # only portal rows (needs auth)
/e2e pipelinerun PR-GE-01     # one specific row
/e2e all                      # every row across every group under e2e/, portal-write rows excluded
/e2e all offline              # every offline row across every group
/e2e branch portal-write      # only the rows that create objects in the cluster
```

The command:

1. Builds the binary if `dist/krci` is missing.
2. Loads placeholders (`PROJECT`, `PR`, `RUN_NAME`, …) from
   `e2e/<group>/fixtures.env` — gitignored, per-developer. Copy
   `fixtures.env.example` to start. Sets `{{RUN_ID}}` once per run:
   `date +%s`.
3. Runs `./dist/krci auth status` once as a preflight for portal rows.
4. Dispatches one Haiku agent per row in parallel per
   [`runner.md`](./runner.md).
5. Aggregates the JSON verdicts and prints
   `N PASS · M FAIL · K SKIP`.
6. After `portal-write` rows, prints the objects they created and the
   cleanup command ([Cleanup of `portal-write` rows](#cleanup-of-portal-write-rows)).

Any `FAIL` is a real deviation between what the CLI does and what the
docs (or `--help`, or the `Example:` blocks) promise.

## Environment classes

The user is responsible for configuring the target environment (portal URL,
credentials). The harness does exactly one preflight check before any
`portal` rows run:

```
./dist/krci auth status
```

If that prints `Status: Authenticated` (exit 0), all `portal` and selected
`portal-write` rows are dispatched. Otherwise they're skipped with a single
reason. No mocks, no fallbacks, no cluster-URL juggling — whatever the user's
config points at is what gets tested.

| Class    | Needs                                                | Examples                       |
|----------|------------------------------------------------------|--------------------------------|
| `offline` | Built binary only. No network, no auth, no portal. | `--help`, unknown-flag errors  |
| `portal`  | `krci auth status` returns Authenticated. Creates nothing. | `pipelinerun list --project …` |
| `portal-write` | As `portal`. Creates objects in the cluster that the CLI cannot delete. Runs only when named: the filter `portal-write` (`/e2e <group> portal-write`, `/e2e all portal-write`) or its row ID; never under an empty filter or `portal`. | `branch create` |

`offline` cases are the backbone: they run anywhere, they're fast, and they
catch the bulk of regressions (argument parsing, flag wiring, help text,
alias plumbing). `portal` cases prove the end-to-end contract.

A `portal-write` row:

- puts `{{RUN_ID}}` in the name of each object it creates, so that a second
  run does not meet the objects of the first;
- names those objects in its Setup column, after `creates`;
- is never re-run (see [`runner.md`](./runner.md) §"Orchestrator
  responsibilities").

### Cleanup of `portal-write` rows

The run ends with the Git branch names that `branch create` rows created, and
this command with the values filled. It deletes only the CodebaseBranches of
`<project>` whose `spec.branchName` is one of the names: the name of a
CodebaseBranch resource is not its Git branch name. Run it yourself with a
kubeconfig of the cluster:

```bash
kubectl get codebasebranches -n <namespace> -o json \
  | jq -r --arg project <project> '.items[]
      | select(.spec.codebaseName == $project and (.spec.branchName | IN($ARGS.positional[])))
      | .metadata.name' --args <git branch name>... \
  | while read -r name; do kubectl delete codebasebranch -n <namespace> "$name"; done
```

`<namespace>` is `BRANCH_NAMESPACE`, `<project>` is `BRANCH_PROJECT` of
`e2e/branch/fixtures.env`. jq 1.6 or later.

## Adding a new command group

1. Copy `pipelinerun/test-cases.md` into `<new-group>/test-cases.md`.
2. Rewrite the rows — keep column order and ID scheme.
3. Re-run `runner.md` against the new file.

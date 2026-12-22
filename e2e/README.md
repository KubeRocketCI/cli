# krci CLI — end-to-end test harness

This folder consolidates **all** user-facing scenarios for the `krci` CLI so
that every command, flag, alias, and output contract is exercised at least
once against a built binary.

## Goals

1. **Discover drift early.** Every documented flag in `--help`, every example
   in `docs/`, and every public JSON field is covered by at least one case.
2. **Parallel by default.** Each row in `test-cases.md` is self-contained. A row
   that needs another row says so in `Setup`.
3. **Checked by a script.** `Expect` has a fixed grammar. The runner checks it
   and no model reads the output.

## Layout

```
e2e/
├── README.md                 — this file
├── runner.md                 — table format, expect grammar, rules for rows
├── run/                      — the runner (`go run ./e2e/run`)
└── <command>/
    └── test-cases.md         — one table per top-level command group
```

We use the following pattern: each top-level CLI command group owns a
folder, and every folder contains exactly one `test-cases.md`. The
folder name matches the command group name verbatim, so
`e2e/<group>/test-cases.md` maps one-to-one to `krci <group> …`. Row IDs
inside each table follow `<GROUP-SHORT>-<SECTION>-<NN>` (e.g. `PR-H-01`
= pipelinerun / help / 01; `AU-V-03` = auth / validation / 03). Adding a
new CLI command group means creating a new folder with this shape.

## How a run works

```bash
make e2e                                        # every group, no portal-write row
make e2e FILTER=offline                         # no portal needed
make e2e GROUP=pipelinerun FILTER=portal
make e2e GROUP=pipelinerun FILTER=PR-GE-01      # one row, and the rows it runs after
make e2e GROUP=branch FILTER=portal-write       # rows that change the cluster
```

The runner:

1. Reads the tables and `e2e/<group>/fixtures.env` — gitignored, per-developer.
   Copy `fixtures.env.example` to start.
2. Runs `krci auth status` first, when a row needs the portal.
3. Runs the rows in parallel and checks `Expect`.
4. Prints `N PASS · M FAIL · K SKIP`, each failure, the skip reasons and the
   created objects. It exits 1 when a row failed.

`/e2e <group|all> [filter]` in a Claude Code session does the same, proposes a
missing `fixtures.env` for `pipelinerun`, and reports the result.

Any `FAIL` is a real deviation between what the CLI does and what the
docs (or `--help`, or the `Example:` blocks) promise.

## Environment classes

The user is responsible for configuring the target environment (portal URL,
credentials). The runner makes one preflight check before the rows that need
the portal; for `auth` rows, without `KRCI_TOKEN`:

```
./dist/krci auth status
```

If that prints `Status: Authenticated` (exit 0), all `portal`, `auth` and selected
`portal-write` rows run. Otherwise they're skipped with a single
reason. No mocks, no fallbacks, no cluster-URL juggling — whatever the user's
config points at is what gets tested.

| Class    | Needs                                                | Examples                       |
|----------|------------------------------------------------------|--------------------------------|
| `offline` | Built binary only. The row runs with an empty `HOME` and no `KRCI_*` variable. | `--help`, unknown-flag errors  |
| `auth`    | As `portal`, with the session of `krci auth login`, not `KRCI_TOKEN`. | `auth status` |
| `portal`  | `krci auth status` returns Authenticated. Changes nothing in the cluster. | `pipelinerun list --project …` |
| `portal-write` | As `portal`. Starts, stops or creates objects in the cluster; the CLI cannot delete them. Runs only when named: the filter `portal-write` or its row ID. | `branch create`, `pipelinerun start` |

`offline` cases are the backbone: they run anywhere, they're fast, and they
catch the bulk of regressions (argument parsing, flag wiring, help text,
alias plumbing). `portal` cases prove the end-to-end contract.

### Cleanup of `portal-write` rows

The run ends with the names of the created objects. Delete them yourself with a
kubeconfig of the cluster.

PipelineRuns (rows of `pipelinerun` and `project`):

```bash
kubectl delete pipelinerun -n <namespace> <name>...
```

Branches (rows of `branch`; the names are Git branch names). The command deletes
only the CodebaseBranches of `<project>` whose `spec.branchName` is one of the
names:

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
3. Run `go test ./e2e/run`, then `make e2e GROUP=<new-group>`.

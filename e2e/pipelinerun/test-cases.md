# `krci pipelinerun` — e2e test cases

Covers the `pipelinerun` command group (alias `run`) and its subcommands
`list` (alias `ls`), `get`, `logs`, `start`, `rerun` and `stop`. Source:
`pkg/cmd/pipelinerun/`, `docs/pipelinerun.md` and `docs/json-schemas.md`.
`list`, `get` and `logs` print the bare API answer with `-o json` (no
`schemaVersion` envelope); `start` and `rerun` use the envelope.

Every row is a self-contained contract a Haiku agent can execute. See
`../runner.md` for the agent brief and the **expect grammar** reference.

## Placeholders resolved per run

The orchestrator loads `fixtures.env` and substitutes every `{{NAME}}` in the
tables below before dispatching agents. Rows whose placeholders are unset are
SKIPped, not failed.

**Generic discovery placeholders** (used by `list` / `get` / `logs` rows;
populate from your own portal):

| Placeholder  | Meaning                                           | Example               |
|--------------|---------------------------------------------------|-----------------------|
| `{{PROJECT}}` | A codebase name visible to the caller.           | `krci-cli-e2e`        |
| `{{PR}}`      | A change number (PR or MR) with at least one run for PROJECT. | `1`      |
| `{{AUTHOR}}`  | An author with at least one run.                 | `krci-cli-e2e-bot`    |
| `{{BRANCH}}`  | A branch of PROJECT with at least one run; for a review run, the target branch. | `main` |
| `{{SOURCE_BRANCH}}` | The branch that a change of PROJECT with a review run comes from (copy from `list -o json`, `.items[].sourceBranch`). Not available on Gerrit. | `feature-x` |
| `{{RUN_NAME}}` | A real run name (copy from `list -o json`, `.items[].name`). | `krci-cli-e2e-noop-run-m8z4m` |
| `{{FAILED_RUN_NAME}}` | An ended run of `krci-cli-e2e-noop --param should-fail=true` (status Failed; task `echo`, step `hello`). The `logs` rows need the run history to hold its log. | `krci-cli-e2e-noop-run-a1b2c` |
| `{{SUCCEEDED_RUN_NAME}}` | An ended run of `krci-cli-e2e-noop` with default params (status Succeeded; task `echo`, step `hello`). The `logs` rows need the run history to hold its log. | `krci-cli-e2e-noop-run-k7p2q` |
| `{{NO_STEP_RUN_NAME}}` | An ended run of `krci-cli-e2e-no-pod` (status Failed; task `echo` fails with no failed step, the cause is in its message). | `krci-cli-e2e-no-pod-run-c2tsn` |
| `{{BUILD_RUN_NAME}}` | A succeeded build run still in the cluster: start `krci-cli-e2e-results` and wait for it to succeed right before the run. | `krci-cli-e2e-results-run-b3n9d` |
| `{{RUNNING_RUN_NAME}}` | A run that stays in progress while the rows execute: start `krci-cli-e2e-noop` with `--param sleep-seconds=600` right before the run. | `krci-cli-e2e-noop-run-x7k2p` |
| `{{CURSOR}}`  | `.nextCursor` of `list --limit 1 -o json`, read right before the row that uses it. | `eyJvIjoiYzMifQ` |
| `{{DEPLOYMENT}}` | A deployment with at least one deploy run.       | `demo`                |
| `{{ENV}}`     | An environment of DEPLOYMENT with at least one deploy run. | `dev`       |
| `{{NONCE}}`   | Random suffix for "definitely-doesn't-exist" assertions. | `test-999zzz` |

**Start-feature placeholders** (point at the manifests in `fixtures/*.yaml`;
apply once with `kubectl apply -n <namespace> -f fixtures/`):

> Note: pipelines whose params lack defaults are submitted with `value: ""`
> (or `[]` for arrays), so "missing required param" is not a reachable
> failure mode through this client — do not write rows expecting one.

| Placeholder                          | Meaning                                                  | Example                       |
|--------------------------------------|----------------------------------------------------------|-------------------------------|
| `{{PIPELINE_OK}}`                    | Pipeline that runs cleanly with all-defaulted params.    | `krci-cli-e2e-noop`           |
| `{{PIPELINE_REQUIRED_PARAM}}`        | Pipeline declaring a required param (no default).        | `krci-cli-e2e-required`       |
| `{{PIPELINE_REQUIRED_PARAM_NAME}}`   | Name of that required param.                             | `message`                     |
| `{{PIPELINE_BROKEN_TT}}`             | Pipeline whose TT label points at a missing TT.          | `krci-cli-e2e-broken-tt`      |
| `{{PIPELINE_BARE}}`                  | Tekton Pipeline carrying no KRCI labels at all.          | `krci-cli-e2e-bare`           |
| `{{PIPELINE_WITH_TT}}`               | Pipeline paired with a real, resolvable TriggerTemplate. | `krci-cli-e2e-with-tt`        |
| `{{TRIGGER_TEMPLATE}}`               | The TT referenced by `{{PIPELINE_WITH_TT}}`.             | `krci-cli-e2e-tt`             |
| `{{PARAM_KNOWN_KEY}}`                | Param accepted by `{{PIPELINE_OK}}`.                     | `git-revision`                |
| `{{PARAM_KNOWN_VALUE}}`              | Override value for `{{PARAM_KNOWN_KEY}}`.                | `develop`                     |
| `{{PIPELINE_LABEL_KEY}}`             | Codebase label key used by `--label`.                    | `app.edp.epam.com/codebase`   |
| `{{PIPELINE_LABEL_VALUE}}`           | Codebase label value used by `--label`.                  | `krci-cli-e2e`                |

---

## 1. Help & discovery (env: `offline`)

Fast, idempotent, no portal — these are the first line of defence.

| ID       | Command                                 | Env     | Setup | Expect                                                                                                                  |
|----------|------------------------------------------|---------|-------|-------------------------------------------------------------------------------------------------------------------------|
| PR-H-01  | `krci pipelinerun --help`                | offline | —     | `exit=0; stdout~/Manage pipeline runs/; stdout~/^Aliases:$/; stdout~/^\s+pipelinerun, run$/; stdout~/^\s+list\s/; stdout~/^\s+get\s/; stdout~/^\s+logs\s/` |
| PR-H-02  | `krci run --help`                        | offline | —     | `exit=0; stdout~/Manage pipeline runs/`                                                                                 |
| PR-H-03  | `krci pipelinerun list --help`           | offline | —     | `exit=0; stdout~/--project string/; stdout~/--pr int/; stdout~/--author string/; stdout~/--branch string/; stdout~/--source-branch string/; stdout~/--type string/; stdout~/--status string/; stdout~/--limit int/; stdout~/--cursor string/; stdout~/-o, --output string/; stdout~/^Aliases:$/; stdout~/^\s+list, ls$/` |
| PR-H-04  | `krci pipelinerun ls --help`             | offline | —     | `exit=0; stdout~/List pipeline runs, live and archived, newest first/`                                                  |
| PR-H-05  | `krci pipelinerun get --help`            | offline | —     | `exit=0; stdout~/^Usage:$/; stdout~/^\s+krci pipelinerun get <name> \[flags\]$/; stdout~/--wait/; stdout~/-o, --output string/; stdout!~/--project/` |
| PR-H-06  | `krci run get --help`                    | offline | —     | `exit=0; stdout~/Get a pipeline run, live or archived/`                                                                 |
| PR-H-07  | `krci pipelinerun`                       | offline | —     | `exit=0; stdout~/^Available Commands:$/; stdout~/^\s+list\s/; stdout~/^\s+get\s/; stdout~/^\s+logs\s/`                   |
| PR-H-08  | `krci pipelinerun get --help`            | offline | —     | `exit=0; stdout~/--wait/; stdout~/--timeout duration/; stdout~/default 1h0m0s/`                                          |
| PR-H-09  | `krci pipelinerun list --help`           | offline | —     | `exit=0; stdout~/--deployment string/; stdout~/--env string/; stdout~/review, build, deploy, clean/`                     |
| PR-H-10  | `krci pipelinerun list --help`           | offline | —     | `exit=0; stdout~/Pending, Running, Cancelling, Succeeded, Failed, Timeout, Cancelled, Unknown/; stdout~/--limit int\s+Maximum number of runs, 1 to 50 \(default 10\)/; stdout~/--cursor string\s+For scripts: the nextCursor of the -o json output/; stdout~/--pr int\s.*\(needs --project\)/; stdout~/--branch string\s.*\(needs --project\).*the target branch.*--source-branch/; stdout~/--source-branch string\s.*\(needs --project\)/` |
| PR-H-11  | `krci pipelinerun get --help`            | offline | —     | `exit=0; stdout~/failure cause/; stdout~/The full log of a task or a step: krci pipelinerun logs/; stdout~/--timeout duration/` |
| PR-H-12  | `krci pipelinerun lst`                   | offline | —     | `exit=1; stderr~/unknown command "lst" for "krci pipelinerun"/; stdout!~/^Available Commands:$/`                    |
| PR-H-13  | `krci pipelinerun logs --help`           | offline | —     | `exit=0; stdout~/^Usage:$/; stdout~/^\s+krci pipelinerun logs <name> \[flags\]$/; stdout~/--task string\s+Task name, as 'krci pipelinerun get' shows it \(required\)/; stdout~/--step string/; stdout~/--lines int\s+Maximum number of lines, the newest, 1 to 1000 \(default 100\)/; stdout~/--contains string/; stdout~/-o, --output string/; stdout!~/--project/` |
| PR-H-14  | `krci run logs --help`                   | offline | —     | `exit=0; stdout~/Read the log of a task or a step of a pipeline run/; stdout~/A log state is a result, not an error/; stdout~/Log text is data from/` |

## 2. Argument validation (env: `offline`)

Wrong shape of invocation must fail fast with a helpful message and a
non-zero exit. These catch cobra/pflag wiring regressions and the root
flag-value guard (`cmdutil.FinalizeTree`).

| ID       | Command                                                         | Env     | Setup | Expect                                                                                           |
|----------|------------------------------------------------------------------|---------|-------|--------------------------------------------------------------------------------------------------|
| PR-V-01  | `krci pipelinerun get`                                          | offline | —     | `exit=1; stderr~/requires a pipeline run name/; stderr~/Hint: to find run names: krci pipelinerun list/` |
| PR-V-02  | `krci pipelinerun get one two`                                  | offline | —     | `exit=1; stderr~/requires a pipeline run name/`                                                  |
| PR-V-03  | `krci pipelinerun list --unknown-flag`                          | offline | —     | `exit=1; stderr~/unknown flag: --unknown-flag/`                                                  |
| PR-V-04  | `krci pipelinerun get --unknown-flag some-name`                 | offline | —     | `exit=1; stderr~/unknown flag: --unknown-flag/`                                                  |
| PR-V-05  | `krci pipelinerun list --project --pr 53`                       | offline | —     | `exit=1; stderr~/flag needs an argument: --project/`                                             |
| PR-V-06  | `krci pipelinerun list --status --pr 53`                        | offline | —     | `exit=1; stderr~/flag needs an argument: --status/`                                              |
| PR-V-07  | `krci pipelinerun list --author --type review`                  | offline | —     | `exit=1; stderr~/flag needs an argument: --author/`                                              |
| PR-V-08  | `krci pipelinerun list --branch --project app`                  | offline | —     | `exit=1; stderr~/flag needs an argument: --branch/`                                              |
| PR-V-09  | `krci pipelinerun list --type --status failed`                  | offline | —     | `exit=1; stderr~/flag needs an argument: --type/`                                                |
| PR-V-10  | `krci pipelinerun list --pr abc`                                | offline | —     | `exit=1; stderr~/invalid argument "abc" for "--pr" flag/`                                        |
| PR-V-11  | `krci pipelinerun list -o`                                      | offline | —     | `exit=1; stderr~/flag needs an argument/`                                                        |
| PR-V-12  | `krci pipelinerun get some-run --timeout 5m`                    | offline | —     | `exit=1; stderr~/--timeout requires --wait/`                                                     |
| PR-V-13  | `krci pipelinerun get some-run --wait --timeout 0s`             | offline | —     | `exit=1; stderr~/--timeout must be greater than 0/`                                              |
| PR-V-14  | `krci pipelinerun get some-run --wait --timeout soon`           | offline | —     | `exit=1; stderr~/invalid argument "soon" for "--timeout" flag/`                                  |
| PR-V-15  | `krci pipelinerun list --env dev`                               | offline | —     | `exit=1; stderr~/--env requires --deployment/`                                                   |
| PR-V-16  | `krci pipelinerun list --deployment Demo_1`                     | offline | —     | `exit=1; stderr~/--deployment is not a valid deployment name/`                                    |
| PR-V-17  | `krci pipelinerun list --deployment ""`                         | offline | —     | `exit=1; stderr~/--deployment must not be empty/`                                               |
| PR-V-57  | `krci pipelinerun list --deployment $(printf 'd%.0s' $(seq 64))` | offline | —    | `exit=1; stderr~/--deployment is not a valid deployment name: use at most 63 characters/`                                    |
| PR-V-58  | `krci pipelinerun list --deployment demo --env $(printf 'e%.0s' $(seq 64))` | offline | — | `exit=1; stderr~/--env is not a valid environment name: use at most 63 characters/`                                  |
| PR-V-61  | `krci pipelinerun list --project my-app --type deploy`          | offline | —     | `exit=1; stderr~/--type deploy does not work with --project/`                                    |
| PR-V-59  | `krci pipelinerun list --project $(printf 'p%.0s' $(seq 64))`   | offline | —     | `exit=1; stderr~/--project is not a valid project name: use at most 63 characters/`                                       |
| PR-V-60  | `krci pipelinerun list --type Build`                            | offline | —     | `exit=1; stderr~/--type is not a valid pipeline type/`                                         |
| PR-V-18  | `krci pipelinerun list demo dev`                                | offline | —     | `exit=1; stderr~/unknown command "demo"/`                                                        |
| PR-V-19  | `krci pipelinerun get some-run -o --timeout 5m`                 | offline | —     | `exit=1; stderr~/flag needs an argument: --output/`                                              |
| PR-V-20  | `krci pipelinerun list --status bogus`                          | offline | —     | `exit=1; stderr~/invalid --status=bogus/; stderr~/must be one of Pending, Running, Cancelling, Succeeded, Failed, Timeout, Cancelled, Unknown/` |
| PR-V-21  | `krci pipelinerun list --status bogus -o json`                  | offline | —     | `exit=1; stdout_empty; stderr~/invalid --status=bogus/` _(a rejected flag prints no JSON)_       |
| PR-V-22  | `krci pipelinerun list --status ""`                             | offline | —     | `exit=1; stderr~/invalid --status=;/; stderr~/must be one of Pending, Running, Cancelling, Succeeded, Failed, Timeout, Cancelled, Unknown/` |
| PR-V-23  | `krci pipelinerun list --pr 5`                                  | offline | —     | `exit=1; stderr~/--pr requires --project/`                                                       |
| PR-V-24  | `krci pipelinerun list --branch main`                           | offline | —     | `exit=1; stderr~/--branch requires --project/`                                                   |
| PR-V-25  | `krci pipelinerun list --pr 0 --project app`                    | offline | —     | `exit=1; stderr~/--pr must be a positive number/`                                                |
| PR-V-26  | `krci pipelinerun list --limit abc`                             | offline | —     | `exit=1; stderr~/invalid argument "abc" for "--limit" flag/`                                     |
| PR-V-27  | `krci pipelinerun list --cursor`                                | offline | —     | `exit=1; stderr~/flag needs an argument: --cursor/`                                              |
| PR-V-45  | `krci pipelinerun list --source-branch feature-x`               | offline | —     | `exit=1; stderr~/--source-branch requires --project/`                                            |
| PR-V-46  | `krci pipelinerun list --project app --source-branch ""`        | offline | —     | `exit=1; stderr~/--source-branch requires a non-empty value/`                                    |
| PR-V-47  | `krci pipelinerun list --source-branch --project app`           | offline | —     | `exit=1; stderr~/flag needs an argument: --source-branch/`                                       |
| PR-V-48  | `krci pipelinerun list --source-branch feature-x -o json`       | offline | —     | `exit=1; stdout_empty; stderr~/--source-branch requires --project/` _(rejected before the call)_ |
| PR-V-50  | `krci pipelinerun list --project ""`                            | offline | —     | `exit=1; stderr~/--project requires a non-empty value/`                                          |
| PR-V-51  | `krci pipelinerun list --project app --branch ""`               | offline | —     | `exit=1; stderr~/--branch requires a non-empty value/`                                           |
| PR-V-52  | `krci pipelinerun list --author "" -o json`                     | offline | —     | `exit=1; stdout_empty; stderr~/--author requires a non-empty value/` _(an empty filter is not "no filter")_ |
| PR-V-53  | `krci pipelinerun list --type ""`                               | offline | —     | `exit=1; stderr~/--type requires a non-empty value/`                                             |
| PR-V-54  | `krci pipelinerun list --cursor ""`                             | offline | —     | `exit=1; stderr~/--cursor requires a non-empty value/`                                           |
| PR-V-32  | `HOME=$(mktemp -d) KRCI_TOKEN=x KRCI_CLUSTER_NAME=c KRCI_NAMESPACE=ns krci --portal-url https://invalid.example.invalid pipelinerun list -o yaml` | offline | —     | `exit=1; stderr~/unknown output format: yaml/; stderr!~/invalid\.example\.invalid/` _(`-o` is checked before the call)_ |
| PR-V-33  | `HOME=$(mktemp -d) KRCI_TOKEN=x KRCI_CLUSTER_NAME=c KRCI_NAMESPACE=ns krci --portal-url https://invalid.example.invalid pipelinerun get some-run -o yaml` | offline | —     | `exit=1; stderr~/unknown output format: yaml/; stderr!~/invalid\.example\.invalid/`            |
| PR-V-34  | `HOME=$(mktemp -d) KRCI_TOKEN=x KRCI_CLUSTER_NAME=c KRCI_NAMESPACE=ns krci --portal-url https://invalid.example.invalid pipelinerun list --status rUnNiNg` | offline | —     | `exit=1; stderr~/status=Running/; stderr!~/invalid --status/` _(any case is accepted and sent in the contract spelling)_ |
| PR-V-35  | `HOME=$(mktemp -d) KRCI_TOKEN=x KRCI_CLUSTER_NAME=c KRCI_NAMESPACE=ns krci --portal-url https://invalid.example.invalid pipelinerun list --project app --pr 5 --limit 7 --cursor abc` | offline | —     | `exit=1; stderr~/project=app/; stderr~/changeNumber=5/; stderr~/limit=7/; stderr~/cursor=abc/` _(the flags reach the request)_ |
| PR-V-49  | `HOME=$(mktemp -d) KRCI_TOKEN=x KRCI_CLUSTER_NAME=c KRCI_NAMESPACE=ns krci --portal-url https://invalid.example.invalid pipelinerun list --project app --source-branch feat/x` | offline | —     | `exit=1; stderr~/project=app/; stderr~/sourceBranch=feat%2Fx/` _(the flag is sent as `sourceBranch`)_ |
| PR-V-36  | `krci pipelinerun logs`                                         | offline | —     | `exit=1; stderr~/requires a pipeline run name/; stderr~/Hint: to find run names: krci pipelinerun list/` |
| PR-V-37  | `krci pipelinerun logs one two --task t`                        | offline | —     | `exit=1; stderr~/requires a pipeline run name/`                                                  |
| PR-V-38  | `krci pipelinerun logs some-run`                                | offline | —     | `exit=1; stderr~/required flag\(s\) "task" not set/`                                             |
| PR-V-39  | `krci pipelinerun logs some-run --task`                         | offline | —     | `exit=1; stderr~/flag needs an argument: --task/`                                                |
| PR-V-40  | `krci pipelinerun logs --unknown-flag some-run --task t`        | offline | —     | `exit=1; stderr~/unknown flag: --unknown-flag/`                                                  |
| PR-V-41  | `krci pipelinerun logs some-run --task t --lines abc`           | offline | —     | `exit=1; stderr~/invalid argument "abc" for "--lines" flag/`                                     |
| PR-V-55  | `krci pipelinerun logs some-run --task t --step ""`             | offline | —     | `exit=1; stderr~/--step requires a non-empty value/`                                             |
| PR-V-56  | `krci pipelinerun logs some-run --task t --contains ""`         | offline | —     | `exit=1; stderr~/--contains requires a non-empty value/`                                         |
| PR-V-43  | `HOME=$(mktemp -d) KRCI_TOKEN=x KRCI_CLUSTER_NAME=c KRCI_NAMESPACE=ns krci --portal-url https://invalid.example.invalid pipelinerun logs some-run --task t -o yaml` | offline | —     | `exit=1; stderr~/unknown output format: yaml/; stderr!~/invalid\.example\.invalid/`            |
| PR-V-44  | `HOME=$(mktemp -d) KRCI_TOKEN=x KRCI_CLUSTER_NAME=c KRCI_NAMESPACE=ns krci --portal-url https://invalid.example.invalid pipelinerun logs some-run --task compile --step build --lines 5 --contains Err` | offline | —     | `exit=1; stderr~/pipelineruns\/some-run\/logs/; stderr~/task=compile/; stderr~/step=build/; stderr~/lines=5/; stderr~/contains=Err/` _(the flags reach the request)_ |

## 3. Global flag wiring (env: `offline`)

The persistent flags are `--portal-url`, which also binds to
`KRCI_PORTAL_URL`, and `--namespace` (`-n`), which wins over `KRCI_NAMESPACE`. Each row runs under an empty `HOME` with `KRCI_TOKEN`,
`KRCI_CLUSTER_NAME` and `KRCI_NAMESPACE` set, so the command reaches the
portal dial without a stored session. The unresolvable host in stderr shows
which URL was used.

| ID       | Command                                                                 | Env     | Setup                                     | Expect                                                                 |
|----------|--------------------------------------------------------------------------|---------|--------------------------------------------|------------------------------------------------------------------------|
| PR-G-01  | `krci --help`                                                           | offline | —                                          | `exit=0; stdout~/--portal-url string/`                                 |
| PR-G-02  | `HOME=$(mktemp -d) KRCI_TOKEN=x KRCI_CLUSTER_NAME=c KRCI_NAMESPACE=ns krci --portal-url https://invalid.example.invalid pipelinerun list` | offline | —                                          | `exit=1; stderr~/invalid\.example\.invalid/`                           |
| PR-G-03  | `HOME=$(mktemp -d) KRCI_TOKEN=x KRCI_CLUSTER_NAME=c KRCI_NAMESPACE=ns KRCI_PORTAL_URL=https://invalid.example.invalid krci pipelinerun list` | offline | env var exported                           | `exit=1; stderr~/invalid\.example\.invalid/`                           |
| PR-G-04  | `HOME=$(mktemp -d) KRCI_TOKEN=x KRCI_CLUSTER_NAME=c KRCI_NAMESPACE=ns KRCI_PORTAL_URL=https://env.example.invalid krci --portal-url https://flag.example.invalid pipelinerun list` | offline | env var exported | `exit=1; stderr~/flag\.example\.invalid/; stderr!~/env\.example\.invalid/` |
| PR-G-05  | `krci --help`                                                           | offline | —                                          | `exit=0; stdout~/-n, --namespace string/`                              |
| PR-G-06  | `HOME=$(mktemp -d) KRCI_TOKEN=x KRCI_CLUSTER_NAME=c KRCI_NAMESPACE=ns krci --portal-url https://invalid.example.invalid pipelinerun list -n Team_B` | offline | — | `exit=1; stderr~/--namespace is not a valid namespace/; stderr!~/invalid\.example\.invalid/` |
| PR-G-07  | `HOME=$(mktemp -d) KRCI_TOKEN=x KRCI_CLUSTER_NAME=c KRCI_NAMESPACE=ns krci --portal-url https://invalid.example.invalid pipelinerun list` | offline | — | `exit=1; stderr~/namespace=ns/` _(no `-n`: `KRCI_NAMESPACE` is sent)_ |
| PR-G-08  | `HOME=$(mktemp -d) KRCI_TOKEN=x KRCI_CLUSTER_NAME=c KRCI_NAMESPACE=ns krci --portal-url https://invalid.example.invalid pipelinerun list -n team-b` | offline | — | `exit=1; stderr~/namespace=team-b/; stderr!~/namespace=ns/` _(`-n` wins over `KRCI_NAMESPACE`)_ |
| PR-G-09  | `HOME=$(mktemp -d) KRCI_TOKEN=x KRCI_CLUSTER_NAME=c KRCI_NAMESPACE=Team_B krci --portal-url https://invalid.example.invalid pipelinerun list` | offline | — | `exit=1; stderr~/configured namespace "Team_B" is not a valid namespace/; stderr!~/invalid\.example\.invalid/` |

## 4. `list` — filters against a real portal (env: `portal`)

These exercise each filter flag in isolation and in combination. Every
row asserts two things: the exit code is 0 and the JSON object (`items`,
`nextCursor`, `archive`) matches the documented shape. `--status` takes any
case; the rows use both spellings.

| ID       | Command                                                                                 | Env    | Setup                             | Expect                                                                                                   |
|----------|------------------------------------------------------------------------------------------|--------|-----------------------------------|----------------------------------------------------------------------------------------------------------|
| PR-L-01  | `krci pipelinerun list -o json`                                                          | portal | authenticated                     | `exit=0; stdout_json.items:exists; stdout_json.nextCursor:exists; stdout_json.archive:exists`                                                               |
| PR-L-02  | `krci pipelinerun list --project {{PROJECT}} -o json`                                    | portal | project has runs                  | `exit=0; stdout_json.items.0.project={{PROJECT}}`                                                 |
| PR-L-03  | `krci pipelinerun list --project {{PROJECT}} --pr {{PR}} -o json`                        | portal | PR has runs                       | `exit=0; stdout_json.items.0.changeNumber={{PR}}`                                                     |
| PR-L-04  | `krci pipelinerun list --author "{{AUTHOR}}" -o json`                                    | portal | author has runs                   | `exit=0; stdout_json.items.0.author={{AUTHOR}}`                                                   |
| PR-L-05  | `krci pipelinerun list --project {{PROJECT}} --branch {{BRANCH}} -o json`                | portal | branch has runs                   | `exit=0; stdout_json.items.0.branch={{BRANCH}}`                                                   |
| PR-L-06  | `krci pipelinerun list --type review -o json`                                            | portal | any review run exists             | `exit=0; stdout_json.items.0.type=review`                                                         |
| PR-L-07  | `krci pipelinerun list --type build -o json`                                             | portal | any build run exists              | `exit=0; stdout_json.items.0.type=build`                                                          |
| PR-L-08  | `krci pipelinerun list --type deploy -o json`                                            | portal | any deploy run exists             | `exit=0; stdout_json.items.0.type=deploy`                                                                |
| PR-L-09  | `krci pipelinerun list --type release -o json`                                           | portal | any release run exists            | `exit=0; stdout_json.items.0.type=release`                                                                |
| PR-L-10  | `krci pipelinerun list --status succeeded -o json`                                       | portal | any succeeded run exists          | `exit=0; stdout_json.items.0.status=Succeeded`                                                    |
| PR-L-11  | `krci pipelinerun list --status failed -o json`                                          | portal | any failed run exists             | `exit=0; stdout_json.items.0.status=Failed`                                                       |
| PR-L-12  | `krci pipelinerun list --status running -o json`                                         | portal | (may be empty; pass if exit=0)    | `exit=0; stdout_json.items:exists`                                                                |
| PR-L-13  | `krci pipelinerun list --status timeout -o json`                                         | portal | (may be empty)                    | `exit=0`                                                                                                 |
| PR-L-14  | `krci pipelinerun list --status cancelled -o json`                                       | portal | (may be empty)                    | `exit=0`                                                                                                 |
| PR-L-15  | `krci pipelinerun list --project {{PROJECT}} --status failed --type review -o json`      | portal | combined filter has data          | `exit=0; stdout_json.items:exists`                                                                |
| PR-L-16  | `krci pipelinerun list --project does-not-exist-{{NONCE}} -o json`                       | portal | nonexistent project               | `exit=1; stdout_empty; stderr~/has no Project does-not-exist-{{NONCE}}/` _(a missing project is an API error, not an empty list)_ |
| PR-L-17  | `krci pipelinerun list --project {{PROJECT}} --author no-such-author-{{NONCE}}`           | portal | no run matches, table mode        | `exit=0; stdout~/No pipeline runs found/`                                                                |
| PR-L-24  | `krci pipelinerun list --deployment {{DEPLOYMENT}} --env {{ENV}} --type deploy -o json`  | portal | environment has deploy runs       | `exit=0; stdout_json.items.0.type=deploy; stdout-json~/.items[0].project == null/; stdout_json.items.0.deployment={{DEPLOYMENT}}; stdout_json.items.0.environment={{ENV}}` _(deploy runs carry no project; each names its deployment and environment)_ |
| PR-L-25  | `krci pipelinerun list --deployment {{DEPLOYMENT}} -o json`                              | portal | deployment has deploy runs        | `exit=0; stdout_json.items.0.type!=review; stdout_json.items.0.type!=build; stdout_json.items.0.deployment={{DEPLOYMENT}}; stdout_json.items.0.environment:exists` _(the environment tells the runs of a deployment apart)_ |
| PR-L-26  | `krci pipelinerun list --deployment {{DEPLOYMENT}} --env does-not-exist-{{NONCE}} -o json` | portal | nonexistent environment          | `exit=1; stdout_empty; stderr~/has no Environment does-not-exist-{{NONCE}}\./`|
| PR-L-34  | `krci pipelinerun list --deployment does-not-exist-{{NONCE}} -o json`                    | portal | nonexistent deployment            | `exit=1; stdout_empty; stderr~/has no Deployment does-not-exist-{{NONCE}}\./` |
| PR-L-29  | `krci pipelinerun list --status FAILED -o json`                                          | portal | any failed run exists             | `exit=0; stdout_json.items.0.status=Failed` _(any case)_                 |
| PR-L-30  | `krci pipelinerun list --project {{PROJECT}} --pr {{PR}} --type review --limit 1 -o json` | portal | PR has a review run               | `exit=0; stdout_json.items:len=1; stdout_json.items.0.type=review; stdout_json.items.0.commitSha:exists` _(the first item is the Review run of the current revision)_ |
| PR-L-31  | `krci pipelinerun list --project {{PROJECT}} --source-branch {{SOURCE_BRANCH}} --type review -o json` | portal | a change from SOURCE_BRANCH has a review run | `exit=0; stdout_json.items.0.type=review; stdout_json.items.0.sourceBranch={{SOURCE_BRANCH}}; stdout_json.items.0.changeNumber:exists` _(`branch` of the item is the target branch)_ |
| PR-L-32  | `krci pipelinerun list --project {{PROJECT}} --source-branch does-not-exist-{{NONCE}} -o json` | portal | no change comes from the branch | `exit=0; stdout_json.items:len=0` _(a source branch is not checked; an unknown `--branch` is an API error)_ |
| PR-L-33  | `krci pipelinerun list --project {{PROJECT}} --branch does-not-exist-{{NONCE}} -o json`  | portal | nonexistent branch                | `exit=1; stdout_empty; stderr~/has no Branch does-not-exist-{{NONCE}}/` |

## 5. `list --limit` / `--cursor` (env: `portal`)

A page holds 10 runs by default and at most 50. `nextCursor` of the JSON
answer is the `--cursor` of the next page, with the same filters. The table
output never shows the cursor; stderr says that more runs exist.

| ID       | Command                                                                             | Env    | Setup                           | Expect                                                                                                  |
|----------|--------------------------------------------------------------------------------------|--------|---------------------------------|---------------------------------------------------------------------------------------------------------|
| PR-L-20  | `krci pipelinerun list --limit 1 -o json`                                            | portal | any run exists                  | `exit=0; stdout_json.items:len=1; stdout_json.nextCursor:exists`                                        |
| PR-L-21  | `krci pipelinerun list --limit 2 -o json`                                            | portal | at least 2 runs exist           | `exit=0; stdout_json.items:len=2`                                                                       |
| PR-L-22  | `krci pipelinerun list --limit 1`                                                    | portal | at least 2 runs exist, table mode | `exit=0; stdout~/NAME\s+STATUS\s+PROJECT\s+CHANGE/; stderr~/Showing 1 run, newest first; more exist/; stderr!~/--cursor/`              |
| PR-L-23  | `krci pipelinerun list --limit 1 --cursor {{CURSOR}} -o json`                        | portal | at least 2 runs exist; `{{CURSOR}}` is `.nextCursor` of PR-L-20, read right before this row | `exit=0; stdout_json.items:len=1; stdout_json.archive:exists` |
| PR-L-27  | `krci pipelinerun list --limit 51 -o json`                                           | offline | limit above the maximum       | `exit=1; stdout_empty; stderr~/--limit must be 1 to 50/` _(rejected before the call)_                    |
| PR-L-28  | `krci pipelinerun list --cursor not-a-cursor-{{NONCE}} -o json`                      | portal | invalid cursor                  | `exit=1; stdout_empty` _(the API rejects the value; stderr carries the API message)_                    |

## 6. Output format negotiation (env: `offline` where possible)

`-o` accepts `table` or `json`; `table` is the default. A value outside the
list is rejected before the call. The format-specific output needs `portal`.

| ID       | Command                                                                 | Env     | Setup | Expect                                                                                  |
|----------|--------------------------------------------------------------------------|---------|-------|-----------------------------------------------------------------------------------------|
| PR-O-01  | `krci pipelinerun list -o json --project {{PROJECT}}`                   | portal  | —     | `exit=0; stdout~/^\s*\{/` _(starts with JSON object)_                                   |
| PR-O-02  | `krci pipelinerun list -o table --project {{PROJECT}}`                  | portal  | —     | `exit=0; stdout~/NAME\s+STATUS\s+PROJECT\s+CHANGE\s+AUTHOR\s+TYPE\s+STARTED\s+DURATION/` |
| PR-O-03  | `krci pipelinerun list -o yaml`                                         | offline | —     | `exit=1; stdout_empty; stderr~/unknown output format: yaml \(use 'json' or 'table'\)/`  |
| PR-O-04  | `krci pipelinerun list --output json --project {{PROJECT}}`             | portal  | —     | `exit=0; stdout_json.items:exists`                                                      |

## 7. `get <name>` (env: `portal`)

| ID       | Command                                                            | Env    | Setup                     | Expect                                                                                   |
|----------|---------------------------------------------------------------------|--------|---------------------------|------------------------------------------------------------------------------------------|
| PR-GE-01 | `krci pipelinerun get {{RUN_NAME}}`                                | portal | run exists                | `exit=0; stdout~/^Name:\s+{{RUN_NAME}}$/; stdout~/^Status:\s+/; stdout!~/^Pipeline:\s+{{RUN_NAME}}$/` |
| PR-GE-02 | `krci pipelinerun get {{RUN_NAME}} -o json`                        | portal | run exists                | `exit=0; stdout_json.name={{RUN_NAME}}; stdout_json.status:exists; stdout_json.results:exists; stdout_json.tasks:exists; stdout_json.failureCause:exists` _(the run object itself)_ |
| PR-GE-06 | `krci pipelinerun get nonexistent-run-{{NONCE}}`                   | portal | nonexistent name          | `exit=1; stderr~/has no PipelineRun nonexistent-run-{{NONCE}}\. The list call gives the PipelineRun names\./` |
| PR-GE-07 | `krci run get {{RUN_NAME}}`                                        | portal | alias check               | `exit=0; stdout~/^Name:\s+{{RUN_NAME}}$/`                                                |
| PR-GE-08 | `krci pipelinerun get {{SUCCEEDED_RUN_NAME}} --wait -o json`       | portal | succeeded run             | `exit=0; stdout_json.status=Succeeded` _(returns at once, the run has finished)_         |
| PR-GE-09 | `krci pipelinerun get {{FAILED_RUN_NAME}} --wait`                  | portal | failed run exists         | `exit=1; stdout~/^Name:\s+{{FAILED_RUN_NAME}}$/; stdout~/^Status:\s+Failed/; stderr~/pipeline run "{{FAILED_RUN_NAME}}" ended with status Failed/` _(the run is still printed)_ |
| PR-GE-10 | `krci pipelinerun get {{FAILED_RUN_NAME}} --wait -o json`          | portal | failed run exists         | `exit=1; stdout_json.status=Failed; stdout_json.failureCause:exists; stderr~/pipeline run "{{FAILED_RUN_NAME}}" ended with status Failed/` |
| PR-GE-11 | `krci pipelinerun get nonexistent-run-{{NONCE}} --wait`            | portal | nonexistent name          | `exit=1; stderr~/has no PipelineRun nonexistent-run-{{NONCE}}\. The list call gives the PipelineRun names\./` _(fails at once, no waiting)_ |
| PR-GE-14 | `krci pipelinerun get {{FAILED_RUN_NAME}} -o json`                 | portal | failed run exists         | `exit=0; stdout_json.status=Failed; stdout_json.failureCause.task=echo; stdout_json.failureCause.step=hello; stdout_json.failureCause.excerpt:exists` _(`excerpt` is `null` until the run history holds the log)_ |
| PR-GE-15 | `krci pipelinerun get {{FAILED_RUN_NAME}} -o json`                 | portal | failed run exists, run history holds its log | `exit=0; stdout_json.failureCause.excerpt~/exiting 1/` |
| PR-GE-16 | `krci pipelinerun get {{FAILED_RUN_NAME}} -o json`                 | portal | failed run exists         | `exit=0; stdout_json.tasks.0.name=echo; stdout_json.tasks.0.status=Failed; stdout_json.tasks.0.retries=0; stdout_json.tasks.0.steps.0.name=hello; stdout_json.tasks.0.steps.0.status=Failed; stdout_json.tasks.0.steps.0.exitCode=1` |
| PR-GE-17 | `krci pipelinerun get {{FAILED_RUN_NAME}}`                         | portal | failed run exists         | `exit=0; stdout~/^Tasks:$/; stdout~/^\s+echo\s+Failed/; stdout~/^Failure cause:$/; stdout~/^\s+Task\s+echo$/; stdout~/^\s+Step\s+hello$/` _(a failed run needs no flag to show its cause)_ |
| PR-GE-18 | `krci pipelinerun get {{SUCCEEDED_RUN_NAME}} -o json`              | portal | succeeded run             | `exit=0; stdout_json.status=Succeeded; stdout-json~/.failureCause == null/; stdout_json.tasks.0.status=Succeeded` |
| PR-GE-19 | `krci pipelinerun get {{RUNNING_RUN_NAME}} -o json`                | portal | run still running         | `exit=0; stdout_json.status=Running; stdout-json~/.failureCause == null/; stdout-json~/.completionTime == null/` |
| PR-GE-20 | `krci pipelinerun get {{RUNNING_RUN_NAME}}`                        | portal | run still running         | `exit=0; stdout~/^Status:\s+Running/; stdout!~/^Failure cause:$/`                        |
| PR-GE-21 | `krci pipelinerun get {{RUNNING_RUN_NAME}} --wait --timeout 1s`    | portal | run still running         | `exit=1; stderr~/timed out after 1s waiting for pipeline run "{{RUNNING_RUN_NAME}}" to end/` |
| PR-GE-22 | `krci pipelinerun get {{FAILED_RUN_NAME}}`                         | portal | failed run exists         | `exit=0; stdout~/^\s+echo\s+Failed/; stdout~/^\s+"step-hello" exited with code 1/` _(the message of a task that did not succeed, under the task)_ |
| PR-GE-23 | `krci pipelinerun get {{NO_STEP_RUN_NAME}}`                        | portal | run of `krci-cli-e2e-no-pod`, ended | `exit=0; stdout~/^Status:\s+Failed/; stdout~/^\s+echo\s+Failed/; stdout~/^\s+\S.*limit/; stdout~/^\s+Task\s+echo$/; stdout!~/^\s+Step\s/` _(a task that failed with no failed step: its message, a CPU request above the limit, is the cause)_ |
| PR-GE-24 | `krci pipelinerun get {{NO_STEP_RUN_NAME}} -o json`                | portal | run of `krci-cli-e2e-no-pod`, ended | `exit=0; stdout_json.tasks.0.status=Failed; stdout_json.tasks.0.message~/limit/; stdout_json.failureCause.task=echo; stdout-json~/.failureCause.step == null/` |
| PR-GE-25 | `krci pipelinerun get {{SUCCEEDED_RUN_NAME}}`                      | portal | succeeded run             | `exit=0; stdout~/^\s+echo\s+Succeeded/; stdout!~/All Steps have completed executing/` _(the table has no message for a task that succeeded; the JSON has it)_ |

## 8. `logs <name> --task <task>` (env: `portal`)

`logs` exits `0` for every log state; `-o json` prints the API answer with
`state`: `available`, `notReady`, `unavailable`, `empty` or `noMatch`. The
rows use the `echo` task and `hello` step of `krci-cli-e2e-noop`. The states
`unavailable` and `empty` are not reachable with these fixtures.

| ID       | Command                                                            | Env    | Setup                     | Expect                                                                                   |
|----------|---------------------------------------------------------------------|--------|---------------------------|------------------------------------------------------------------------------------------|
| PR-LG-01 | `krci pipelinerun logs {{SUCCEEDED_RUN_NAME}} --task echo`         | portal | run history holds the log | `exit=0; stdout~/hello/`                                                                 |
| PR-LG-02 | `krci pipelinerun logs {{SUCCEEDED_RUN_NAME}} --task echo -o json` | portal | run history holds the log | `exit=0; stdout_json.state=available; stdout_json.text~/hello/; stdout_json.totalLines:exists; stdout_json.returnedLines:exists; stdout_json.truncated=false; stdout_json.stepFiltered=false` |
| PR-LG-03 | `krci pipelinerun logs {{SUCCEEDED_RUN_NAME}} --task echo --step hello -o json` | portal | run history holds the log | `exit=0; stdout_json.state=available; stdout_json.stepFiltered=true; stdout_json.text~/hello/` |
| PR-LG-04 | `krci pipelinerun logs {{SUCCEEDED_RUN_NAME}} --task echo --step no-such-step-{{NONCE}} -o json` | portal | run history holds the log | `exit=0; stdout_json.state=available; stdout_json.stepFiltered=false` _(falls back to the log of the full task)_ |
| PR-LG-05 | `krci pipelinerun logs {{SUCCEEDED_RUN_NAME}} --task echo --step no-such-step-{{NONCE}}` | portal | run history holds the log, table mode | `exit=0; stdout~/hello/; stderr~/no line has the prefix of step no-such-step-{{NONCE}}; this is the log of the full task/` |
| PR-LG-06 | `krci pipelinerun logs {{SUCCEEDED_RUN_NAME}} --task echo --contains HELLO -o json` | portal | run history holds the log | `exit=0; stdout_json.state=available; stdout_json.matchedLines:exists; stdout_json.text~/hello/` _(`--contains` ignores case)_ |
| PR-LG-07 | `krci pipelinerun logs {{SUCCEEDED_RUN_NAME}} --task echo --contains no-such-text-{{NONCE}} -o json` | portal | run history holds the log | `exit=0; stdout_json.state=noMatch; stdout_json.searchedLines:exists` |
| PR-LG-08 | `krci pipelinerun logs {{SUCCEEDED_RUN_NAME}} --task echo --contains no-such-text-{{NONCE}}` | portal | run history holds the log, table mode | `exit=0; stdout~/^No line of [0-9]+ holds "no-such-text-{{NONCE}}"$/` |
| PR-LG-09 | `krci pipelinerun logs {{FAILED_RUN_NAME}} --task echo --lines 1 -o json` | portal | run history holds the log, 2 lines in the log | `exit=0; stdout_json.state=available; stdout_json.returnedLines=1; stdout_json.truncated=true; stdout_json.text~/exiting 1/` _(the newest line)_ |
| PR-LG-10 | `krci pipelinerun logs {{FAILED_RUN_NAME}} --task echo --lines 1` | portal | run history holds the log, 2 lines in the log, table mode | `exit=0; stdout~/exiting 1/; stderr~/showing the newest 1 of 2 lines; raise --lines or add --contains/` |
| PR-LG-11 | `krci pipelinerun logs {{FAILED_RUN_NAME}} --task echo --contains "exiting 1" -o json` | portal | run history holds the log | `exit=0; stdout_json.state=available; stdout_json.matchedLines=1` |
| PR-LG-12 | `krci pipelinerun logs {{RUNNING_RUN_NAME}} --task echo -o json`   | portal | run still running         | `exit=0; stdout_json.state=notReady; stdout_json.reason=runInProgress` _(a log state is a result, not an error)_ |
| PR-LG-13 | `krci pipelinerun logs {{RUNNING_RUN_NAME}} --task echo`           | portal | run still running         | `exit=0; stdout~/^The run is in progress; its logs exist after it ends\. Wait for it: krci pipelinerun get {{RUNNING_RUN_NAME}} --wait$/` |
| PR-LG-14 | `krci pipelinerun logs {{SUCCEEDED_RUN_NAME}} --task no-such-task-{{NONCE}}` | portal | task not in the run | `exit=1; stderr~/has no Task no-such-task-{{NONCE}}/` _(the API message)_             |
| PR-LG-15 | `krci pipelinerun logs nonexistent-run-{{NONCE}} --task echo`      | portal | nonexistent name          | `exit=1; stderr~/has no PipelineRun nonexistent-run-{{NONCE}}\. The list call gives the PipelineRun names\./` |
| PR-LG-16 | `krci run logs {{FAILED_RUN_NAME}} --task echo`                    | portal | alias check, run history holds the log | `exit=0; stdout~/SHOULD_FAIL=true/`                                          |

## 9. JSON output contract (env: `portal`)

These rows nail down the shape the docs promise in `docs/pipelinerun.md` and
`docs/json-schemas.md`. If the OpenAPI client drifts, these break first.

| ID       | Command                                                              | Env    | Setup      | Expect                                                                                                    |
|----------|-----------------------------------------------------------------------|--------|------------|-----------------------------------------------------------------------------------------------------------|
| PR-J-01  | `krci pipelinerun list --project {{PROJECT}} -o json`                | portal | has data   | `exit=0; stdout_json.items.0.name:exists; stdout_json.items.0.namespace:exists; stdout_json.items.0.status:exists; stdout_json.items.0.project:exists; stdout_json.items.0.pipeline:exists; stdout_json.items.0.message:exists; stdout_json.items.0.startTime:exists; stdout_json.items.0.completionTime:exists; stdout_json.items.0.type:exists; stdout_json.items.0.origin:exists; stdout_json.items.0.portalUrl:exists; stdout_json.items.0.sourceBranch:exists; stdout_json.items.0.deployment:exists; stdout_json.items.0.environment:exists` |
| PR-J-02  | `krci pipelinerun list --project {{PROJECT}} --pr {{PR}} -o json`    | portal | PR run has git metadata | `exit=0; stdout_json.items.0.changeNumber:exists; stdout_json.items.0.changeUrl:exists; stdout_json.items.0.branch:exists; stdout_json.items.0.sourceBranch:exists; stdout_json.items.0.commitSha:exists; stdout_json.items.0.author:exists` |
| PR-J-03  | `krci pipelinerun get {{RUN_NAME}} -o json`                          | portal | run exists | `exit=0; stdout_json.portalUrl:exists; stdout_json.origin:exists; stdout_json.namespace:exists`           |
| PR-J-04  | `krci pipelinerun get {{FAILED_RUN_NAME}} -o json`                  | portal | failed run | `exit=0; stdout_json.tasks.0.name:exists; stdout_json.tasks.0.status:exists; stdout_json.tasks.0.message:exists; stdout_json.tasks.0.retries:exists; stdout_json.tasks.0.steps:exists; stdout_json.sourceBranch:exists; stdout_json.deployment:exists; stdout_json.environment:exists` |
| PR-J-05  | `krci pipelinerun get {{BUILD_RUN_NAME}} -o json`                   | portal | run of `krci-cli-e2e-results`, succeeded | `exit=0; stdout_json.type=build; stdout_json.results.0.name=VCS_TAG; stdout_json.results.0.value:exists`   |

## 10. Auth gating (env: `auth` absent)

If the caller isn't logged in and no real data can be fetched, commands
must print a helpful hint pointing at `krci auth login`.

| ID       | Command                                      | Env      | Setup                       | Expect                                                                  |
|----------|-----------------------------------------------|----------|------------------------------|-------------------------------------------------------------------------|
| PR-A-01  | `krci pipelinerun list`                      | no-auth  | no stored session            | `exit=1; stderr~/not authenticated/; stderr~/krci auth login/`          |
| PR-A-02  | `krci pipelinerun get some-run`              | no-auth  | no stored session            | `exit=1; stderr~/not authenticated/; stderr~/krci auth login/`          |
| PR-A-03  | `KRCI_TOKEN=not-a-token krci pipelinerun list` | portal | the portal rejects the token | `exit=1; stderr~/authentication required/; stderr~/krci auth login/`    |
| PR-A-04  | `KRCI_TOKEN=not-a-token krci pipelinerun get some-run` | portal | the portal rejects the token | `exit=1; stderr~/authentication required/; stderr~/krci auth login/` |
| PR-A-05  | `krci pipelinerun logs some-run --task echo` | no-auth  | no stored session            | `exit=1; stderr~/not authenticated/; stderr~/krci auth login/`          |
| PR-A-06  | `KRCI_TOKEN=not-a-token krci pipelinerun logs some-run --task echo` | portal | the portal rejects the token | `exit=1; stderr~/authentication required/; stderr~/krci auth login/` |

> Rows in section 10 mutate/observe auth state — the orchestrator must run
> them serially, **after** all other sections, and restore the prior
> auth state when finished.

---

## Coverage checklist

Each of the following must be covered by ≥1 row above. Tick as you add.

- [x] `pipelinerun` help
- [x] `run` alias (group level)
- [x] `list` help, `ls` alias
- [x] `get` help
- [x] `logs` help, `run logs` alias
- [x] `get` / `logs` missing arg, too many args
- [x] unknown flag (list + get + logs)
- [x] `logs` without `--task`, `--task` without value, `--lines` non-integer
- [x] string flag consumed by next flag (`list --project --pr 53`, `get <name> -o --timeout 5m`)
- [x] `--pr` non-integer
- [x] `-o` without value
- [x] `--portal-url` flag, `KRCI_PORTAL_URL` env, precedence
- [x] `list --project`
- [x] `list --pr`
- [x] `list --author`
- [x] `list --branch`
- [x] `list --source-branch` (runs of the changes from a branch; unknown name gives an empty list)
- [x] `--pr`, `--branch` and `--source-branch` need `--project`; `--pr` must be positive
- [x] an empty value of `--project`, `--author`, `--branch`, `--source-branch`, `--type`, `--cursor`, `--step` or `--contains` is rejected
- [x] `list --type` (review / build / deploy / release)
- [x] `list --status` (Pending, Running, Cancelling, Succeeded, Failed, Timeout, Cancelled, Unknown; any case), unknown value rejected
- [x] `list --deployment` / `--env` (runs of an environment), empty and `--env`-only validation, no positional args
- [x] `deployment` and `environment` of each deploy run in the JSON
- [x] `list --limit` / `--cursor` (page size, next page, rejected values)
- [x] `list` combined filters, Review run of a change (`--limit 1`)
- [x] `list` empty result (table + JSON)
- [x] `-o json` / `-o table` / unknown `-o` (checked before the call, list + get + logs)
- [x] `get <name>` default
- [x] `get` failure cause and tasks with steps (table + JSON); run that succeeded and run in progress
- [x] `get` task message: a failed step, a task that failed with no failed step (table + JSON), no message line for a task that succeeded
- [x] a rejected flag prints no JSON
- [x] `get <name> -o json` (the run object, no wrapper)
- [x] `get` nonexistent name
- [x] `get --wait`: succeeded, failed (exit 1, run still printed), nonexistent, timeout
- [x] `get --timeout` validation (without `--wait`, non-positive, unparsable)
- [x] `get` pipeline results (`results[]` `VCS_TAG` of a build)
- [x] `logs`: available (task, step, step fallback), `--contains`, `--lines`, `notReady`, `noMatch`, unknown task, nonexistent run
- [ ] `logs` states `unavailable` and `empty`: not reachable with the fixtures
- [x] JSON field contract for `list`, `get` and `logs`
- [x] auth-required error path

### `pipelinerun start`

Source: `pkg/cmd/pipelinerun/start/start.go` and `internal/portal/start.go`.
Fixtures: `fixtures/*.yaml` (Pipelines + TriggerTemplate); see
`fixtures/README.md` for the apply procedure.

| ID                  | Class      | Run as  | Title                                                                                                                                                                | Expect                                                                                                                |
|---------------------|------------|---------|----------------------------------------------------------------------------------------------------------------------------------------------------------------------|-----------------------------------------------------------------------------------------------------------------------|
| PR-S-HELP           | help       | offline | `start --help` lists `--param`, `--label`, `--dry-run`, `-o`                                                                                                          | exit 0; help text mentions `escape hatch`; `--dry-run` help says `YAML by default`                                                                             |
| PR-S-DNS-1          | validation | offline | reject uppercase positional `Foo_Build`                                                                                                                              | exit 1; stderr `must be a valid DNS-1123 name`                                                                        |
| PR-S-DNS-JSON       | validation | offline | reject `Foo_Build -o json` (a rejected argument prints no envelope)                                                                                                  | exit 1; stdout empty; stderr `must be a valid DNS-1123 name`                                                                                                                                                                     |
| PR-S-OUT-1          | validation | offline | reject `-o xml`                                                                                                                                                      | exit 1; stderr `unknown output format`                                                                                |
| PR-S-DRY-MUTEX      | validation | offline | reject `--dry-run -o table`                                                                                                                                          | exit 1; stderr `--dry-run cannot use -o table`                                                                        |
| PR-S-PARAM-DUP      | validation | offline | reject `--param k=v1 --param k=v2`                                                                                                                                   | exit 1; stderr `duplicate parameter 'k'`                                                                              |
| PR-S-PARAM-EMPTY    | validation | offline | reject `--param =value`                                                                                                                                              | exit 1; stderr `parameter key must not be empty`                                                                      |
| PR-S-PARAM-MAL      | validation | offline | reject `--param keywithoutvalue`                                                                                                                                     | exit 1; stderr `parameter must be key=value`                                                                          |
| PR-S-PARAM-FLAG     | validation | offline | reject `--param --dry-run` (the next flag taken as the value)                                                                                                        | exit 1; stderr `flag needs an argument: --param`                                                                      |
| PR-S-LABEL-DUP      | validation | offline | reject `--label k=v1 --label k=v2`                                                                                                                                   | exit 1; stderr `duplicate label 'k'`                                                                                  |
| PR-S-PARAM-EQ       | parser     | offline | accept `--param token=abc=def==` (split on first `=`)                                                                                                                | exit 0 (capture); param `token=abc=def==`                                                                             |
| PR-S-PARAM-WS       | parser     | offline | accept `--param "  k  =  v  "` (whitespace trimmed)                                                                                                                  | exit 0 (capture); param `k=v`                                                                                         |
| PR-S-1              | happy      | portal  | `start {{PIPELINE_OK}}` (no params)                                                                                                                                  | exit 0; stdout row with columns `NAME, STATUS, PROJECT, CHANGE, AUTHOR, TYPE, STARTED, DURATION`                      |
| PR-S-2              | happy      | portal  | `start {{PIPELINE_OK}} --param {{PARAM_KNOWN_KEY}}={{PARAM_KNOWN_VALUE}}`                                                                                            | exit 0; resulting PipelineRun's `spec.params` carries the override                                                    |
| PR-S-3              | happy      | portal  | `start {{PIPELINE_OK}} -o json`                                                                                                                                      | exit 0; stdout `{"schemaVersion":"1","data":{"name":"...","namespace":"...","status":"...",...}}` (the PipelineRun object of `list`) |
| PR-S-LABEL          | happy      | portal  | `start {{PIPELINE_OK}} --label {{PIPELINE_LABEL_KEY}}={{PIPELINE_LABEL_VALUE}}`; then `pipelinerun list --project {{PIPELINE_LABEL_VALUE}}`                          | exit 0 from both; the new run is discoverable in the list output                                                      |
| PR-S-FAIL           | happy      | portal  | `start {{PIPELINE_OK}} --param should-fail=true -o json`                                                                                                             | exit 0; `data.name` populated. Run will eventually fail — useful as deterministic seed for `FAILED_RUN_NAME`.         |
| PR-S-BARE           | happy      | portal  | `start {{PIPELINE_BARE}}` (Pipeline carries zero KRCI labels)                                                                                                        | exit 0; standard row; proves CLI does not require KubeRocketCI labelling convention                                   |
| PR-S-TT-OK          | happy      | portal  | `start {{PIPELINE_WITH_TT}} -o json`; then read back `kubectl get pipelinerun <data.name> -o jsonpath='{.metadata.labels.test\.krci-cli-e2e/seeded-message}'`         | exit 0; label value equals `from-pipeline-default` (proves TriggerTemplate placeholder resolution ran)                |
| PR-S-DRY-YAML       | dry-run    | portal  | `start {{PIPELINE_OK}} --dry-run` (default → YAML manifest)                                                                                                          | exit 0; stdout valid YAML containing `metadata.generateName: {{PIPELINE_OK}}-run-`                                    |
| PR-S-DRY-JSON       | dry-run    | portal  | `start {{PIPELINE_OK}} --dry-run -o json`                                                                                                                            | exit 0; stdout `{"schemaVersion":"1","data":{...PipelineRun manifest...}}`; `data.metadata.generateName` starts with `{{PIPELINE_OK}}-run-` |
| PR-S-TT-DRY         | dry-run    | portal  | `start {{PIPELINE_WITH_TT}} --dry-run -o json`                                                                                                                       | exit 0; `data.metadata.labels."test.krci-cli-e2e/seeded-message"` equals `from-pipeline-default` (resolved before K8s submission) |
| PR-S-NOT-FOUND      | error      | portal  | `start ghost` (no such Pipeline)                                                                                                                                     | exit 1; stderr matches `The namespace \S+ has no Pipeline ghost\.`                                                    |
| PR-S-NOT-FOUND-JSON | error      | portal  | `start ghost -o json`                                                                                                                                                | exit 1; `stdout_json.schemaVersion=1`; `stdout_json.error.message` matches `The namespace \S+ has no Pipeline ghost\.`; stderr `Error: ` followed by `stdout_json.error.message` |
| PR-S-TT-MISSING     | error      | portal  | `start {{PIPELINE_BROKEN_TT}}`                                                                                                                                       | exit 1; stderr matches `The namespace \S+ has no TriggerTemplate \S+\. A platform administrator adds the TriggerTemplate\.` |
| PR-S-PARAM-SYNTHESIZED | regression | portal | `start {{PIPELINE_REQUIRED_PARAM}}` (omit `--param {{PIPELINE_REQUIRED_PARAM_NAME}}=...`); then read back `kubectl get pipelinerun <data.name> -o jsonpath='{.spec.params[0].value}'` | exit 0 from start; the synthesized param value is the empty string. Documents the portal's "always submit a complete manifest" behavior — admission cannot reject for missing required params via this client. |
| PR-S-COL-EQ         | regression | portal  | header row of `start {{PIPELINE_OK}}` matches header row of `pipelinerun list`                                                                                      | identical header strings                                                                                              |
| PR-S-RACE           | edge       | portal  | immediately after `start {{PIPELINE_OK}}`, run `pipelinerun get <data.name>`                                                                                         | start exit 0 with stderr hint `follow the run: krci pipelinerun get <name> --wait`; the subsequent `get` exits 0 (the run is read by name) |
| PR-S-GENNAME        | regression | portal  | `start {{PIPELINE_OK}} -o json`; assert `data.name` matches `^{{PIPELINE_OK}}-run-[a-z0-9]{5}$`                                                                       | name shape conforms (`generateName` round-trip)                                                                       |

#### Coverage notes

- **Validation rows** (`PR-S-DNS-1` through `PR-S-PARAM-WS`) run offline and only need a built `dist/krci` — no portal, no fixtures.
- **Portal rows** require the manifests in `fixtures/*.yaml` to be applied to the cluster, and the fixture-specific placeholders (`PIPELINE_OK`, `PIPELINE_REQUIRED_PARAM`, `PIPELINE_BROKEN_TT`, `PIPELINE_BARE`, `PIPELINE_WITH_TT`, etc.) to be set in `fixtures.env`. Apply with `kubectl apply -n <namespace> -f fixtures/`; copy `fixtures.env.example` and fill in the values for your namespace.
- **Cluster-side assertions** (`PR-S-TT-OK`'s seeded-label check) require the agent to read the resulting PipelineRun back from K8s after `start` returns — the CLI does not surface labels in its output. Use `kubectl` against the same namespace the start used.
- **All `start` errors exit with code 1.** `cmd/krci/main.go` does not map error types to distinct codes; differentiation is via stderr text only. Earlier "exit 2" / "exit 3" rows have been corrected.
- **No "missing required param" admission rejection is reachable via this client.** The portal's `createPipelineRunDraftFromPipeline` synthesizes `value: ""` (or `[]` for arrays) for every Pipeline-declared param without a default, so the K8s apiserver always sees a complete `spec.params` list. PR-S-PARAM-SYNTHESIZED documents this property; we removed the earlier PR-S-PARAM-MISSING row that asserted the opposite. The CLI's 422 → `ErrPlatformReject` mapping is still exercised by other admission failure classes (resource quota, conflicting names, unrelated webhook rejections) — covered by `internal/portal/start_test.go`.
- **Out of scope for e2e, covered by unit tests:** `PR-S-RBAC` (HTTP 403 → `permission denied`) and `PR-S-5XX` (HTTP 502/503/500/504 → `upstream service unavailable`) require infrastructure (low-privilege user, fault-injecting proxy) that the self-contained fixture suite does not provision. The mappings live in `internal/portal/start.go:checkStartResponse` and are validated by `internal/portal/start_test.go`.

### `pipelinerun stop`

Source: `pkg/cmd/pipelinerun/stop/stop.go` and `internal/portal/pipelinerun_stop.go`.
`-o json` prints the API answer with no envelope. `{{STOP_RUN_NAME}}` is a run
that these rows stop: start `krci-cli-e2e-noop` with `--param
sleep-seconds=600` right before the run; it is not `{{RUNNING_RUN_NAME}}`.
Run the rows in order.

| ID       | Command                                                            | Env     | Setup                     | Expect                                                                                   |
|----------|---------------------------------------------------------------------|---------|---------------------------|------------------------------------------------------------------------------------------|
| PR-ST-01 | `krci pipelinerun stop --help`                                      | offline | —                         | `exit=0; stdout~/^\s+krci pipelinerun stop <name>\.\.\. \[flags\]$/; stdout~/-o, --output string/; stdout~/exits 1 when one or more runs/` |
| PR-ST-02 | `krci pipelinerun stop`                                             | offline | —                         | `exit=1; stderr~/requires at least one pipeline run name/; stderr~/Hint: to find run names: krci pipelinerun list/` |
| PR-ST-03 | `krci pipelinerun stop some-run My_Run -o json`                     | offline | —                         | `exit=1; stdout_empty; stderr~/<name> "My_Run" must be a valid DNS-1123 name/` _(rejected before the call)_ |
| PR-ST-04 | `HOME=$(mktemp -d) KRCI_TOKEN=x KRCI_CLUSTER_NAME=c KRCI_NAMESPACE=ns krci --portal-url https://invalid.example.invalid pipelinerun stop some-run -o xml` | offline | — | `exit=1; stderr~/unknown output format: xml/; stderr!~/invalid\.example\.invalid/` |
| PR-ST-05 | `krci pipelinerun stop {{STOP_RUN_NAME}} -o json`                  | portal  | run in progress           | `exit=0; stdout_json.results.0.name={{STOP_RUN_NAME}}; stdout_json.results.0.result=stopping; stdout_json.summary.stopping=1; stdout_json.summary.failed=0` |
| PR-ST-06 | `krci run stop {{STOP_RUN_NAME}} {{SUCCEEDED_RUN_NAME}} nonexistent-run-{{NONCE}}` | portal | after PR-ST-05, table mode | `exit=0; stdout~/NAME\s+NAMESPACE\s+RESULT\s+REASON/; stdout~/{{SUCCEEDED_RUN_NAME}}\s+\S+\s+skipped\s+already_done/; stdout~/nonexistent-run-{{NONCE}}\s+\S+\s+skipped\s+not_found/` |
| PR-ST-07 | `krci pipelinerun stop $(seq -f 'run-%g' 101) -o json`              | offline | —                         | `exit=1; stdout_empty; stderr~/at most 100 pipeline run names, got 101/` _(rejected before the call)_ |
| PR-ST-08 | `KRCI_TOKEN=not-a-token krci pipelinerun stop some-run`            | portal  | the portal rejects the token | `exit=1; stderr~/authentication required/; stderr~/krci auth login/`                 |

Not in e2e, covered by the contract test (`cmd/krci/contract_test.go`) and the
testbed: a `failed` result (a token with no permission to patch runs) and its
exit `1`.

- [x] `stop` help, no names, a name that is not a DNS-1123 subdomain, unknown `-o`
- [x] `stop`: `stopping`, `skipped` (`already_done`, `not_found`), more than 100 names, rejected token

### `pipelinerun rerun`

Source: `pkg/cmd/pipelinerun/rerun/rerun.go` and `internal/portal/rerun.go`.
`-o json` uses the envelope of `start`. The portal rows create a PipelineRun
like the `start` rows do. The Source run is `{{SUCCEEDED_RUN_NAME}}` (a run of
`{{PIPELINE_OK}}`, live or in the run history) or `{{BUILD_RUN_NAME}}` (a build
run: `app.edp.epam.com/pipelinetype: build`, no Project and Branch labels, so
the Branch checks of the portal do not apply). Run the rows in any order. The
name of a Rerun is `r-`, the Source name without its own leading `r-` cut to
56 characters, and a random suffix of 4 characters: `{{SUCCEEDED_RUN_NAME}}`
and `{{BUILD_RUN_NAME}}` must not start with `r-` and must not be longer than
56 characters, or the rows that match `^r-<name>-` fail.

| ID       | Command                                                                                  | Env     | Setup | Expect                                                                                   |
|----------|------------------------------------------------------------------------------------------|---------|-------|------------------------------------------------------------------------------------------|
| PR-RR-01 | `krci pipelinerun rerun --help`                                                          | offline | —     | `exit=0; stdout~/^\s+krci pipelinerun rerun <name> \[flags\]$/; stdout~/--param stringArray/; stdout~/--dry-run/; stdout~/-o, --output string/; stdout~/\/recheck/` |
| PR-RR-02 | `krci pipelinerun rerun`                                                                 | offline | —     | `exit=1; stderr~/requires a pipeline run name/; stderr~/Hint: to find run names: krci pipelinerun list/` |
| PR-RR-03 | `krci pipelinerun rerun My_Run -o json`                                                  | offline | —     | `exit=1; stdout_empty; stderr~/<name> must be a valid DNS-1123 name/` _(rejected before the call)_ |
| PR-RR-04 | `krci pipelinerun rerun some-run --param keywithoutvalue`                                | offline | —     | `exit=1; stdout_empty; stderr~/parameter must be key=value/`                              |
| PR-RR-05 | `krci pipelinerun rerun some-run --param =value`                                         | offline | —     | `exit=1; stdout_empty; stderr~/parameter key must not be empty/`                          |
| PR-RR-06 | `krci pipelinerun rerun some-run --param k=v1 --param k=v2`                              | offline | —     | `exit=1; stdout_empty; stderr~/duplicate parameter 'k'/`                                  |
| PR-RR-07 | `krci pipelinerun rerun some-run --param --dry-run`                                      | offline | —     | `exit=1; stdout_empty; stderr~/flag needs an argument: --param/`                          |
| PR-RR-08 | `HOME=$(mktemp -d) KRCI_TOKEN=x KRCI_CLUSTER_NAME=c KRCI_NAMESPACE=ns krci --portal-url https://invalid.example.invalid pipelinerun rerun some-run -o xml` | offline | — | `exit=1; stderr~/unknown output format: xml/; stderr!~/invalid\.example\.invalid/` |
| PR-RR-09 | `krci pipelinerun rerun some-run --dry-run -o table`                                     | offline | —     | `exit=1; stdout_empty; stderr~/--dry-run cannot use -o table/`                            |
| PR-RR-10 | `krci pipelinerun rerun some-run -o yaml`                                                | offline | —     | `exit=1; stdout_empty; stderr~/-o yaml requires --dry-run/`                               |
| PR-RR-11 | `krci pipelinerun rerun {{SUCCEEDED_RUN_NAME}}`                                          | portal  | —     | `exit=0; stdout~/NAME\s+STATUS\s+PROJECT\s+CHANGE\s+AUTHOR\s+TYPE\s+STARTED\s+DURATION/; stdout~/^r-{{SUCCEEDED_RUN_NAME}}-/; stderr~/follow the run: krci pipelinerun get r-{{SUCCEEDED_RUN_NAME}}-\S+ --wait/` |
| PR-RR-12 | `krci pipelinerun rerun {{SUCCEEDED_RUN_NAME}} -o json`                                  | portal  | —     | `exit=0; stdout_json.schemaVersion=1; stdout_json.data.rerunOf={{SUCCEEDED_RUN_NAME}}; stdout_json.data.pipeline={{PIPELINE_OK}}; stdout_json.data.origin=live; stdout_json.data.name~/^r-{{SUCCEEDED_RUN_NAME}}-/` |
| PR-RR-13 | `krci pipelinerun rerun {{SUCCEEDED_RUN_NAME}} --param {{PARAM_KNOWN_KEY}}={{PARAM_KNOWN_VALUE}} -o json` | portal | then `kubectl get pipelinerun <data.name> -n <namespace> -o jsonpath='{.spec.params[?(@.name=="{{PARAM_KNOWN_KEY}}")].value}'` | `exit=0; stdout_json.data.rerunOf={{SUCCEEDED_RUN_NAME}}`; the kubectl value equals `{{PARAM_KNOWN_VALUE}}` |
| PR-RR-14 | `krci pipelinerun rerun {{SUCCEEDED_RUN_NAME}} --dry-run`                                | portal  | —     | `exit=0; stdout~/^kind: PipelineRun$/; stdout~/dashboard\.tekton\.dev\/rerunOf: {{SUCCEEDED_RUN_NAME}}/` _(creates nothing)_ |
| PR-RR-15 | `krci pipelinerun rerun {{SUCCEEDED_RUN_NAME}} --dry-run --param {{PARAM_KNOWN_KEY}}={{PARAM_KNOWN_VALUE}} -o json` | portal | — | `exit=0; stdout_json.schemaVersion=1; stdout_json.data.kind=PipelineRun; stdout_json.data.metadata.labels."dashboard.tekton.dev/rerunOf"={{SUCCEEDED_RUN_NAME}}; stdout~/"value": "{{PARAM_KNOWN_VALUE}}"/` _(creates nothing)_ |
| PR-RR-16 | `krci pipelinerun rerun ghost-{{NONCE}}`                                                 | portal  | —     | `exit=1; stdout_empty; stderr~/The namespace \S+ has no PipelineRun ghost-{{NONCE}}\./`   |
| PR-RR-17 | `krci pipelinerun rerun ghost-{{NONCE}} -o json`                                         | portal  | —     | `exit=1; stdout_json.schemaVersion=1; stdout_json.error.message~/The namespace \S+ has no PipelineRun ghost-{{NONCE}}\./`; stderr `Error: ` followed by `stdout_json.error.message` |
| PR-RR-18 | `krci pipelinerun rerun {{BUILD_RUN_NAME}} --param git-source-url=x`                     | portal  | —     | `exit=1; stdout_empty; stderr~/The Portal manages the parameter git-source-url/; stderr~/krci pipelinerun start sets any parameter\.$/` |
| PR-RR-19 | `krci pipelinerun rerun {{BUILD_RUN_NAME}} --param nope-{{NONCE}}=1 -o json`             | portal  | —     | `exit=1; stdout_json.error.message~/does not declare the parameter nope-{{NONCE}} as a text parameter/` |
| PR-RR-20 | `KRCI_TOKEN=not-a-token krci pipelinerun rerun some-run`                                 | portal  | the portal rejects the token | `exit=1; stderr~/authentication required/; stderr~/krci auth login/` |

Not in e2e, covered by the contract test (`cmd/krci/contract_test.go`) and the
unit tests of `internal/portal/rerun.go`: the refusals of the Branch and
Environment checks (`branch_not_ready`, `branch_stale`, `build_in_progress`,
`deploy_in_progress`, `rerun_superseded` with the Build hint, `branch_not_found`),
which need a Source run with Project and Branch labels, and `permission_denied`.

- [x] `rerun` help, no name, a name that is not a DNS-1123 subdomain
- [x] `rerun` rejected `--param` (no `=`, empty name, twice, a flag as the value), unknown `-o`, `--dry-run -o table`, `-o yaml` without `--dry-run`
- [x] `rerun`: created run (table, JSON), `--param` override, dry run (YAML, JSON), `rerunOf`
- [x] `rerun`: unknown Source run, managed param, undeclared param, rejected token

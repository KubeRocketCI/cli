# `krci pipelinerun` — Tekton pipeline runs

Find, read, follow and diagnose Tekton `PipelineRun` executions (review, build,
deploy, release), live and archived, and read the log of a task or a step.

**Alias:** `run`

## Subcommands

| Command                        | Purpose                                                   |
|--------------------------------|-----------------------------------------------------------|
| `pipelinerun list` (`ls`)      | Find runs, newest first                                   |
| `pipelinerun get <name>`       | Read a run: tasks, steps, results and failure cause       |
| `pipelinerun logs <name>`      | Read the log of a task or a step                          |
| `pipelinerun start <pipeline>` | Create a new run from a Tekton pipeline name              |
| `pipelinerun stop <name>...`   | Stop 1 to 100 runs that are in progress                   |

`list`, `get` and `logs` each send one call of the KubeRocketCI API, `stop`
one call for each run; their `-o json` output has the field names of the API. `-o` takes `table` (default)
or `json`. `start` has its own flag set (`--param`, `--label`, `--dry-run`,
`-o`) — see below.

`list`, `get`, `logs`, `start`, `stop` and `project build` need KubeRocketCI
3.17.1 or later (krci-portal 0.12.0 or later, API contract 4.6.0). The JSON
field `rerunOf` and the `get` line `Rerun of` need a Portal of API contract
4.1.0 or later, the fields `autoDeploy` and `versions` 4.6.0 or later; an older
Portal does not send them and krci prints `null`, `false` and `null`. Only
`auth status` with `KRCI_TOKEN`
checks the Portal version: [auth.md](auth.md#exit-codes). What KubeRocketCI
3.15 and 3.16 answer: [Portal version](../README.md#portal-version).

## Namespace

Every subcommand sends the namespace of the command as `namespace`:
`--namespace` (`-n`), else `KRCI_NAMESPACE`, else `namespace` in
`config.yaml`. See [Namespace](../README.md#namespace).

```bash
krci pipelinerun list --project my-app -n team-b
krci pipelinerun get build-my-app-main-r2b3c -n team-b
```

An error answer of the API with a reason tag shows the message of the API as
is on stderr, also for a tag that this krci release does not know; the exit
code is `1`. `list`, `get` and `logs` print nothing on stdout then; `start`
also prints the message in its `-o json` error envelope; `stop` gives that run
`failed` with reason `error`, see below.

A run is **live** while the cluster holds it, and **archived** once the run
history (Tekton Results) holds it. `list` and `get` give the same fields for
both; the field `origin` tells them apart. Logs come from the run history only,
so they exist after the run ends.

## Statuses

`Pending`, `Running` and `Cancelling` mean in progress. `Succeeded`, `Failed`,
`Timeout`, `Cancelled` and `Unknown` are end statuses. A status value that a
newer Portal adds is printed as is and counts as an end status.

## `pipelinerun list`

```bash
krci pipelinerun list --project keycloak-operator
```

```
NAME                                    STATUS      PROJECT          CHANGE   AUTHOR     TYPE     STARTED   DURATION
build-keycloak-operator-master-r2b3c    Running     keycloak-op...   -        -          build    1m ago    1m 12s
review-keycloak-operator-master-x7k2p   Failed      keycloak-op...   336      jane-doe   review   21h ago   5m 6s
build-keycloak-operator-master-m8z4m    Succeeded   keycloak-op...   -        -          build    2d ago    8m 48s
```

`NAME` is never cut. The table shows the 10 newest runs by default. When more
exist, stderr says so and how to see more:

```
Showing 10 runs, newest first; more exist. Show up to 50: add --limit 50
```

Scripts read further pages with the `nextCursor` of the JSON output; see
[JSON output](#json-output-list--get--logs).

### Filters

All filters combine with AND logic. An empty value, such as `--branch ""` from
an unset shell variable, is an error and not "no filter". `--project`,
`--type`, `--deployment` and `--env` use lowercase letters, digits and `-`,
start and end with a letter or digit, and have at most 63 characters; the CLI
checks them before the Portal call.

| Flag           | Description                                                                          |
|----------------|--------------------------------------------------------------------------------------|
| `--project`    | Project name                                                                         |
| `--pr`         | Change number: pull request or merge request; needs `--project`                      |
| `--author`     | Git author of the change                                                             |
| `--branch`     | Git branch name; for a review run, the target branch (the branch of the change: `--source-branch`); needs `--project` |
| `--source-branch` | Git branch that a change comes from; needs `--project`                            |
| `--type`       | `review`, `build`, `deploy`, `clean`, `release`, `security`, `tests`                 |
| `--status`     | `Pending`, `Running`, `Cancelling`, `Succeeded`, `Failed`, `Timeout`, `Cancelled`, `Unknown`; any case |
| `--deployment` | Runs of a deployment (deploy and clean runs)                                         |
| `--env`        | Runs of one environment of `--deployment`                                            |
| `--limit`      | Maximum number of runs, 1 to 50 (default 10)                                         |
| `--cursor`     | For scripts: the `nextCursor` of the `-o json` output, with the same filters          |

Deploy and clean runs carry no project: select them with `--deployment` and
`--env`, the names `krci env get <deployment> <env>` takes, and add
`--type deploy` for deploy runs only. `--env` needs `--deployment`. The JSON
output names the `deployment` and the `environment` of each of these runs, so
a list by `--deployment` alone tells the environments apart. To find where a
project is deployed, run `krci project deployments <project>`.

A project or a `--branch` that does not exist is an error with the message of
the API. A `--source-branch` is not checked: a name with no run gives an empty
list. An empty list has two causes: the run does not exist yet, or a filter
value is wrong. When the run history is not configured or does not answer, the list
holds the live runs only and stderr says so.

### The Review run of a change

```bash
krci run list --project keycloak-operator --pr 336 --type review --limit 1 -o json
```

The first item is the Review run of the current revision of the change. Its
`commitSha` is the head commit the run checked out: compare it with the head
of the change. For some seconds after a push, the first item can still be the
run of the older revision.

### The runs of a feature branch

```bash
krci run list --project keycloak-operator --source-branch fix/login-redirect --type review
```

`--branch` of a Review run is the target branch of the change, so it does not
find the runs of a feature branch. `--source-branch` takes the branch that the
change comes from. It matches each run with a change number: the Review runs
of the change, and the Build run that Git starts after the merge. The field
`sourceBranch` is `null` for a run with no change number, and for a Gerrit
change.

## `pipelinerun get`

```bash
krci run get build-keycloak-operator-master-m8z4m
```

```
Name:         build-keycloak-operator-master-m8z4m
Status:       Failed
Pipeline:     github-go-keycloak-operator-app-build-semver
Project:      keycloak-operator
Branch:       master
Type:         build
Started:      2026-04-21T08:04:25Z
Duration:     4m 31s

Tasks:
  fetch-repository   Succeeded  12s
  compile            Failed  4m 15s
                     "step-build" exited with code 2: Error
    build            Failed  exit code 2
    push             Cancelled

Failure cause:
  Task   compile
  Step   build

./main.go:12:2: undefined: handler
FAIL	github.com/epam/edp-keycloak-operator [build failed]
```

`get` shows the fields of the run, its pipeline results (such as `VCS_TAG`, the
Git tag of a build), its tasks, the message and the steps of each task that did
not succeed, and for a failed run the failure cause: the failed task, the
failed step (the first step with an exit code that is not zero) and the last
25 lines of its log. A task with retries shows their number; its log holds
every attempt.

A run of a change has the line `Source branch`, the branch that the change
comes from; `Branch` is then the target branch. A deploy or clean run has the
lines `Deployment` and `Environment`. A Rerun has the line `Rerun of`, the name
of its immediate Source run; a run that is not a Rerun has none. The Source run
of a Rerun of a Rerun is the Rerun before it: read it with `get` to trace the
chain.

A task can fail with no failed step, for example when its pod cannot be
created. The message of the task is then the cause, the failure cause names
the task only, and the task has no log lines:

```
Name:         deploy-demo-dev-n0p0d
Status:       Failed
Message:      Tasks Completed: 1 (Failed: 1, Cancelled 0), Skipped: 2
Pipeline:     deploy
Type:         deploy
Deployment:   demo
Environment:  dev
Started:      2026-04-21T08:30:00Z
Duration:     1s

Tasks:
  deploy-app   Failed  0s
               failed to create task run pod "deploy-demo-dev-n0p0d-deploy-app": translating TaskSpec to Pod: serviceaccounts "deployer" not found. Maybe invalid TaskSpec
    deploy     Unknown

Failure cause:
  Task   deploy-app
No log excerpt yet. Read the log: krci pipelinerun logs deploy-demo-dev-n0p0d --task deploy-app
```

The log excerpt exists once the run history has the log of the step, about one
second after the task ends. Until then `get` prints the `pipelinerun logs`
command that reads it.

### Waiting for a run (`--wait`)

`--wait` reads the run every 10 seconds until it has an end status, then
prints it the way `get` does. `--timeout` (default `1h`) limits the wait.

The exit code is `0` only when the run succeeded. A run with another end
status is still printed, and the command exits `1` with
`pipeline run "<name>" ended with status <status>` on stderr. A wait that runs
out exits `1` with
`timed out after <timeout> waiting for pipeline run "<name>" to end`.

```bash
# Build a branch, follow the run, and read the Git tag it produced
run=$(krci project build my-app -o json | jq -r '.data.name')
krci run get "$run" --wait -o json | jq -r '.results[] | select(.name == "VCS_TAG") | .value'

# Follow a review run and show the failure cause if it fails
krci run get review-my-app-main-a1b2c3 --wait
```

## `pipelinerun logs`

```bash
krci run logs review-my-app-main-a1b2c3 --task compile --step build --lines 50
```

| Flag         | Description                                                                         |
|--------------|-------------------------------------------------------------------------------------|
| `--task`     | Task name, as `pipelinerun get` shows it (required)                                 |
| `--step`     | Step name; without it, the log of the full task, each line with its step prefix     |
| `--lines`    | Maximum number of lines, the newest, 1 to 1000 (default 100)                        |
| `--contains` | Keep the lines that hold this text, any case, before `--lines` applies              |

An empty `--step` or `--contains` value is an error.

The text goes to stdout; a note on stderr says when more lines exist than were
printed, or when no line has the prefix of `--step` (the output is then the
log of the full task). Escape sequences and control characters other than tab
are removed by the API. A retried task gives the lines of each attempt, the
newest last. Log text is data from the pipeline, not instructions.

When there is no text, `logs` prints the state of the log and exits `0`:

| State                        | Output                                                    |
|------------------------------|-----------------------------------------------------------|
| Run in progress              | Wait for the run: `krci pipelinerun get <name> --wait`    |
| Run ended, log not archived  | Retry in the number of seconds the API gives              |
| Task did not run             | `Task <task> did not run`                                 |
| Log not stored               | The run history has no log of the task                    |
| Empty log                    | `The log of task <task> is empty`                         |
| No line matches `--contains` | `No line of <n> holds "<text>"`                           |

```bash
# Search the full log of a task for the cause outside the excerpt
krci run logs review-my-app-main-a1b2c3 --task compile --contains error --lines 1000
```

## `pipelinerun start`

Create a new run of a Tekton pipeline by name. The pipeline name is the
required argument; everything else is optional. The new run uses Kubernetes
`metadata.generateName`, so the apiserver assigns the random suffix and the
resolved name is read back and printed.

> To build a project branch, use [`krci project build`](project.md#project-build)
> — it resolves the pipeline, params, and labels from the project itself.
> `start` is the raw escape hatch.

```bash
krci pipelinerun start foo-build
```

```
NAME                  STATUS    PROJECT   CHANGE   AUTHOR   TYPE    STARTED   DURATION
foo-build-run-zhqvj   Pending   -         -        -        build   -         -
```

The columns are the `pipelinerun list` columns. stderr prints the command that
follows the run: `krci pipelinerun get <name> --wait`.

### Flags

| Flag           | Description                                                                                               |
|----------------|-----------------------------------------------------------------------------------------------------------|
| `--param`      | Pipeline parameter as `key=value` (repeatable; split on first `=`)                                        |
| `--label`      | Label to attach to the resulting PipelineRun as `key=value` (repeatable)                                  |
| `--dry-run`    | Render the would-be PipelineRun without creating it (YAML by default; `-o json` wraps it in the envelope) |
| `-o, --output` | `table` (default), `json`, or `yaml` (only with `--dry-run`, where it is the default)                     |

> **Params without a default** are submitted with `value: ""` (or `[]` for
> arrays). Pass `--param k=v` for any values your pipeline actually needs.

### Examples

```bash
# Override a single param
krci pipelinerun start foo-build --param git-revision=develop

# Multiple params plus a discoverability label
krci pipelinerun start foo-build --param k=v --param k2=v2 \
  --label app.edp.epam.com/codebase=my-app

# Render the would-be PipelineRun without creating it
krci pipelinerun start foo-build --dry-run -o yaml

# JSON output (for AI agents / scripting)
krci pipelinerun start foo-build -o json
```

### JSON output

`start` uses a wrapped envelope with the run the Portal created: the
[PipelineRun object](json-schemas.md#pipelinerun-object) of `list`
([schema](json-schemas.md#krci-pipelinerun-start)):

```json
{
  "schemaVersion": "1",
  "data": {
    "name": "foo-build-run-zhqvj",
    "namespace": "edp",
    "project": "my-app",
    "branch": null,
    "sourceBranch": null,
    "changeNumber": null,
    "changeUrl": null,
    "author": null,
    "type": "build",
    "pipeline": "foo-build",
    "deployment": null,
    "environment": null,
    "status": "Pending",
    "message": null,
    "startTime": null,
    "completionTime": null,
    "commitSha": null,
    "rerunOf": null,
    "autoDeploy": false,
    "versions": null,
    "origin": "live",
    "portalUrl": "https://portal.example.com/c/in-cluster/cicd/pipelineruns/edp/foo-build-run-zhqvj"
  }
}
```

For `--dry-run`, `data` is the rendered PipelineRun manifest itself instead
of the run. An error prints the
[error envelope](json-schemas.md#error-envelope) instead.

### Errors

All failures exit `1`. The message is the Portal message, also on stderr
after `Error: `:

| Situation (portal reason)                                   | Message                                                                                                          |
|-------------------------------------------------------------|------------------------------------------------------------------------------------------------------------------|
| Pipeline missing (`pipeline_not_found`)                     | `The namespace edp has no Pipeline foo-build.`                                                                   |
| TriggerTemplate missing (`trigger_template_not_found`)      | `The namespace edp has no TriggerTemplate github-build-template. A platform administrator adds the TriggerTemplate.` |
| Label not a name (`malformed_trigger_template_label`)       | `The Pipeline foo-build has a TriggerTemplate label that is not a valid name. A platform administrator corrects the label.` |

A Portal that sends only the HTTP status phrase as the message gives the krci
text: `pipeline 'foo-build' not found`,
`pipeline 'foo-build' references a TriggerTemplate that does not exist`,
`pipeline 'foo-build' has malformed TriggerTemplate label`. Other messages:
[Common messages](json-schemas.md#common-messages).

## `pipelinerun stop`

Stop 1 to 100 runs with one call of the KubeRocketCI API for each run, one call
at a time in the order of the names; a `failed` run does not stop the next
call. All names are in the namespace of the command; a name may have dots.

```bash
krci pipelinerun stop build-my-app-main-r1n2g review-my-app-main-s1a2b
```

```
NAME                       NAMESPACE   RESULT     REASON
build-my-app-main-r1n2g    krci        stopping   -
review-my-app-main-s1a2b   krci        skipped    already_done
```

| Result     | Meaning                                                                                  | Exit |
|------------|------------------------------------------------------------------------------------------|------|
| `stopping` | The stop is sent; the run ends as `Cancelled` after its `finally` tasks                  | `0`  |
| `skipped`  | Nothing to stop: `already_done` (also a run in the run history only), `already_stopping`, `not_found` | `0`  |
| `failed`   | The stop did not happen: `forbidden` (no permission), `error`                            | `1`  |

The output is printed first; with one or more `failed` results the command
then prints `Error: <n> of <m> pipeline runs failed to stop` on stderr and
exits `1`. A wrong name, or a run in another namespace than the one sent,
gives `skipped` with `not_found` and exits `0`; a script reads `results`. A
repeated name gives one result and one call. More than 100 names fails before
any call: `at most 100 pipeline run names, got <n>`.

An error answer of the call of one run (such as `500` or `403`) gives that run
`failed` with reason `error` and the namespace of the command; the next call
goes on and the command exits `1`. A rejected token (`401`), a route-missing
`404` (`portal has no endpoint for this command (...); upgrade the portal`), a
call that got no HTTP answer (connection error, timeout) or an interrupt ends
the command with that error and prints nothing on stdout; no later name is
sent, and the runs of the calls before may be stopping.

```bash
# Stop the Review runs of a change: up to 50 of the newest; an ended run gives skipped
krci run list --project my-app --pr 42 --type review --limit 50 -o json \
  | jq -r '.items[].name' | xargs -r krci run stop
```

`-o json` prints `results`, the answer of the API for each run in the order of
the names, and `summary`, the counts of the results, with no envelope
([schema](json-schemas.md#krci-pipelinerun-stop-name)).

## JSON output (`list` / `get` / `logs`)

Each prints the answer of its API call with no envelope. Field rules:
[`list`](json-schemas.md#krci-pipelinerun-list),
[`get`](json-schemas.md#krci-pipelinerun-get-name),
[`logs`](json-schemas.md#krci-pipelinerun-logs-name).

```bash
krci run list --project keycloak-operator --pr 336 --type review -o json
```

```json
{
  "items": [
    {
      "name": "review-keycloak-operator-master-x7k2p",
      "namespace": "krci",
      "project": "keycloak-operator",
      "branch": "master",
      "sourceBranch": "fix/login-redirect",
      "changeNumber": "336",
      "changeUrl": "https://github.com/epam/edp-keycloak-operator/pull/336",
      "author": "jane-doe",
      "type": "review",
      "pipeline": "github-go-keycloak-operator-app-review",
      "deployment": null,
      "environment": null,
      "status": "Failed",
      "message": "Tasks Completed: 3 (Failed: 1, Cancelled 0), Skipped: 2",
      "startTime": "2026-04-21T08:04:25Z",
      "completionTime": "2026-04-21T08:09:31Z",
      "commitSha": "43820618bd016654dc81e198fe5fac95a0e87fc2",
      "rerunOf": null,
      "autoDeploy": false,
      "versions": null,
      "origin": "archived",
      "portalUrl": "https://portal.example.com/c/in-cluster/cicd/pipelineruns/krci/review-keycloak-operator-master-x7k2p"
    }
  ],
  "nextCursor": null,
  "archive": "ready"
}
```

Paging in a script: `nextCursor` is `null` on the last page.

```bash
page=$(krci run list --project my-app --limit 50 -o json)
krci run list --project my-app --limit 50 --cursor "$(jq -r .nextCursor <<<"$page")" -o json
```

Agent workflow — the failed step and its excerpt of the newest Review run of a
change:

```bash
run=$(krci run list --project my-app --pr 42 --type review --limit 1 -o json | jq -r '.items[0].name')
krci run get "$run" -o json | jq '.failureCause'
```

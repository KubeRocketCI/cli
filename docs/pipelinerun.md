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
| `pipelinerun rerun <name>`     | Run a pipeline run again, optionally with other params    |
| `pipelinerun stop <name>...`   | Stop 1 to 100 runs that are in progress                   |

`list`, `get` and `logs` each send one call of the KubeRocketCI API, `rerun`
one call, two after a `rerun_superseded` answer, `stop` one call for each run; their `-o json` output has the field names of the
API. `-o` takes `table` (default) or `json`. `start` has its own flag set
(`--param`, `--label`, `--dry-run`, `-o`) and `rerun` too (`--param`,
`--dry-run`, `-o`) — see below.

`list`, `get`, `logs`, `start`, `stop` and `project build` need API contract
3.0.0 or later, `rerun` 4.2.0; krci uses API contract 4.11.0. The JSON
field `rerunOf` and the `get` line `Rerun of` need a Portal of API contract
4.1.0 or later, the fields `autoDeploy` and `versions` 4.6.0 or later, the
field `gitTag` and the `get` line `Git tag` 4.9.0 or later; an older Portal does
not send them and krci prints `rerunOf`, `versions` and `gitTag` as `null` and
`autoDeploy` as `false`. Only `auth status` with `KRCI_TOKEN`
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
and `rerun` also print the message in their `-o json` error envelope; `stop`
gives that run `failed` with reason `error`, see below.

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

Deploy and clean runs carry no project: `--project` with `--type deploy` or
`--type clean` is an error. Select these runs with `--deployment` and
`--env`, the names `krci env get <deployment> <env>` takes, and add
`--type deploy` for deploy runs only. `--env` needs `--deployment`. The JSON
output names the `deployment` and the `environment` of each of these runs, so
a list by `--deployment` alone tells the environments apart. To find where a
project is deployed, run `krci project deployments <project>`.

A project or a `--branch` that does not exist is an error with the message of
the API. A `--deployment` or `--env` that does not exist is an error too: for an
empty first page, the command reads the deployment or the environment in one
more call. A `--source-branch` is not checked: a name with no run gives an empty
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

A Build run that recorded a Git tag has the line `Git tag`, after `Commit`: the
`VCS_TAG` result of the run, the tag that the build set on the commit. A run
with no tag has no line. The `-o json` output of `get` and `list` has the field
`gitTag`, `null` when the run has no tag. An archived item of `list` can have
`null` for a run that has a tag: read the run with `get`.

A Deploy run (type `deploy`) has the line `AutoDeploy`: `yes` when AutoDeploy
started the run, `no` for a run that a user started. When `versions` is not
`null`, the block `Versions` lists the Versions that the run requests, one row
for each project: the project, the version, and `CUSTOM VALUES` (`yes`, `no`,
or `-` when the request does not say); a request with no project prints
`(none)`. Compare them with `krci env projects <deployment> <env>`. A Deploy
run whose request the Portal cannot read has the line `AutoDeploy` and no
block; a run of another type has neither. The line and the block need API
contract 4.6.0 or later: a Portal that sends neither field gives the line
`AutoDeploy: no` and no block. The `-o json` output has the fields `autoDeploy`
and `versions` of every run, as the Portal answers them.

```
Name:         deploy-demo-dev-k4m2p
Status:       Succeeded
Pipeline:     deploy
Type:         deploy
Deployment:   demo
Environment:  dev
AutoDeploy:   no
Started:      2026-01-02T10:00:00Z
Duration:     1m 20s

Versions:
PROJECT   VERSION            CUSTOM VALUES
my-app    1.4.0-SNAPSHOT.8   yes
my-web    2.0.1              no

Tasks:
  deploy-app   Succeeded  1m 10s
```

`list` passes `autoDeploy` and `versions` in `-o json`; its table is unchanged.
An archived item of `list` can show `autoDeploy` `false` for a run that
AutoDeploy started, and has `versions` `null`: read the run by name for the
stored values.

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
    "gitTag": null,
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

## `pipelinerun rerun`

Run a pipeline run again. The argument is the name of the Source run. The
Portal copies the Source run into a new run of the same Pipeline with the same
labels; every param keeps the value of the Source run, and `--param` sets the
text params it names. One call of the KubeRocketCI API
(`POST /rest/v1/pipelineruns/{name}/reruns`, since API contract 4.2.0).

```bash
krci pipelinerun rerun build-my-app-main-f9x8y
```

```
NAME                             STATUS    PROJECT   CHANGE   AUTHOR   TYPE    STARTED   DURATION
r-build-my-app-main-f9x8y-k3m4   Pending   my-app    -        -        build   -         -
```

The output is the one of [`pipelinerun start`](#pipelinerun-start): the columns
are the `pipelinerun list` columns, and stderr prints the command that follows
the run, `krci pipelinerun get <name> --wait`. The new run has the name of the
Source run in `rerunOf`: `pipelinerun get` shows it in the line `Rerun of` and
in JSON, and `pipelinerun list -o json` has it for a run in the cluster. The
`list` table has no column for it, and an archived item of `list` has
`rerunOf` `null` when its run history record carries no Rerun label: read the
run with `get`.

### Flags

| Flag                | Description                                                                                                  |
|---------------------|--------------------------------------------------------------------------------------------------------------|
| `--param`           | Text param of the Pipeline as `name=value` (repeatable; split on first `=`)                                  |
| `--dry-run`         | Render the manifest of the new run without creating it (YAML by default; `-o json` wraps it in the envelope) |
| `-n, --namespace`   | Namespace of the Source run and of the new run, see [Namespace](#namespace)                                   |
| `-o, --output`      | `table` (default), `json`, or `yaml` (only with `--dry-run`, where it is the default)                        |

A `--param` value without `=`, an empty name, or one name given twice is a
usage error: nothing is sent. The Portal refuses a param that the Pipeline does
not declare as a text param (`param_not_declared`) and a param that it manages
for the run type (`managed_param_override`); `krci pipelinerun start` sets any
param.

### The revision a Rerun builds

| Source run                                                  | Revision of the new run             |
|-------------------------------------------------------------|-------------------------------------|
| GitLab Build run, GitLab Review run                         | The same commit as the Source run   |
| GitHub run                                                  | The current head of the Branch      |
| Build run that the Portal started (`krci project build`)    | The current head of the Branch      |
| Gerrit run, Bitbucket run                                   | Not confirmed                       |

A Review run also starts again with a comment that begins with `/recheck` on
the pull request or merge request in the Git provider. `krci` posts no comment.

### Refusals

A dry run is not refused by the checks below.

- A Rerun of a Build run is refused when the Branch is not ready
  (`branch_not_ready`) or stale (`branch_stale`), when a build of the Branch is
  in progress (`build_in_progress`), and when a newer Build run of the Branch
  exists (`rerun_superseded`). A Branch that does not exist gives
  `branch_not_found`.
- A Rerun of a Deploy run or a Clean run is refused when a Deploy run or a
  Clean run of the Environment is in progress (`deploy_in_progress`), and when a
  newer one exists (`rerun_superseded`).

The `rerun_superseded` answer carries no run type. After it, `krci` sends one
more call, the read of the Source run (`GET /rest/v1/pipelineruns/{name}`), and
adds the hint `Start a new Build run with krci project build.` when the Source
run is a Build run. A read that fails leaves the Portal message as it is.

### Examples

```bash
# Run again with the params of the Source run
krci pipelinerun rerun build-my-app-main-f9x8y

# Set a text param of the Pipeline
krci pipelinerun rerun build-my-app-main-f9x8y --param git-revision=develop

# Render the manifest of the new run without creating it
krci pipelinerun rerun build-my-app-main-f9x8y --dry-run

# The Source run is in another namespace
krci pipelinerun rerun build-my-app-main-f9x8y -n team-b -o json
```

### Rerun JSON output

`rerun` prints the same envelope as [`start`](#pipelinerun-start)
([schema](json-schemas.md#krci-pipelinerun-rerun-name)); `data` is the new run,
with `rerunOf` set to the Source run:

```json
{
  "schemaVersion": "1",
  "data": {
    "name": "r-build-my-app-main-f9x8y-k3m4",
    "namespace": "krci",
    "project": "my-app",
    "branch": "main",
    "type": "build",
    "pipeline": "my-app-build-semver",
    "status": "Pending",
    "rerunOf": "build-my-app-main-f9x8y",
    "origin": "live"
  }
}
```

The example lists the main fields; the run has every field of the
[PipelineRun object](json-schemas.md#pipelinerun-object). For `--dry-run`,
`data` is the manifest of the new run. An error prints the
[error envelope](json-schemas.md#error-envelope) with the message only.

### Rerun errors

All failures exit `1`. The message is the Portal message, also on stderr after
`Error: `. For `managed_param_override` and for `rerun_superseded` of a Build
run, krci adds its hint after one space. The Portal message names the objects
and the namespace.

| Situation (portal reason)                                    | Message (Portal message, then hint)                                                                                                                  |
|--------------------------------------------------------------|------------------------------------------------------------------------------------------------------------------------------------------------------|
| Managed param (`managed_param_override`)                     | `<Portal message> krci pipelinerun start sets any parameter.`                                                                                         |
| Param not declared as a text param (`param_not_declared`)    | `The Pipeline my-app-build-semver does not declare the parameter nope as a text parameter. Remove it from the request or choose a declared text parameter.` |
| Source run missing (`pipelinerun_not_found`)                 | `The namespace krci has no PipelineRun build-my-app-main-f9x8y. The list call gives the PipelineRun names.`                                            |
| Pipeline missing (`pipeline_not_found`)                      | `The namespace krci has no Pipeline my-app-build-semver.`                                                                                             |
| Branch missing (`branch_not_found`)                          | `The Project my-app has no Branch main.`                                                                                                              |
| Project missing (`project_not_found`)                        | `The namespace krci has no Project my-app.`                                                                                                           |
| Build running (`build_in_progress`)                          | `A build of this Branch is in progress: the PipelineRun build-my-app-main-q1w2e in the namespace krci. Start a new build after this PipelineRun ends.` |
| Deploy or Clean run running (`deploy_in_progress`)           | `A Deploy run or a Clean run of this Environment is in progress: the PipelineRun deploy-demo-dev-q9r8s in the namespace krci. Call again after this PipelineRun ends.` |
| Newer run exists (`rerun_superseded`)                        | `<Portal message>`; of a Build run: `<Portal message> Start a new Build run with krci project build.`                                                 |
| Branch not ready (`branch_not_ready`)                        | `The Branch main of the Project my-app is not ready. A build can start when the status of the Branch is created.`                                     |
| Branch stale (`branch_stale`)                                | The Portal message, which names the project and the Git branch                                                                                        |
| No RBAC (`permission_denied`)                                | The Portal message, which names the namespace, the verb and the resource                                                                              |

A Portal that sends only the HTTP status phrase as the message gives the krci
text of the reason; `<name>` is the Source run:

| Portal reason            | Message                                                                                                                  |
|--------------------------|--------------------------------------------------------------------------------------------------------------------------|
| `managed_param_override` | `a parameter of the request is managed by the Portal for pipeline run '<name>'; krci pipelinerun start sets any parameter.` |
| `param_not_declared`     | `a parameter of the request is not declared as a text parameter by the Pipeline of pipeline run '<name>'`                 |
| `pipelinerun_not_found`  | `pipeline run '<name>' not found`                                                                                        |
| `pipeline_not_found`     | `pipeline run '<name>' references a pipeline that does not exist`                                                        |
| `branch_not_found`       | `the branch of pipeline run '<name>' not found`                                                                          |
| `project_not_found`      | `the project of pipeline run '<name>' not found`                                                                         |
| `build_in_progress`      | `a build is already running for the branch of pipeline run '<name>'`                                                     |
| `deploy_in_progress`     | `a deploy run or a clean run of the environment of pipeline run '<name>' is in progress`                                 |
| `rerun_superseded`       | `a newer run of the branch or environment of pipeline run '<name>' exists`; of a Build run: `a newer run of the branch or environment of pipeline run '<name>' exists. Start a new Build run with krci project build.` |
| `branch_not_ready`       | `the branch of pipeline run '<name>' is not ready (status must be 'created')`                                            |
| `branch_stale`           | `the branch of pipeline run '<name>' is stale`                                                                           |
| `permission_denied`      | `permission denied to rerun pipeline run '<name>'`                                                                       |

| Other answer                                               | Message                                                                                                                 |
|------------------------------------------------------------|-------------------------------------------------------------------------------------------------------------------------|
| A Portal before API contract 4.2.0 (route missing)         | `portal has no endpoint for this command (Route POST:/rest/v1/pipelineruns/build-my-app-main-f9x8y/reruns not found); upgrade the portal` |
| 404 with no reason                                         | `pipeline run 'build-my-app-main-f9x8y' not found`                                                                      |
| Not signed in                                              | `authentication required: unauthorized: please run 'krci auth login'`                                                   |
| Any other reason, also one that krci does not know         | The Portal message as is                                                                                                |

Other messages: [Common messages](json-schemas.md#common-messages).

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
      "gitTag": null,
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

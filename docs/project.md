# `krci project` — Codebase resources

Inspect the `Codebase` resources registered in the Portal — applications,
libraries, autotests, and infrastructure repos — and trace where each one
is currently deployed.

**Alias:** `proj`

## Subcommands

| Command                              | Purpose                                                                              |
|--------------------------------------|--------------------------------------------------------------------------------------|
| `project list` (`ls`)                | List the projects of a namespace: filters and pages                                  |
| `project get <name>`                 | Show a single project                                                                |
| `project deployments <project>`      | Every (deployment, env) row where the project is registered, with health/version    |
| `project versions <project>`         | The image versions the build pipeline has pushed, per branch                        |
| `project build <name>`               | Start the build pipeline of a project branch — the Portal's Build button           |

All accept `-o, --output` with `table` (default) or `json`; `build` also takes
`yaml` under `--dry-run`.

`list`, `get` and `build` need API contract 3.0.0 or later; `deployments` and
`versions` also work on 3.15 and 3.16. What KubeRocketCI 3.15 and 3.16 answer:
[Portal version](../README.md#portal-version).

All work in the namespace of the command: `--namespace` (`-n`), else
`KRCI_NAMESPACE`, else `namespace` in `config.yaml`. `list`, `get` and `build`
send it as `namespace`; `deployments` and `versions` read in it. See
[Namespace](../README.md#namespace).

## `project list`

Lists the projects of a namespace, sorted by name, with one call of the
KubeRocketCI API.

```bash
krci project list
```

```
NAME           TYPE          LANGUAGE     BUILD TOOL   DEFAULT BRANCH   CI TOOL   VERSIONING   STATUS
orders-ui      application   javascript   npm          main             tekton    semver       created
payments-api   application   java         maven        main             tekton    default      created
shared-libs    library       python       python       master           tekton    default      failed
smoke-tests    autotest      java         gradle       main             tekton    default      created
```

A `-` is a value the project does not have. On a terminal the name links to
the project in the Portal.

### Flags

| Flag           | Description                                                                                  |
|----------------|----------------------------------------------------------------------------------------------|
| `--type`       | Project type: `application`, `autotest`, `library`, `infrastructure` or `system`             |
| `--search`     | A part of the project name: letters, digits, `-` and `.`; any case                           |
| `--limit`      | Projects on a page, 1 to 100 (default 50)                                                     |
| `--cursor`     | The `nextCursor` of the `-o json` output: the next page, with the same filters                |
| `-o, --output` | `table` (default) or `json`                                                                   |

The API checks the values of the flags: a value out of range, such as
`--limit 101`, fails with the message of the API. A page holds at most 50
projects with no `--limit`. When more projects exist, the table output says so
on stderr, and the JSON output has a `nextCursor` that is not `null`. The CLI
does not read the next pages by itself.

JSON output, a bare object with `items` and `nextCursor`
([schema](json-schemas.md#krci-project-list)):

```bash
# Libraries whose name holds "lib"
krci project list --type library --search lib -o json

# Failed projects
krci project list -o json | jq -r '.items[] | select(.status=="failed") | .name'

# Every page (bash and zsh)
args=()
while :; do
  page=$(krci project list --limit 100 "${args[@]}" -o json) || break
  jq -r '.items[].name' <<<"$page"
  cursor=$(jq -r '.nextCursor // empty' <<<"$page")
  [ -n "$cursor" ] || break
  args=(--cursor "$cursor")
done
```

## `project get`

Shows one project with one call of the KubeRocketCI API.

```bash
krci project get payments-api
```

```
Name:           payments-api
Namespace:      team-a
Type:           application
Language:       java
Build Tool:     maven
Framework:      java17
Git Server:     github
Git URL:        https://github.com/example-org/payments-api
Default Branch: main
CI Tool:        tekton
Versioning:     default
Status:         created
Available:      true
Portal URL:     https://portal.example.com/c/in-cluster/projects/team-a/payments-api
```

`Name`, `Namespace`, `Status` and `Available` always have a line; a null
`Status` shows `-`. Another field the project does not have has no line.
`Message` shows the detailed message of the status when the platform reports
one.

JSON output, a bare object ([schema](json-schemas.md#krci-project-get-name)):

```json
{
  "name": "payments-api",
  "namespace": "team-a",
  "type": "application",
  "language": "java",
  "buildTool": "maven",
  "framework": "java17",
  "gitServer": "github",
  "gitUrl": "https://github.com/example-org/payments-api",
  "defaultBranch": "main",
  "ciTool": "tekton",
  "versioningType": "default",
  "status": "created",
  "message": null,
  "available": true,
  "portalUrl": "https://portal.example.com/c/in-cluster/projects/team-a/payments-api"
}
```

Pull a single field from an agent workflow:

```bash
krci project get payments-api -o json | jq -r '.defaultBranch'
```

### Errors

| Condition                    | Message                                                                                                   |
|------------------------------|-----------------------------------------------------------------------------------------------------------|
| No such project (`project_not_found`) | The message of the API: `The namespace team-a has no Project payments-api.`                        |
| No RBAC (`permission_denied`) | The message of the API, which names the namespace, the verb and the resource                             |
| Not signed in                | `authentication required: unauthorized: please run 'krci auth login'`                                    |
| A 404 with no message of the API | `project "payments-api" not found`                                                                    |
| Name not lowercase letters, digits and `-` | `<name> must be a valid DNS-1123 name: …`; no request is sent                                |

## `project deployments`

Answers "where is my project deployed, and at what version?" — one row per
(deployment, env) pair where the project is registered, with current
health, sync, version, image digest, cluster, namespace, and ingress URLs.

```bash
krci project deployments payments-api
```

```
DEPLOYMENT    ENV     STATUS        SYNC        VERSION   IMAGE_SHA          CLUSTER       NAMESPACE             INGRESS
my-pipeline   dev     healthy       synced      1.2.3     sha256:abc12345    cluster-a     my-pipeline-dev       payments-api.dev.example.com
my-pipeline   stage   healthy       synced      1.2.3     sha256:abc12345    cluster-a     my-pipeline-stage     payments-api.stage.example.com
my-pipeline   prod    progressing   synced      1.2.3     sha256:abc12345    cluster-a     my-pipeline-prod      payments-api.prod.example.com
other-pipe    dev     degraded      outofsync   1.2.0     sha256:def34567    cluster-b     other-pipe-dev        payments-api.dev2.example.com
legacy        dev     -             -           -         -                  cluster-a     legacy-dev            -
```

Columns (in order, `INGRESS` is always last):

- **DEPLOYMENT / ENV** — the (CDPipeline, Stage) pair
- **STATUS** — ArgoCD health: `healthy` (green), `degraded` / `missing` (red),
  `progressing` (blue, same color as a running pipeline run), `-` when the project is
  registered but no `Application` exists yet
- **SYNC** — ArgoCD sync state (`synced`, `outofsync`, `unknown`); `-` when not deployed
- **VERSION** — derived from the Argo Application's helm `image.tag` parameter (or
  `targetRevision` when no helm parameter is set)
- **IMAGE_SHA** — short content digest (`sha256:` + first 8 hex chars = 15 visible chars)
  matched from `status.summary.images`. Full digest in `-o json`
- **CLUSTER / NAMESPACE / TRIGGER TYPE** — Stage's static placement, populated even on
  `deployed: false` rows so you see the full footprint
- **INGRESS** — hostnames from the Application's `status.summary.externalURLs`. Multiple
  URLs stack across visual rows (project name appears only on the first row); hostnames
  are truncated at 50 chars but the OSC 8 hyperlink target keeps the full URL —
  `cmd-click` opens it

Sort order: `deployment` ascending, then `Stage.spec.order` ascending.

### "Registered but not deployed" rows

When a project is listed in `CDPipeline.spec.applications` but no
`Application` resource exists yet, the row is emitted with `-` placeholders
in the dynamic columns (table) or `null` in JSON, and `deployed: false`.
`cluster`, `namespace`, and `triggerType` still come through from the Stage
so you see exactly where the project will land once deployed.

### JSON envelope

Schema: [json-schemas.md](json-schemas.md#krci-project-deployments-project).

```bash
krci project deployments payments-api -o json
```

```json
{
  "schemaVersion": "1",
  "data": {
    "project": "payments-api",
    "rows": [
      {
        "deployment": "my-pipeline",
        "env": "dev",
        "deployed": true,
        "status": "healthy",
        "sync": "synced",
        "version": "1.2.3",
        "imageTag": "1.2.3",
        "imageDigest": "sha256:abc12345...",
        "cluster": "cluster-a",
        "namespace": "my-pipeline-dev",
        "triggerType": "Auto",
        "deployedAt": "2026-04-25T08:00:00Z",
        "ingressUrls": ["https://payments-api.dev.example.com"],
        "argocdUrl": "/applications/my-pipeline-dev-payments-api",
        "conditions": [],
        "operation": {
          "phase": "Succeeded",
          "message": "successfully synced (all tasks run)",
          "startedAt": "2026-04-25T07:59:40Z",
          "finishedAt": "2026-04-25T08:00:00Z"
        }
      },
      {
        "deployment": "legacy",
        "env": "dev",
        "deployed": false,
        "status": null,
        "sync": null,
        "version": null,
        "imageTag": null,
        "imageDigest": null,
        "cluster": "cluster-a",
        "namespace": "legacy-dev",
        "triggerType": "Auto",
        "deployedAt": null,
        "ingressUrls": [],
        "argocdUrl": null,
        "conditions": [],
        "operation": null
      }
    ]
  }
}
```

`conditions[]` is always an array and lists the Argo CD `status.conditions`
of the row's Application (`type`, `message`, `lastTransitionTime`); this is
where the reason behind an `unknown` status lives. `operation` summarizes
the last sync (`phase`, `message`, `startedAt`, `finishedAt`) and is `null`
for `deployed: false` rows and for Applications never synced. The table view
does not show either; use `krci env projects <deployment> <env>` for the
Conditions block.

A project of no deployment is success: `data.rows: []`, exit `0`, with
`No deployments found for project <name>.` written to stderr in table mode.
A project that does not exist is an error, exit `1`. For a result with no rows,
the command reads the project in one more call.

### Scripting examples

```bash
# Every deployed instance of the project, with version
krci project deployments payments-api -o json |
  jq -r '.data.rows[] | select(.deployed) | "\(.deployment)/\(.env): \(.version)"'

# Find degraded environments
krci project deployments payments-api -o json |
  jq -r '.data.rows[] | select(.status=="degraded") | "\(.deployment)/\(.env)"'

# Registered-but-not-deployed pairs (where the project is expected but missing)
krci project deployments payments-api -o json |
  jq -r '.data.rows[] | select(.deployed==false) | "\(.deployment)/\(.env) on \(.cluster)"'

# Count deployed vs registered-only
krci project deployments payments-api -o json |
  jq '.data.rows | group_by(.deployed) | map({deployed: .[0].deployed, count: length})'
```

`<project>` is positional, required, single, and must be a DNS-1123 name
(lowercase alphanumerics + hyphens, no dots, ≤ 253 chars). Invalid input fails with
exit `1` before contacting the Portal.

## `project versions`

Answers "which versions of my project exist, and what is the newest one?" —
the image tags the build pipeline pushed for each branch, read from the
project's `CodebaseImageStream` resources. A version listed here is what a
deployment can pick; a branch that has never been built shows `0`.

```bash
krci project versions payments-api
```

```
BRANCH         VERSIONS   LATEST              CREATED                IMAGE
feature/login  0          -                   -                      registry.example.com/ns/payments-api
main           14         0.1.0-SNAPSHOT.14   2026-09-08T06:12:40Z   registry.example.com/ns/payments-api
release/1.2    3          1.2.0-SNAPSHOT.3    2026-08-21T14:03:11Z   registry.example.com/ns/payments-api
```

Rows are sorted by branch name. `--branch` narrows the output to one git
branch and switches to one row per version, newest first:

```bash
krci project versions payments-api --branch main
```

```
VERSION             CREATED                DIGEST            IMAGE
0.1.0-SNAPSHOT.14   2026-09-08T06:12:40Z   sha256:9f1c02ab   registry.example.com/ns/payments-api
0.1.0-SNAPSHOT.13   2026-09-05T11:47:02Z   sha256:7b2e11cd   registry.example.com/ns/payments-api
```

`--branch` takes the git branch name as it is (slashes included); the
mapping to the operator's branch resource name happens inside the command.
`DIGEST` is shortened like `IMAGE_SHA` elsewhere (`sha256:` + 8 hex chars);
`-o json` carries the full digest, and no `digest` at all when the registry
did not report one.

### JSON envelope

Schema: [json-schemas.md](json-schemas.md#krci-project-versions-project).

```bash
krci project versions payments-api -o json
```

```json
{
  "schemaVersion": "1",
  "data": {
    "project": "payments-api",
    "streams": [
      {
        "branch": "feature/login",
        "image": "registry.example.com/ns/payments-api",
        "versions": []
      },
      {
        "branch": "main",
        "image": "registry.example.com/ns/payments-api",
        "versions": [
          {
            "name": "0.1.0-SNAPSHOT.14",
            "created": "2026-09-08T06:12:40Z",
            "digest": "sha256:9f1c02ab..."
          },
          {
            "name": "0.1.0-SNAPSHOT.13",
            "created": "2026-09-05T11:47:02Z"
          }
        ]
      }
    ]
  }
}
```

`streams[]` is sorted by `branch`; `versions[]` is newest first and always an
array. With `--branch`, `streams[]` holds at most one entry.

Empty result is success: `data.streams: []`, exit `0`, with
`No versions found for project <name>.` written to stderr in table mode.
With `--branch`, the note `No versions found for branch <branch> of project
<name>.` also covers a branch that exists but has never been built. An
unknown project is an error: exit `1` with `project '<name>' not found`, so a
typo is not mistaken for a project that was never built. The project lookup is
reported before any other failed read, so a name of 64 to 253 characters is
`project '<name>' not found` too.

### Scripting examples

```bash
# Newest version of the main branch — the value to deploy
krci project versions payments-api --branch main -o json |
  jq -r '.data.streams[0].versions[0].name'

# Branches that have never produced an image
krci project versions payments-api -o json |
  jq -r '.data.streams[] | select(.versions | length == 0) | .branch'

# Has version 1.2.0-SNAPSHOT.3 been built? (exit 0 when found)
krci project versions payments-api -o json |
  jq -e '[.data.streams[].versions[].name] | index("1.2.0-SNAPSHOT.3")' >/dev/null
```

## `project build`

Start the build pipeline of a project branch — exactly what the Portal's
**Build** button does. The build pipeline, its params, labels, and service
account are resolved from the project and the branch, so you never name the
Tekton pipeline, the `CodebaseBranch`, or the TriggerTemplate.

With `--branch`, `build` sends one call of the KubeRocketCI API. Without it,
krci reads the project first (`krci project get`) and builds its
`defaultBranch`: two calls.

```bash
krci project build my-app
```

```
NAME                      STATUS    PROJECT   CHANGE   AUTHOR   TYPE    STARTED   DURATION
build-my-app-main-zhqvj   Pending   my-app    -        -        build   -         -
```

The columns are the `pipelinerun list` columns. stderr prints the command that
follows the run: `krci pipelinerun get <name> --wait`.

### Flags

| Flag              | Description                                                                                               |
|-------------------|-----------------------------------------------------------------------------------------------------------|
| `--branch`        | Git branch to build (default: the `defaultBranch` of the project); not `.` or `..`                        |
| `--param`         | Pipeline parameter as `key=value` (repeatable; split on first `=`)                                        |
| `--dry-run`       | Render the would-be PipelineRun without creating it (YAML by default; `-o json` wraps it in the envelope) |
| `-o, --output`    | `table` (default), `json`, or `yaml` (only with `--dry-run`, where it is the default)                     |
| `-n, --namespace` | Global flag: namespace of the project (default: `KRCI_NAMESPACE`, else `namespace` in `config.yaml`)      |

There is no `--label`: labels are what this command resolves for you. Use
[`krci pipelinerun start`](pipelinerun.md#pipelinerun-start) when you need
raw control over a run.

### Managed params

These params are derived from the project and its branch and cannot be
overridden — `--param` rejects them before any network call:

`git-source-url`, `git-source-revision`, `targetBranch`, `CODEBASE_NAME`,
`CODEBASEBRANCH_NAME`, `gitfullrepositoryname`, `changeNumber`,
`patchsetNumber`

Everything else is fair game, including `COMMIT_MESSAGE`,
`COMMIT_MESSAGE_PATTERN`, and any pipeline-specific param.

### Examples

```bash
# Build the project's default branch
krci project build my-app

# Build a specific branch
krci project build my-app --branch feat/x

# Override a non-managed param
krci project build my-app --param COMMIT_MESSAGE="rebuild after config change"

# Render the would-be PipelineRun without creating it
krci project build my-app --dry-run -o yaml

# JSON output (for AI agents / scripting)
krci project build my-app -o json

# Wait for the build and read the Git tag it produced
run=$(krci project build my-app -o json | jq -r '.data.name')
krci pipelinerun get "$run" --wait -o json | jq -r '.results[] | select(.name == "VCS_TAG") | .value'
```

`krci pipelinerun get --wait` exits `0` only when the run succeeded; see
[Waiting for a run](pipelinerun.md#waiting-for-a-run---wait).

### JSON output

`build` uses the wrapped envelope; `data` is the PipelineRun object of the
build call of the KubeRocketCI API, with the field names of
`pipelinerun list` ([schema](json-schemas.md#krci-project-build-name)):

```json
{
  "schemaVersion": "1",
  "data": {
    "name": "build-my-app-main-zhqvj",
    "namespace": "krci",
    "project": "my-app",
    "branch": "main",
    "sourceBranch": null,
    "changeNumber": null,
    "changeUrl": null,
    "author": null,
    "type": "build",
    "pipeline": "my-app-build-semver",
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
    "portalUrl": "https://portal.example.com/c/in-cluster/cicd/pipelineruns/krci/build-my-app-main-zhqvj"
  }
}
```

For `--dry-run`, `data` is the rendered PipelineRun manifest instead of the
run. An error prints the
[error envelope](json-schemas.md#error-envelope) instead.

### Dry run

`--dry-run` renders the manifest and creates nothing; it is answered even when
the branch is not ready or a build is already running. The manifest matches the
Portal's "Build with params" editor with three deliberate differences:

- `metadata.generateName: build-<codebaseBranch>-` instead of `metadata.name`,
  so the apiserver assigns the suffix (same as the webhook path and
  `pipelinerun start`); the CodebaseBranch name is cut to 51 characters so
  the final name stays within Kubernetes' 63-character limit;
- `metadata.namespace` is the namespace of the command;
- `spec.params` is sorted alphabetically.

### One build at a time — best effort

A build that is already running for the branch is rejected. Every build run of
the branch is checked, not only the latest one, so an older run that is still
active blocks a new build as well; the Portal's Build button looks only at the
latest run. The check is list-then-create, not a platform guarantee: two
callers firing at the same moment can both get a run. Nothing serializes
builds per branch today, and this command does not claim to.

### Build errors

All failures exit `1` and write the message to stderr after `Error: `. With
`-o json`, a failure reported by the portal also prints the
[error envelope](json-schemas.md#error-envelope) with the same message; a
rejected flag or param is reported on stderr only.

For a reason of the first table, the message is the Portal message, then the
krci hint of the reason after one space. The Portal message names the objects
and the namespace.

| Situation (portal reason)                        | Message (Portal message, then hint)                                                                                           |
|--------------------------------------------------|-------------------------------------------------------------------------------------------------------------------------------|
| Reserved param not in [Managed params](#managed-params): a Portal with a longer list (`managed_param_override`) | `The parameter <param> comes from the Project and the Branch. Remove it from the request. krci pipelinerun start sets any parameter.` |
| Project missing (`project_not_found`)            | `The namespace krci has no Project my-app.`                                                                                   |
| GitLab CI project (`gitlab_ci_not_supported`)    | `The Project my-app uses GitLab CI. This call starts Tekton builds only. Start the build from the Portal.`                     |
| Branch missing (`branch_not_found`)              | `The Project my-app has no Branch feat/x.`                                                                                    |
| Duplicate branches (`branch_ambiguous`)          | `More than one Branch resource of the Project my-app has the Git branch feat/x. A platform administrator removes the duplicate.` |
| No build pipeline (`build_pipeline_not_configured`) | `The Branch feat/x of the Project my-app has no build pipeline. Set the build pipeline of the Branch, then call again.`     |
| Git server missing (`git_server_not_found`)      | `The Git server github of the Project my-app does not exist. A platform administrator adds the Git server.`                    |
| Template missing (`trigger_template_not_found`)  | `The namespace krci has no TriggerTemplate github-build-template. A platform administrator adds the TriggerTemplate.`          |
| Template broken (`build_template_misconfigured`) | `The build TriggerTemplate github-build-template has no resource template. A platform administrator corrects the TriggerTemplate.` |
| Branch not ready (`branch_not_ready`)            | `The Branch feat/x of the Project my-app is not ready. A build can start when the status of the Branch is created. Check: krci project get my-app` |
| Build running (`build_in_progress`)              | `A build of this Branch is in progress: the PipelineRun build-my-app-feat-x-q1w2e in the namespace krci. Start a new build after this PipelineRun ends. Check: krci pipelinerun list --project my-app --status running` |
| Portal could not evaluate state (`list_truncated`) | `The Kubernetes API returned a part of the CodebaseBranch list in the namespace krci. Call again.`                          |

A Portal that sends only the HTTP status phrase as the message gives the krci
text of the reason instead:

| Portal reason                                    | Message                                                                                                                       |
|--------------------------------------------------|-------------------------------------------------------------------------------------------------------------------------------|
| `managed_param_override`                         | `a parameter is set from the project and branch by 'project build'; use 'krci pipelinerun start' for raw overrides`           |
| `project_not_found`                              | `project 'my-app' not found`                                                                                                  |
| `gitlab_ci_not_supported`                        | `project 'my-app' builds via GitLab CI; 'krci project build' does not support it yet, trigger it from the portal`              |
| `branch_not_found`                               | `branch 'feat/x' of project 'my-app' not found`                                                                               |
| `branch_ambiguous`                               | `branch 'feat/x' of project 'my-app' matches more than one CodebaseBranch`                                                     |
| `build_pipeline_not_configured`                  | `branch 'feat/x' of project 'my-app' has no build pipeline configured`                                                        |
| `git_server_not_found`                           | `project 'my-app' references a git server that does not exist`                                                                |
| `trigger_template_not_found`, `build_template_misconfigured` | `no usable build TriggerTemplate for project 'my-app' (platform misconfiguration)`                                |
| `branch_not_ready`                               | `branch 'feat/x' of project 'my-app' is not ready (status must be 'created'); check: krci project get my-app`                  |
| `build_in_progress`                              | `a build is already running for branch 'feat/x' of project 'my-app'; check: krci pipelinerun list --project my-app --status running` |
| `list_truncated`                                 | `portal could not safely evaluate the build state for project 'my-app' (resource list truncated); retry or contact an operator` |

Other answers:

| Situation (portal reason)                        | Message                                                                                                                       |
|--------------------------------------------------|-------------------------------------------------------------------------------------------------------------------------------|
| A [managed param](#managed-params) in `--param`, refused before the call | `parameter 'git-source-url' is set from the project and branch by 'project build'; use 'krci pipelinerun start' for raw overrides` |
| No `--branch`, the project has no default branch | `project 'my-app' has no default branch; pass --branch`                                                                       |
| No `--branch`, the project read answers 404 with no reason | `project 'my-app' not found`                                                                                        |
| A Portal before API contract 3.0.0 (route missing) | `portal has no endpoint for this command (Route POST:/rest/v1/projects/my-app/branches/feat%2Fx/builds not found); upgrade the portal` |
| Not signed in                                    | `authentication required: unauthorized: please run 'krci auth login'`                                                         |
| Branch not found in Git at the last check (`branch_stale`) | The Portal message, which names the project and the Git branch                        |
| No RBAC (`permission_denied`)                    | The Portal message, which names the namespace, the verb and the resource; `permission denied` when the answer has no reason   |
| Any other reason, also one that krci does not know | The Portal message as is; never `project 'my-app' not found`. A 404 whose message is only the status phrase gives `portal answered 404 Not Found with reason <reason>` |

With `--branch` omitted, an error of the project read is the error of
`krci project get`, e.g. `The namespace krci has no Project my-app.`; the krci
text of a branch reason names the default branch krci read.

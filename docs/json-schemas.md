# CLI JSON Output Schemas

`krci` commands with `-o json` print one of two shapes.

**Envelope verbs** wrap the payload:

```json
{ "schemaVersion": "1", "data": <payload> }
```

On error they print the error envelope on stdout:

```json
{ "schemaVersion": "1", "error": { "message": "<human-readable>" } }
```

The error envelope is printed for an error met after the flags and arguments
are validated: no portal configured, no valid session, a Portal error.

**Bare verbs** print the payload itself. `branch create` is the one bare verb
that prints the [error envelope](#error-envelope) on error under `-o json`, as
the envelope verbs do. The other bare verbs never print an error envelope; on
error stdout is empty, except `pipelinerun get --wait` for a run that did not
succeed, which prints the run and then exits `1`, and `pipelinerun stop` with
a run that failed to stop, which prints the answer and then exits `1`. The bare
verbs are
[`pipelinerun list`](#krci-pipelinerun-list),
[`pipelinerun get`](#krci-pipelinerun-get-name),
[`pipelinerun logs`](#krci-pipelinerun-logs-name),
[`pipelinerun stop`](#krci-pipelinerun-stop-name),
[`project list`](#krci-project-list),
[`project get`](#krci-project-get-name),
[`branch list`](#krci-branch-list-project),
[`branch get`](#krci-branch-get-project-branch),
[`branch find`](#krci-branch-find-git-branch),
[`branch create`](#krci-branch-create-project-name),
[`deployment list`](#krci-deployment-list),
[`deployment get`](#krci-deployment-get-name),
[`env list`](#krci-env-list-deployment), and
[`env get`](#krci-env-get-deployment-env). Moving them to the envelope is a
breaking change.

Table output is for people. Cluster-supplied text stays on one row, and a
control character or escape sequence in it is shown in caret notation (`^[`
for ESC). Pipeline-run log text keeps its lines: on a terminal, its SGR
colour and http(s) link sequences pass, and every other control character and
escape sequence is dropped.
JSON keeps the values and writes DEL and the C1 characters U+0080–U+009F as
`\u` escapes.

Every error exits `1` and writes `Error: <message>` to stderr. A rejected flag
or argument is reported on stderr only. Each verb's cases, exit codes, and
error text are listed in
[json-contract-inventory.md](json-contract-inventory.md).

An interrupted command (SIGINT or SIGTERM) cancels in-flight work and dies by
that signal (shell status 130 for SIGINT, 143 for SIGTERM). As PID 1 it exits
with that status; on Windows it exits `130`. No `Error:` line is written. Under
`-o json` the error envelope is omitted when the error reports the
cancellation.

`schemaVersion` is a fixed string: `"1"` for every envelope verb. Before 1.0,
a payload can change in a breaking way and keep `"1"`.

## `krci sonar list`

```json
{
  "schemaVersion": "1",
  "data": {
    "projects": [
      {
        "key": "payments-api",
        "name": "payments-api",
        "qualityGateStatus": "OK"
      }
    ],
    "paging": { "pageIndex": 1, "pageSize": 50, "total": 1 }
  }
}
```

`visibility`, `lastAnalysisDate`, and `revision` are **optional** — SonarQube's `/api/components/search` (the upstream used by the non-admin flow) does not return them, so they are typically absent from the `list` response. `qualityGateStatus` is omitted for a project without a gate result. Use `krci sonar get <project> -o json` for full per-project metadata.

## `krci sonar get <project>`

Measures are keyed by Sonar-native metric names. **All measure values are
JSON strings, not numbers** — this mirrors SonarQube's own Web API. A string
contract is preferred because the measures map holds a mix of numeric values
(`"0"`, `"83.6"`) and enum strings (`alert_status: "OK"`, ratings `"1.0"`..`"5.0"`).
Scripts that need numeric comparison should coerce explicitly, e.g.
`jq '(.data.measures.coverage | tonumber) >= 80'`. Ratings are translated to
letter grades `A..E` by the CLI table renderer only; `-o json` preserves the
raw numeric string.

```json
{
  "schemaVersion": "1",
  "data": {
    "key": "payments-api",
    "name": "payments-api",
    "visibility": "private",
    "lastAnalysisDate": "2026-04-18T09:12:44+0000",
    "revision": "a1b2c3d",
    "qualityGateStatus": "OK",
    "measures": {
      "alert_status": "OK",
      "bugs": "2",
      "reliability_rating": "1.0",
      "vulnerabilities": "0",
      "security_rating": "1.0",
      "security_hotspots": "3",
      "security_hotspots_reviewed": "100.0",
      "security_review_rating": "1.0",
      "code_smells": "147",
      "sqale_rating": "1.0",
      "coverage": "84.2",
      "duplicated_lines_density": "1.8",
      "ncloc": "12304"
    }
  }
}
```

`visibility`, `lastAnalysisDate`, `revision`, and `qualityGateStatus` are always
present, `""` when SonarQube reports none. Dates keep SonarQube's offset format
(`+0000`), not RFC3339 `Z`.

## `krci sonar gate <project>`

```json
{
  "schemaVersion": "1",
  "data": {
    "projectStatus": {
      "status": "ERROR",
      "conditions": [
        {
          "metricKey": "new_coverage",
          "comparator": "LT",
          "errorThreshold": "80.0",
          "actualValue": "61.4",
          "status": "ERROR"
        }
      ]
    }
  }
}
```

`status` is always one of `OK | WARN | ERROR | NONE`.
`NONE` indicates the project is Sonar-bound but has never been analyzed;
`conditions` is `[]` in that case (never omitted); exit code is still `0`.
`comparator`, `errorThreshold`, and `actualValue` are omitted when SonarQube
reports none.

**JSON-to-table field-name mapping.** The table headers are intentionally
short while the JSON keys follow SonarQube's native names:

| Table column | JSON key         |
| ------------ | ---------------- |
| METRIC       | `metricKey`      |
| OPERATOR     | `comparator`     |
| THRESHOLD    | `errorThreshold` |
| ACTUAL       | `actualValue`    |
| STATUS       | `status`         |

## `krci sonar issues <project>`

Pagination is only carried on the structured `paging` object — the flat
`total`/`p`/`ps` fields from SonarQube's raw response are intentionally hidden.

```json
{
  "schemaVersion": "1",
  "data": {
    "paging": { "pageIndex": 1, "pageSize": 25, "total": 87 },
    "issues": [
      {
        "key": "AX8t9-abcdef-9K1PzA01",
        "rule": "java:S4426",
        "severity": "BLOCKER",
        "type": "VULNERABILITY",
        "status": "OPEN",
        "component": "payments-api:src/main/Payments.java",
        "project": "payments-api",
        "line": 142,
        "message": "Use a stronger algorithm — SHA-1 is cryptographically broken.",
        "effort": "10min",
        "debt": "10min",
        "creationDate": "2026-04-12T08:44:10+0000",
        "updateDate": "2026-04-12T08:44:10+0000",
        "tags": ["cwe"]
      }
    ]
  }
}
```

`line`, `effort`, `debt`, `updateDate`, and `tags` are omitted when SonarQube
reports none. `author` is omitted: the Portal does not pass it through.

No matching issue is success: `issues: []`, `total: 0`, exit `0`. A project,
`--branch` or `--pr` that SonarQube does not know is an error, exit `1`, with
the error envelope: `project <project> not found: resource not found`.

Enum values:

- `severity`: `BLOCKER | CRITICAL | MAJOR | MINOR | INFO`
- `type`: `BUG | VULNERABILITY | CODE_SMELL`
- `status`: `OPEN | CONFIRMED | REOPENED | RESOLVED | CLOSED`

## `krci sca list`

```json
{
  "schemaVersion": "1",
  "data": {
    "items": [
      {
        "uuid": "550e8400-e29b-41d4-a716-446655440000",
        "name": "payments-api",
        "version": "main",
        "classifier": "APPLICATION",
        "active": true,
        "isLatest": true,
        "lastBomImport": 1713456000000,
        "lastBomImportFormat": "CycloneDX 1.4",
        "lastVulnerabilityAnalysis": 1713459600000,
        "metrics": {
          "critical": 1,
          "high": 3,
          "medium": 8,
          "low": 2,
          "unassigned": 0,
          "vulnerabilities": 14
        }
      }
    ],
    "totalCount": 42
  }
}
```

`lastBomImport` and `lastVulnerabilityAnalysis` are Unix milliseconds timestamps. `metrics` is optional — the upstream
payload omits it for projects that have never had a BOM uploaded; downstream consumers
should guard on `.data.items[].metrics != null` before indexing counts. `metrics` also
carries `components` and `vulnerableComponents` when non-zero.

Omitted when empty, zero, or false: `classifier`, `active`, `isLatest`,
`lastBomImport`, `lastBomImportFormat`, `lastVulnerabilityAnalysis`, `riskScore`.
`riskScore` is currently always omitted: the Portal does not map
Dependency-Track's `lastInheritedRiskScore`.

## `krci sca get <codebase>`

```json
{
  "schemaVersion": "1",
  "data": {
    "status": "OK",
    "project": {
      "uuid": "550e8400-e29b-41d4-a716-446655440000",
      "name": "payments-api",
      "version": "main",
      "classifier": "APPLICATION",
      "active": true,
      "isLatest": true,
      "lastBomImport": 1713456000000,
      "lastBomImportFormat": "CycloneDX 1.4",
      "lastVulnerabilityAnalysis": 1713459600000,
      "metrics": {
        "critical": 1,
        "high": 3,
        "medium": 8,
        "low": 2,
        "unassigned": 0,
        "vulnerabilities": 14
      }
    },
    "metrics": {
      "critical": 1,
      "high": 3,
      "medium": 8,
      "low": 2,
      "unassigned": 0,
      "vulnerabilities": 14,
      "components": 120,
      "vulnerableComponents": 12
    }
  }
}
```

`project` has the fields of an [`sca list`](#krci-sca-list) item, `metrics`
included; the top-level `metrics` adds `components` and `vulnerableComponents`.

`status` is `"OK"`. When Dependency-Track has no project for the resolved
`(name, branch)` pair, `get`, `components`, and `findings` exit `1` with the
[error envelope](#error-envelope):

```json
{ "schemaVersion": "1", "error": { "message": "project payments-api not found — use 'krci sca list --search=payments-api' to find projects known to Dep-Track" } }
```

With `--branch` the message is `project <codebase> not found`.

## `krci sca components <codebase>`

```json
{
  "schemaVersion": "1",
  "data": {
    "status": "OK",
    "items": [
      {
        "uuid": "5c0e...",
        "name": "log4j-core",
        "version": "2.11.2",
        "group": "org.apache.logging.log4j",
        "license": "Apache-2.0",
        "metrics": {
          "critical": 1,
          "high": 0,
          "medium": 0,
          "low": 0,
          "unassigned": 0,
          "vulnerabilities": 1
        }
      }
    ],
    "totalCount": 120,
    "truncated": false
  }
}
```

`status` is `"OK"`; a codebase and branch unknown to Dependency-Track is an error, as for
[`sca get`](#krci-sca-get-codebase). `truncated` is always present.
`latestVersion`, `outdated`, `group`, `license`, `isInternal`, and `riskScore` are
omitted when empty, zero, or false; `latestVersion`, `outdated`, and `riskScore` are
currently always omitted because the Portal does not map them. `outdated` is a
server-side flag from Dep-Track — no client-side semver comparison is performed. When `--severity=<min>` is passed,
the CLI additionally filters client-side to rows whose metrics contain at least
one finding of severity `>= min` (inclusive).

## `krci sca findings <codebase>`

```json
{
  "schemaVersion": "1",
  "data": {
    "status": "OK",
    "items": [
      {
        "component": {
          "uuid": "c1",
          "name": "log4j-core",
          "version": "2.11.2"
        },
        "vulnerability": {
          "vulnId": "CVE-2021-44228",
          "source": "NVD",
          "severity": "CRITICAL",
          "cvssV3BaseScore": 10.0
        },
        "analysis": { "state": "NOT_SET", "isSuppressed": false },
        "attribution": {
          "analyzerIdentity": "OSSINDEX_ANALYZER",
          "attributedOn": 1713456000000
        }
      }
    ],
    "truncated": false
  }
}
```

`component.version`, `component.group`, `vulnerability.cvssV3BaseScore`, and
`vulnerability.cvssV2BaseScore` are omitted when empty or zero.
`analysis.state` is `""` for an unaudited finding. `attribution` is `{}` when
Dependency-Track reports no attribution.

Results are sorted by `vulnerability.severity` descending (CRITICAL first), then
`component.name` ascending, then `vulnerability.vulnId` ascending. Default
excludes suppressed findings; `--include-suppressed` opts in.

The Portal caps the response at 1000 rows per request. When the upstream returned
more, the CLI sets `truncated=true` and prints a footer hint in table output;
scripts should branch on `.data.truncated` rather than counting rows.

Severity enum: `CRITICAL | HIGH | MEDIUM | LOW | INFO | UNASSIGNED`.

## `krci env list <deployment>`

Bare object, no envelope: the answer of the list call of the KubeRocketCI API
(`GET /rest/v1/deployments/{deployment}/environments`) unchanged, unknown
fields included.

```json
{
  "items": [
    {
      "name": "dev",
      "deployment": "my-pipeline",
      "order": 0,
      "cluster": "in-cluster",
      "namespace": "my-pipeline-dev",
      "triggerType": "Auto",
      "deployPipeline": "deploy",
      "cleanPipeline": "clean",
      "qualityGates": [
        {
          "type": "manual",
          "name": "dev-approval",
          "autotestProject": null,
          "autotestBranch": null
        }
      ],
      "status": "created",
      "message": null,
      "available": true,
      "portalUrl": "https://portal.example.com/c/in-cluster/cdpipelines/ns/my-pipeline/stages/dev"
    }
  ],
  "nextCursor": null
}
```

Each item of `items` is the [Environment object](#environment-object).

Rules:

- `items` is in the order of the environments in the deployment.
- An empty `items` exits `0`; the table view prints `No environments found`.
- `nextCursor` is `null` on the last page; pass it to `--cursor` for the next
  page. A page holds at most `--limit` items, 50 by default.
- `--limit` is sent as given; a value out of 1 to 100 is an error of the API,
  exit `1`.
- Errors are reported on stderr only, with the message of the API, e.g.
  `The namespace ns has no Deployment my-pipeline.` A 404 with no reason:
  `deployment "<deployment>" not found`.

## `krci env get <deployment> <env>`

Bare object, no envelope: the answer of the read call of the KubeRocketCI API
(`GET /rest/v1/deployments/{deployment}/environments/{environment}`) unchanged,
the [Environment object](#environment-object) with unknown fields included.

```json
{
  "name": "qa",
  "deployment": "my-pipeline",
  "order": 1,
  "cluster": "in-cluster",
  "namespace": "my-pipeline-qa",
  "triggerType": "Manual",
  "deployPipeline": "deploy",
  "cleanPipeline": "clean",
  "qualityGates": [
    {
      "type": "autotests",
      "name": "smoke",
      "autotestProject": "my-autotests",
      "autotestBranch": "main"
    }
  ],
  "status": "created",
  "message": null,
  "available": true,
  "portalUrl": "https://portal.example.com/c/in-cluster/cdpipelines/ns/my-pipeline/stages/qa"
}
```

### Environment object

Every field is always present; a field the environment does not have is `null`.

| Field | Value |
|---|---|
| `name` | The environment name in the deployment, the `<env>` argument |
| `deployment` | The deployment name |
| `order` | The place of the environment in the deployment |
| `cluster` | The target cluster of the deploy; `in-cluster` is the cluster of the platform |
| `namespace` | The target namespace of the deploy, not the namespace of the deployment |
| `triggerType` | `Auto`, `Manual` or `Auto-stable` |
| `deployPipeline`, `cleanPipeline` | The Pipeline of a deploy run and of a clean run; `null` when the environment has none or the Pipeline cannot be determined |
| `qualityGates` | Array, `[]` when none; each gate has `type` (`manual` or `autotests`), `name`, and `autotestProject` and `autotestBranch` (`null` for a gate with no autotests) |
| `status` | The status that the platform reports, e.g. `created`, `in_progress`, `failed` |
| `message` | The detailed message of the status |
| `available` | `false` until the platform has set up the environment |
| `portalUrl` | Link to the environment in the Portal |

Rules:

- The deployed state of the projects of an environment is in
  [`env projects`](#krci-env-projects-deployment-env).
- Errors are reported on stderr only, with the message of the API, e.g.
  `The Deployment my-pipeline has no Environment prod.` A 404 with no reason:
  `environment "<env>" not found in deployment "<deployment>"`. A deployment
  or environment name over 63 characters fails before any Portal call:
  `<env> is not a valid environment name: use at most 63 characters`.

## `krci env projects <deployment> <env>`

Envelope verb. `data.projects` holds the rows of the deployed state of the
environment: one call of the KubeRocketCI API
(`GET /rest/v1/deployments/{deployment}/environments/{environment}/projects`),
one row for each project of the deployment, in the order of the API.

```json
{
  "schemaVersion": "1",
  "data": {
    "projects": [
      {
        "project": "foo",
        "deployed": true,
        "deployedVersion": "1.2.0",
        "health": "Degraded",
        "sync": "OutOfSync",
        "customValues": false,
        "imageDigest": "sha256:abc12345...",
        "versionSource": { "branch": "main" },
        "latestVersion": "1.3.0",
        "stableVersion": "1.2.0",
        "operation": {
          "phase": "Error",
          "message": "ComparisonError: Failed to load target state",
          "startedAt": "2026-04-25T08:03:00Z",
          "finishedAt": "2026-04-25T08:03:12Z"
        },
        "conditions": [
          {
            "type": "ComparisonError",
            "message": "Failed to load target state: unable to resolve 'build/1.2.0' to a commit SHA",
            "lastTransitionTime": "2026-04-25T08:03:12Z"
          }
        ],
        "ingressUrls": ["https://foo.prod.example.com"],
        "argocdUrl": "/applications/my-pipeline-prod-foo",
        "deployedAt": "2026-04-25T08:03:12Z"
      },
      {
        "project": "bar",
        "deployed": false,
        "deployedVersion": null,
        "health": null,
        "sync": null,
        "customValues": false,
        "imageDigest": null,
        "versionSource": { "environment": "qa" },
        "latestVersion": "2.0.1",
        "stableVersion": null,
        "operation": null,
        "conditions": [],
        "ingressUrls": [],
        "argocdUrl": null,
        "deployedAt": null
      }
    ]
  }
}
```

Every row has every field. Field rules:

| Field | Value |
|---|---|
| `project` | The name of the project |
| `deployed` | `false` when the project has no Argo CD application, or the application names no version |
| `deployedVersion` | The Version that Argo CD is told to run; `null` when `deployed` is `false` |
| `health` | `status.health.status` of the application, as Argo CD reports it: `Healthy`, `Progressing`, `Degraded`, `Suspended`, `Missing`, `Unknown`; `null` with no application |
| `sync` | `status.sync.status` of the application, as Argo CD reports it: `Synced`, `OutOfSync`, `Unknown`; `null` with no application |
| `customValues` | `true` when the application has more than one source |
| `imageDigest` | The full `sha256:...` digest in `status.summary.images` for the image of the project; `null` when Argo CD reports none |
| `versionSource` | Where the environment takes the Versions of the project, with exactly one field: `branch` (the Git branch name of the Branch that the project is built from) or `environment` (the previous environment, whose Stable versions the project takes); `null` when the source cannot be determined |
| `latestVersion` | The newest Version of the Version source; `null` when the source has none |
| `stableVersion` | The newest Version that this environment promoted; `null` when it promoted none |
| `operation` | The last Argo CD operation: `phase` (`Running`, `Succeeded`, `Failed`, `Error`, `Terminating`), `message`, `startedAt` and `finishedAt` (`null` while it runs), each `null` when absent; `null` when Argo CD ran none |
| `conditions` | The Argo CD conditions: `type`, `message`, `lastTransitionTime` (`null` when Argo CD omits it); always an array, `[]` when none |
| `ingressUrls` | The external URLs that Argo CD reports, in full; always an array, `[]` when none. No URL of an HTTPRoute that a Gateway serves |
| `argocdUrl` | The link to the Argo CD page of the application; `null` with no application, no Argo CD QuickLink, or a QuickLink with no usable URL |
| `deployedAt` | The finish time of the last Argo CD operation; `null` when there is none |

- The row is the row of the API, a field that the API adds included.
- A never-deployed project has `deployed: false` and `deployedVersion: null`.
- The fields `name`, `status`, `version`, `imageTag` and `valuesOverride` of
  earlier releases are not in the rows; see [upgrading.md](upgrading.md).
- The table has the columns `PROJECT`, `DEPLOYED_VERSION`, `HEALTH`, `SYNC`,
  `LATEST` and `STABLE`, and a `Conditions` block for the conditions and for
  an operation that did not succeed.

Errors (exit 1, the error envelope under `-o json`): the message is the one of
the API, e.g. `The Deployment my-pipeline has no Environment prod.`; a 404
with no reason reads `environment "<env>" not found in deployment
"<deployment>"`. A deployment or environment name over 63 characters fails
before any Portal call, with no JSON envelope:
`<deployment> is not a valid deployment name: use at most 63 characters`.

## `krci env deploy <deployment> <env>`

Envelope verb. One call of the deploy route of the KubeRocketCI API,
`POST /rest/v1/deployments/{deployment}/environments/{environment}/deploys`
(since API contract 4.10.0). The body is `namespace` (the namespace of the
command), `versions` and `dryRun` (only with `--dry-run`). `versions` has one
item for each `--version`, in the order of the flags: `project`, `version` and
`customValues` only for a Project that `--custom-values` names. `data` is the
`pipelineRun` object of the answer, the run the Portal created: the
[PipelineRun object](#pipelinerun-object) of `pipelinerun list`, with `type`
`deploy`, `deployment`, `environment` and `versions` set.

### Success envelope

```json
{
  "schemaVersion": "1",
  "data": {
    "name": "deploy-my-pipeline-dev-x7k2",
    "namespace": "ns",
    "project": null,
    "branch": null,
    "sourceBranch": null,
    "changeNumber": null,
    "changeUrl": null,
    "author": null,
    "type": "deploy",
    "pipeline": "deploy",
    "deployment": "my-pipeline",
    "environment": "dev",
    "status": "Pending",
    "message": null,
    "startTime": null,
    "completionTime": null,
    "commitSha": null,
    "gitTag": null,
    "rerunOf": null,
    "autoDeploy": false,
    "versions": [
      { "project": "my-app", "version": "main-20260102-100000", "customValues": false },
      { "project": "my-web", "version": "2.0.1", "customValues": false }
    ],
    "origin": "live",
    "portalUrl": "https://portal.example.com/c/in-cluster/cicd/pipelineruns/ns/deploy-my-pipeline-dev-x7k2"
  }
}
```

`versions` holds the Versions of the request; `customValues` is the value that
the Portal resolved for a Project that no `--custom-values` names. Follow the
run with `krci pipelinerun get <name> --wait`.

### Dry-run envelope (-o json)

`data` carries the manifest of the new run as a parsed JSON object, as for
[`pipelinerun start`](#krci-pipelinerun-start). Default and `-o yaml` modes
emit the same manifest as YAML. A dry run creates no run.

### Error envelope

An error after the flags and the arguments are validated prints the envelope
with the message only; `reason` and `requestId` are not printed.

```json
{
  "schemaVersion": "1",
  "error": { "message": "A Deploy run or a Clean run of this Environment is in progress: the PipelineRun deploy-my-pipeline-dev-q9r8 in the namespace ns. Call again after this PipelineRun ends." }
}
```

### Common messages

All errors exit `1`. Every reason, also one that krci does not know, gives the
Portal message as is. A Portal that sends only the HTTP status phrase as the
message gives a krci text built from `<deployment>` and `<env>`. The tables of
reasons and texts: [env.md](env.md#deploy-errors).

| Condition                                   | Message                                                                                       |
| ------------------------------------------- | --------------------------------------------------------------------------------------------- |
| Any reason (`permission_denied`, `deployment_not_found`, `environment_not_found`, `version_not_found`, `deploy_in_progress`, `deploy_template_not_found`, `deploy_template_misconfigured`, `project_version_missing`, `project_not_in_deployment`, `invalid_input`, a reason krci does not know) | The Portal message as is |
| 404 with no reason                          | `environment '<env>' not found in deployment '<deployment>'`                                  |
| A Portal before API contract 4.10.0 (route missing) | `portal has no endpoint for this command (Route POST:/rest/v1/deployments/<deployment>/environments/<env>/deploys not found); upgrade the portal` |
| No `--version`                              | `--version is required: give one --version <project>=<version> for each Project of the deployment` |
| `--version` without `=`                     | `--version "<value>" must be <project>=<version>`                                             |
| `--version` with an empty or invalid project, an empty or invalid version | `--version project must be a valid DNS-1123 name: <rule>`; `--version "<value>": the version must not be empty`; `--version "<value>": the version "<version>" is not valid: <rule>`; `--version "<value>": the version must be at most 128 characters` |
| A project in two `--version`                | `--version names the project <project> twice`                                                 |
| More than 500 `--version`                   | `at most 500 --version flags are allowed, got <n>`                                            |
| `--custom-values` without `=`               | `--custom-values "<value>" must be <project>=true or <project>=false`                         |
| `--custom-values` with a value that is not `true` or `false` | `--custom-values "<value>": the value must be true or false`                 |
| A project in two `--custom-values`          | `--custom-values names the project <project> twice`                                           |
| `--custom-values` for a project with no `--version` | `--custom-values names the project <project>, which has no --version`                 |
| `--dry-run` with `-o table`                 | `--dry-run cannot use -o table (use -o json or -o yaml)`                                      |
| `-o yaml` without `--dry-run`               | `-o yaml requires --dry-run`                                                                  |
| Unknown `-o`                                | `unknown output format: <format> (use 'json', 'yaml', or 'table')`                            |

Rejected flags and arguments (`--version` and `--custom-values` errors, `-o`
errors, a name that is not valid) are reported on stderr only; no envelope, and
no request is sent.

## `krci env pods <deployment> <env>`

```json
{
  "schemaVersion": "1",
  "data": {
    "deployment": "my-pipeline",
    "env": "dev",
    "cluster": "in-cluster",
    "namespace": "my-pipeline-dev",
    "pods": [
      {
        "name": "bar-7b9c8d7f6c-fghij",
        "project": "bar",
        "status": "Pending",
        "phase": "Pending",
        "readyContainers": 0,
        "totalContainers": 1,
        "restarts": 0,
        "lastRestartAt": null,
        "createdAt": "2026-04-25T08:00:00Z",
        "node": null,
        "owner": { "kind": "ReplicaSet", "name": "bar-7b9c8d7f6c" },
        "reason": null,
        "message": null,
        "conditions": [
          {
            "type": "PodScheduled",
            "status": "False",
            "reason": "Unschedulable",
            "message": "0/3 nodes are available: 3 Insufficient memory.",
            "lastTransitionTime": "2026-04-25T08:00:00Z"
          }
        ],
        "containers": []
      },
      {
        "name": "foo-6c9f7d9b8-x2x9k",
        "project": "foo",
        "status": "CrashLoopBackOff",
        "phase": "Running",
        "readyContainers": 0,
        "totalContainers": 1,
        "restarts": 7,
        "lastRestartAt": "2026-04-25T08:10:02Z",
        "createdAt": "2026-04-25T07:40:11Z",
        "node": "node-1",
        "owner": { "kind": "ReplicaSet", "name": "foo-6c9f7d9b8" },
        "reason": null,
        "message": null,
        "conditions": [
          {
            "type": "Ready",
            "status": "False",
            "reason": "ContainersNotReady",
            "message": "containers with unready status: [foo]",
            "lastTransitionTime": "2026-04-25T07:41:00Z"
          }
        ],
        "containers": [
          {
            "name": "foo",
            "init": false,
            "sidecar": false,
            "image": "registry.example.com/ns/foo:1.2.0",
            "imageID": "registry.example.com/ns/foo@sha256:abc12345...",
            "imageDigest": "sha256:abc12345...",
            "ready": false,
            "restarts": 7,
            "state": "waiting",
            "reason": "CrashLoopBackOff",
            "message": "back-off 5m0s restarting failed container=foo",
            "exitCode": null,
            "startedAt": null,
            "finishedAt": null,
            "lastTermination": {
              "reason": "Error",
              "message": null,
              "exitCode": 1,
              "startedAt": "2026-04-25T08:09:58Z",
              "finishedAt": "2026-04-25T08:10:02Z"
            }
          }
        ]
      }
    ]
  }
}
```

Rules:

- `pods[]` is every pod in the namespace of the environment, sorted by
  `name`. An empty namespace is success: `data.pods: []`, exit 0, with
  `No pods found in namespace <namespace>.` written to stderr in table mode.
- `status`, `readyContainers`, `totalContainers` and `restarts` are the
  `STATUS`, `READY` and `RESTARTS` values of `kubectl get pods`. `phase` is
  the Kubernetes pod phase. `lastRestartAt` is the time of the newest restart
  `restarts` counts, `null` without one.
- `project` is the project of the deployment whose name the pod carries in
  its `app.kubernetes.io/instance` label, `null` for any other pod.
- `node` is `null` until the pod is scheduled, `owner` is `null` for a pod
  without owners, `reason` and `message` are `null` unless the pod sets its
  own `status.reason` and `status.message`.
- `conditions[]` is always an array and carries only a condition that is
  not `True`, or a `DisruptionTarget` that is; `reason`, `message` and
  `lastTransitionTime` are `null` when absent.
- `containers[]` is always an array, init containers first, `[]` for a pod
  that reports no container yet. `sidecar` is `true` for an init container
  with `restartPolicy: Always`, `false` otherwise. `image` is the image the
  pod asks for. `imageID` is the `imageID` the container runtime reports,
  `null` until the image is present. `imageDigest` is the full `sha256:...`
  registry digest in it, `null` when it names none: a bare `sha256:...`
  `imageID` is the image's local ID, not a registry digest. `state` is one of
  `waiting`, `running`, `terminated`; `reason`, `message`, `exitCode`,
  `startedAt` and `finishedAt` are `null` when the state does not carry
  them. `lastTermination` is `null` for a container that has not been
  restarted.

Errors (exit 1, the error envelope under `-o json`):

| Condition                                  | Message                                                                                                                                  |
| ------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------- |
| Unknown deployment                         | `deployment "<deployment>" not found`                                                                                                    |
| Unknown environment                        | `environment "<env>" not found in deployment "<deployment>"`                                                                             |
| Environment on another cluster             | `environment "<env>" of deployment "<deployment>" runs on cluster "<cluster>"; the Portal reads pods and events only on its own cluster` |
| The Stage names no namespace               | `environment "<env>" of deployment "<deployment>" has no namespace`                                                                      |
| No right to list pods in the namespace     | `listing pods in namespace "<namespace>": permission denied`                                                                             |

When several reads fail, the first of these is reported: the CDPipeline get, the
Stage list, a missing environment.

## `krci env events <deployment> <env>`

```json
{
  "schemaVersion": "1",
  "data": {
    "deployment": "my-pipeline",
    "env": "dev",
    "cluster": "in-cluster",
    "namespace": "my-pipeline-dev",
    "events": [
      {
        "type": "Warning",
        "reason": "BackOff",
        "message": "Back-off restarting failed container foo in pod foo-6c9f7d9b8-x2x9k",
        "involvedObject": { "kind": "Pod", "name": "foo-6c9f7d9b8-x2x9k" },
        "count": 42,
        "firstSeen": "2026-04-25T07:41:00Z",
        "lastSeen": "2026-04-25T08:10:02Z",
        "source": "kubelet"
      }
    ]
  }
}
```

Rules:

- `events[]` is the Kubernetes events in the namespace of the environment,
  newest first by `lastSeen`; with `--pod` only the events about that pod,
  with `--warnings` only the events of type `Warning`. No event is success:
  `data.events: []`, exit 0, with `No events found in namespace <namespace>.`
  written to stderr in table mode.
- `count`, `firstSeen` and `lastSeen` are the values `kubectl get events`
  derives; `source` is `null` when the event names no component.
- Kubernetes keeps an event for a limited time, one hour by default.
- The errors are those of `krci env pods`; the permission error names the
  events: `listing events in namespace "<namespace>": permission denied`.

## `krci project list`

Bare object, no envelope: the answer of the list call of the KubeRocketCI API
(`GET /rest/v1/projects`) unchanged, unknown fields included.

```json
{
  "items": [
    {
      "name": "my-app",
      "namespace": "ns",
      "type": "application",
      "language": "go",
      "buildTool": "go",
      "framework": "gin",
      "gitServer": "gitlab",
      "gitUrl": "https://git.example.com/my-org/my-app",
      "defaultBranch": "main",
      "ciTool": "tekton",
      "versioningType": "semver",
      "status": "created",
      "message": null,
      "available": true,
      "portalUrl": "https://portal.example.com/c/in-cluster/projects/ns/my-app"
    },
    {
      "name": "my-lib",
      "namespace": "ns",
      "type": "library",
      "language": "python",
      "buildTool": "python",
      "framework": null,
      "gitServer": "gitlab",
      "gitUrl": null,
      "defaultBranch": "master",
      "ciTool": "tekton",
      "versioningType": "default",
      "status": "failed",
      "message": "Failed to push the template to the Git repository: authentication failed",
      "available": false,
      "portalUrl": "https://portal.example.com/c/in-cluster/projects/ns/my-lib"
    }
  ],
  "nextCursor": null
}
```

### Project object

Each item of `items`, and the output of
[`project get`](#krci-project-get-name). Every field is always present; a
field the Project does not have is `null`.

| Field | Value |
|---|---|
| `name`, `namespace` | The Project reference |
| `type` | `application`, `autotest`, `library`, `infrastructure` or `system`: the value `--type` takes |
| `language`, `buildTool`, `framework` | Build settings of the Project |
| `gitServer` | Name of the Git server that holds the repository |
| `gitUrl` | Web address of the repository; `null` until the platform sets it |
| `defaultBranch` | Git branch name of the default Branch |
| `ciTool` | `tekton` or `gitlab`; `project build` starts a build only for `tekton` |
| `versioningType` | Versioning type, for example `default` or `semver` |
| `status` | Status that the platform reports, for example `created`, `in_progress`, `failed` |
| `message` | Detailed message of the status |
| `available` | `false` until the platform has set up the Project |
| `portalUrl` | Link to the Project in the Portal |

Rules:

- `items` is sorted by name. An empty `items` exits `0`.
- `nextCursor` is `null` on the last page; pass it to `--cursor`, with the
  same filters, for the next page. A page holds at most `--limit` items, 50 by
  default.
- `--type` selects one Project type; `--search` selects the Projects whose
  name holds the value, any case.
- `--type`, `--search`, `--limit` and `--cursor` are sent as given; the API
  checks them. A value out of range is an error, exit `1`, with the message of
  the API, e.g. ``The input is not valid. `limit` must be 100 or less.``
- `-o` is checked before the call. An empty flag value is rejected before the
  call too, exit `1`: `--<flag> requires a non-empty value`.
- Errors are reported on stderr only, with the message of the API, e.g. `The
  Caller has no permission to list Projects in the namespace ns. ...`, or
  `authentication required: unauthorized: please run 'krci auth login'`.

## `krci project get <name>`

Bare object, no envelope: the answer of the read call of the KubeRocketCI API
(`GET /rest/v1/projects/{project}`) unchanged, the
[Project object](#project-object) with unknown fields included.

```json
{
  "name": "my-app",
  "namespace": "ns",
  "type": "application",
  "language": "go",
  "buildTool": "go",
  "framework": "gin",
  "gitServer": "gitlab",
  "gitUrl": "https://git.example.com/my-org/my-app",
  "defaultBranch": "main",
  "ciTool": "tekton",
  "versioningType": "semver",
  "status": "created",
  "message": null,
  "available": true,
  "portalUrl": "https://portal.example.com/c/in-cluster/projects/ns/my-app"
}
```

Rules:

- `-o` is checked before the call. A name that is not lowercase letters,
  digits and `-` (no dots, at most 253 characters) is rejected before the
  call, exit `1`: `<name> must be a valid DNS-1123 name: …`.
- Errors are reported on stderr only, with the message of the API, e.g. `The
  namespace ns has no Project my-app.` A 404 with no message of the API gives
  `project "<name>" not found`.

## `krci project build <name>`

Envelope verb. `data` is the `pipelineRun` object of the build call of the
KubeRocketCI API, the run the Portal created: the
[PipelineRun object](#pipelinerun-object) of `pipelinerun list`.

```json
{
  "schemaVersion": "1",
  "data": {
    "name": "build-my-app-main-x9k2p",
    "namespace": "ns",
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
    "portalUrl": "https://portal.example.com/c/in-cluster/cicd/pipelineruns/ns/build-my-app-main-x9k2p"
  }
}
```

Rules:

- A new run is usually `Pending` with a null `startTime`. `changeNumber` and
  `commitSha` are null for a build that the Portal starts.
- Follow the run with `krci pipelinerun get <name> --wait`; its `results`
  carry the Git tag (`VCS_TAG`).
- With `--dry-run`, `data` is the rendered `PipelineRun`, as for
  `pipelinerun start`.
- Without `--branch`, krci reads the project first
  (`GET /rest/v1/projects/{project}`) and builds its `defaultBranch`.
- Errors print the error envelope; the messages are listed in
  [project.md](project.md#build-errors). Rejected flags (`-o`, `--param`, `--branch`)
  are reported on stderr only.

## `krci project deployments <project>`

```json
{
  "schemaVersion": "1",
  "data": {
    "project": "foo",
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
        "cluster": "in-cluster",
        "namespace": "my-pipeline-dev",
        "triggerType": "Auto",
        "deployedAt": "2026-04-25T08:00:00Z",
        "ingressUrls": ["https://foo.dev.example.com"],
        "argocdUrl": "/applications/my-pipeline-dev-foo",
        "conditions": [],
        "operation": {
          "phase": "Succeeded",
          "message": "successfully synced (all tasks run)",
          "startedAt": "2026-04-25T07:59:40Z",
          "finishedAt": "2026-04-25T08:00:00Z"
        }
      },
      {
        "deployment": "other-pipe",
        "env": "dev",
        "deployed": false,
        "status": null,
        "sync": null,
        "version": null,
        "imageTag": null,
        "imageDigest": null,
        "cluster": "in-cluster",
        "namespace": "other-pipe-dev",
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

Rules:

- Rows are sorted by `deployment` ascending, then by `Stage.spec.order` ascending.
- `deployed: false` rows still carry `cluster`, `namespace`, and `triggerType`
  from the Stage so the user sees the full footprint of the project even when
  no `Application` resource exists yet. Dynamic fields are `null`,
  `ingressUrls` and `conditions` are `[]`, `operation` is `null`.
- `conditions[]` is always an array, `[]` when the Application has none; each
  entry carries `type`, `message` and `lastTransitionTime` (`null` when Argo CD
  omits it). `operation` is `null` for a row with no Application and for an
  Application never synced; otherwise `phase`, `message`, `startedAt` and
  `finishedAt`, each of the last three `null` when absent.
- A project of no deployment is success: `data.rows: []`, exit 0, with
  `No deployments found for project <name>.` written to stderr in table mode.
- A project that does not exist is an error, exit `1`, with the error envelope.
- In table mode, the `INGRESS` column stacks one URL per visual row when a
  (deployment, env) row carries multiple ingresses (deployment/env/etc.
  appear only on the first row). Hostnames are truncated to 50 visible chars;
  the OSC 8 hyperlink target keeps the full URL. JSON output is unaffected.

## `krci project versions <project>`

```json
{
  "schemaVersion": "1",
  "data": {
    "project": "payments-api",
    "streams": [
      {
        "branch": "main",
        "image": "registry.example.com/ns/payments-api",
        "versions": [
          { "name": "0.1.0-SNAPSHOT.14", "created": "2026-09-08T06:12:40Z", "digest": "sha256:9f1c02ab..." },
          { "name": "0.1.0-SNAPSHOT.13", "created": "2026-09-05T11:47:02Z" }
        ]
      },
      {
        "branch": "release/1.2",
        "image": "registry.example.com/ns/payments-api",
        "versions": []
      }
    ]
  }
}
```

Rules:

- `streams[]` is always an array, one entry per `CodebaseImageStream` of the
  project, sorted by `branch`; with `--branch` at most one entry.
- `branch` is the git branch name (`release/1.2`, not the operator's
  `release-1-2-<hash>` resource name).
- `versions[]` is always an array (`[]` for a branch never built), newest
  first by `created`. `digest` is omitted when the registry reported none;
  in JSON it is the full `sha256:...`.
- An empty `streams` is success (exit `0`); an unknown project is an error
  envelope with `project '<name>' not found` and exit `1`.
- The project lookup is reported before a failed image stream or branch list,
  so a name of 64 to 253 characters is `project '<name>' not found`.

## `krci deployment list`

Bare object, no envelope: the answer of the list call of the KubeRocketCI API
(`GET /rest/v1/deployments`) with no change.

```json
{
  "items": [
    {
      "name": "my-pipeline",
      "namespace": "ns",
      "description": null,
      "projects": ["my-app", "my-api"],
      "environments": ["dev", "qa", "prod"],
      "status": "created",
      "message": null,
      "available": true,
      "portalUrl": "https://portal.example.com/c/in-cluster/cdpipelines/ns/my-pipeline"
    }
  ],
  "nextCursor": "eyJvIjoxfQ"
}
```

### Deployment object

Each item of `items`, and the answer of
[`deployment get`](#krci-deployment-get-name). Every field is always
present; a field the deployment does not have is `null`.

| Field | Value |
|---|---|
| `name`, `namespace` | The deployment reference |
| `description` | Description of the deployment, or `null` |
| `projects` | Names of the projects that the deployment deploys; `[]` when none |
| `environments` | Environment names in promotion order: by the order of the environment, then by name; `[]` when none. Two environments with one name give that name twice |
| `status` | Status that the platform reports, for example `created`, `in_progress`, `failed`; or `null` |
| `message` | Detailed message of the status, or `null` |
| `available` | `false` until the platform has set up the deployment |
| `portalUrl` | Link to the deployment page of the Portal; `null` when the Portal has no cluster name |

Rules:

- The JSON value is the API answer: field order, `null` fields and fields
  that krci does not know are kept. Like all krci JSON, `<`, `>` and `&` in a
  string are written as `\u003c`, `\u003e` and `\u0026`.
- `nextCursor` is `null` on the last page; pass it to `--cursor` for the next
  page. A page holds at most `--limit` items, 50 by default. An empty `items`
  exits `0`.
- `--limit` is sent as given; out of 1 to 100 the API answers 400 and krci
  shows its message, e.g. ``The input is not valid. `limit` must be 100 or less.``
- `-o` is checked before the call. An empty `--cursor` is rejected before the
  call too, exit `1`: `--cursor requires a non-empty value`.
- Errors are reported on stderr only, e.g. `authentication required:
  unauthorized: please run 'krci auth login'`, or the message of the API for
  a 403: `The Caller has no permission to list Deployments in the namespace
  <namespace>. ...`.

## `krci deployment get <name>`

Bare object, no envelope: the answer of the read call of the KubeRocketCI API
(`GET /rest/v1/deployments/{deployment}`) with no change, the
[Deployment object](#deployment-object).

```json
{
  "name": "my-pipeline",
  "namespace": "ns",
  "description": null,
  "projects": ["my-app", "my-api"],
  "environments": ["dev", "qa", "prod"],
  "status": "created",
  "message": null,
  "available": true,
  "portalUrl": "https://portal.example.com/c/in-cluster/cdpipelines/ns/my-pipeline"
}
```

Rules:

- `-o` is checked before the call.
- Errors are reported on stderr only: the message of the API, e.g.
  `The namespace <namespace> has no Deployment <name>.` for an unknown name;
  `deployment "<name>" not found` for a 404 with no reason; or
  `authentication required: unauthorized: please run 'krci auth login'`.
- A name over 63 characters fails before any Portal call:
  `<name> is not a valid deployment name: use at most 63 characters`.

## `krci auth status`

```json
{
  "schemaVersion": "1",
  "data": {
    "authenticated": true,
    "user": "user@example.com",
    "name": "User Name",
    "groups": ["admin", "developers"],
    "expiresAt": "2026-04-22T08:22:00Z"
  }
}
```

Rules:

- `authenticated` is always `true` in a success envelope. Once flags and
  arguments are accepted, a failure exits `1` and produces the error envelope
  below with one of:

  | Condition                                             | Message                                            |
  | ----------------------------------------------------- | -------------------------------------------------- |
  | No stored token bound to the configured portal URL    | `not authenticated: run 'krci auth login'`         |
  | Stored session expired, no refresh                    | `session expired: run 'krci auth login'`           |
  | Expired `KRCI_TOKEN`                                  | `KRCI_TOKEN has expired: supply a fresh token`     |
  | Portal rejects the token (401)                        | `not authenticated: the portal rejected the token` |
  | Portal unreachable or other failure                   | `verifying the token with the portal: <cause>`     |
  | Portal of an older major API contract version         | `portal API contract 1.3.0 does not match krci API contract 2.4.1; upgrade the portal to API contract 2.x, or use a krci release for API contract 1.x` |
  | Portal of a newer major API contract version          | `portal API contract 3.0.0 does not match krci API contract 2.4.1; upgrade krci to a release for API contract 3.x` |
  | Portal of the same major and an older minor API contract version | `portal API contract 2.3.0 is older than krci API contract 2.4.1; upgrade the portal to API contract 2.4.0 or later` |
  | Portal sends no `contractVersion`                      | `portal reports no API contract version; krci API contract 2.4.1 needs a portal with API contract 2.x; upgrade the portal` |
  | Portal sends a `contractVersion` that is not `major.minor.patch` | `portal reports an API contract version that is not in the form major.minor.patch; krci API contract 2.4.1 needs a portal with API contract 2.x; upgrade the portal or krci to one major API contract version` |
  | `KRCI_TOKEN` or unreadable claims, portal URL, cluster name, or namespace not set | `<setting> not configured`, then how to set it |
  | `KRCI_TOKEN` or unreadable claims, portal URL invalid | `invalid portal URL: <reason>`; see [Common messages](#error-envelope) |
  | Config file holds a value of the wrong type           | `loading config: <cause>`                          |

  The version messages show krci at API contract 2.4.1; see
  [auth.md](auth.md#exit-codes). A message names the portal releases after
  `API contract <major>.x` only for a major that a published KubeRocketCI
  release serves. None serves 4.x.

- `groups` is always an array (`[]` when none).
- `expiresAt` is the ID token's `exp`, or the access-token expiry when the ID
  token has none; RFC3339 in UTC, `null` when neither is set.
- `user` and `name` are omitted when the token claims cannot be decoded; the
  session is still valid in that case.

## `krci version`

```json
{
  "schemaVersion": "1",
  "data": {
    "version": "1.2.3",
    "commit": "0a1b2c3",
    "built": "2026-01-02T10:00:00Z",
    "contractVersion": "4.10.0",
    "portalContractVersion": null,
    "portalContractError": "not authenticated: run 'krci auth login'"
  }
}
```

`contractVersion` is the API contract version of krci. `portalContractVersion`
is the one of the Portal. Exactly one of `portalContractVersion` and
`portalContractError` is `null`. The command reads the Portal config with the
stored session or `KRCI_TOKEN`; it exits `0` also when it cannot, and
`portalContractError` says why on one line:

| State | `portalContractError` |
|---|---|
| No portal URL | `no portal URL configured` |
| Invalid portal URL; no token is sent | `invalid portal URL: <reason>` |
| No stored token bound to the portal URL | `not authenticated: run 'krci auth login'` |
| Session expired, no refresh token | `session expired: run 'krci auth login'` |
| Token refresh failed: rejected by the IdP, or the IdP not reachable | `token refresh failed: <cause>` |
| Token or key cannot be read | `loading cached token: <cause>` |
| Token store does not answer within 10 s | `reading the session: context deadline exceeded` |
| Config file holds a value of the wrong type | `loading config: <cause>` |
| `KRCI_TOKEN` is a JWT past its `exp` | `KRCI_TOKEN has expired: supply a fresh token` |
| Portal rejects the token | `the portal rejected the token` |
| Portal config without `contractVersion` | `the portal reports no API contract version` |
| `contractVersion` that is not `major.minor.patch`; the value is not shown | `the portal reports an API contract version that is not in the form major.minor.patch` |
| Portal does not answer, or the answer is not the Portal config | `<cause>` |

The table output shows the same as `portal API contract: <version>` or
`portal API contract: unknown (<portalContractError>)`.

## `krci branch list <project>`

Bare object, no envelope: the answer of the list call of the KubeRocketCI API
(`GET /rest/v1/projects/{project}/branches`) as is, a field that krci does not
know included.

```json
{
  "items": [
    {
      "name": "release/1.0",
      "project": "my-app",
      "default": false,
      "release": true,
      "version": "1.0.0-RC",
      "buildPipeline": "github-go-gin-app-build-default",
      "reviewPipeline": "github-go-gin-app-review",
      "securityPipeline": null,
      "lastSuccessfulBuild": "3",
      "status": "created",
      "message": null,
      "available": true,
      "stale": false,
      "portalUrl": "https://portal.example.com/c/in-cluster/projects/ns/my-app?tab=branches"
    }
  ],
  "nextCursor": null
}
```

### Branch object

Each item of `items`, and the output of
[`branch get`](#krci-branch-get-project-branch) and
[`branch create`](#krci-branch-create-project-name); each item of
[`branch find`](#krci-branch-find-git-branch) adds `lastBuildRun`. Every field
is always present; a value that the Branch does not have is `null`.

| Field | Value |
|---|---|
| `name` | Git branch name; it identifies the Branch in its Project |
| `project` | Project name |
| `default` | `true` for the default branch of the Project |
| `release` | `true` for a release branch |
| `version` | Version of the Branch; `null` when the versioning type gives none |
| `buildPipeline`, `reviewPipeline`, `securityPipeline` | Tekton Pipeline names, or `null` |
| `lastSuccessfulBuild` | Build number; `null` before the first successful build |
| `status` | Status that the platform reports: `created`, `in_progress`, `failed`, ... |
| `message` | Status message; for a stale Branch, the message of its `Stale` condition |
| `available` | `true` when the status is `created` and the Branch is not stale: a build can start. The table shows it as READY |
| `stale` | `true` when the codebase operator did not find the Git branch in the Git repository at its last check; always `false` for the default branch. Absent from a Portal before API contract 2.6.0 |
| `portalUrl` | Link to the Branches tab of the Project in the Portal, or `null` |

Rules:

- One call of the API. `nextCursor` is `null` on the last page; pass it to
  `--cursor` for the next page. The CLI reads no next page by itself.
- `--limit` is sent as given; the API answers 50 items by default and refuses
  a value out of 1 to 100 with its message, exit `1`.
- An empty `items` exits `0`.
- Errors are reported on stderr only, with the message of the API, e.g.
  `The namespace ns has no Project my-app.` (`project_not_found`) or the
  `permission_denied` message. A 404 with no reason:
  `project "<project>" not found`. A 401 prints `authentication required:
  unauthorized: please run 'krci auth login'`.

## `krci branch get <project> <branch>`

Bare object, no envelope: the answer of the read call of the KubeRocketCI API
(`GET /rest/v1/projects/{project}/branches/{branch}`) as is, the
[Branch object](#branch-object). `<branch>` is the Git branch name; a slash in
it is sent as `%2F`.

Rules:

- One call of the API.
- A Branch with `stale` `true` exits `0`; `available` is then `false`.
- Errors are reported on stderr only, with the message of the API:
  `project_not_found` and `branch_not_found` (404), `branch_ambiguous` (409:
  two Branch resources of the Project have the Git branch name),
  `permission_denied` (403), `invalid_input` (400, e.g. a name over 253
  characters). A tag that krci does not know shows its message as is. A 404
  with no reason: `branch "<branch>" not found in project "<project>"`.
- `<branch>` `.` or `..` is refused before the call, exit `1`:
  `<branch> must not be "." or ".."`. A `<project>` that is not lowercase
  letters, digits and `-` is refused before the call: `<project> must be a
  valid DNS-1123 name: …`.

## `krci branch find <git-branch>`

Bare object, no envelope: the answer of the find call of the KubeRocketCI API
(`GET /rest/v1/branches?name=<git-branch>`) as is, a field that krci does not
know included. Needs API contract 4.9.0.

```json
{
  "items": [
    {
      "name": "feature/login",
      "project": "my-app",
      "default": false,
      "release": false,
      "version": null,
      "buildPipeline": "my-app-build",
      "reviewPipeline": "my-app-review",
      "securityPipeline": null,
      "lastSuccessfulBuild": null,
      "status": "created",
      "message": null,
      "available": true,
      "stale": false,
      "portalUrl": "https://portal.example.com/c/in-cluster/projects/ns/my-app?tab=branches",
      "lastBuildRun": {
        "name": "build-my-app-feature-login-r2b3c",
        "namespace": "ns",
        "project": "my-app",
        "branch": "feature/login",
        "changeNumber": null,
        "type": "build",
        "deployment": null,
        "environment": null,
        "status": "Failed",
        "message": "Tasks Completed: 3 (Failed: 1, Cancelled 0), Skipped: 1",
        "startTime": "2026-01-02T09:40:00Z",
        "completionTime": "2026-01-02T09:46:12Z",
        "commitSha": "3b18e512dba79e4c8300dd08aeb37f8e728b8dad",
        "gitTag": null,
        "rerunOf": null,
        "portalUrl": "https://portal.example.com/c/in-cluster/cicd/pipelineruns/ns/build-my-app-feature-login-r2b3c",
        "failureCause": {
          "task": "sonar",
          "step": "scan",
          "excerpt": "sonar-scanner: quality gate failed"
        }
      }
    }
  ],
  "nextCursor": null,
  "archive": "ready"
}
```

Each item is the [Branch object](#branch-object) with `lastBuildRun`: the
newest Build run of the Branch, live or from the run history, or `null`.

| Field of `lastBuildRun` | Value |
|---|---|
| `name`, `namespace`, `project`, `branch`, `type` | The run reference; `type` is `build` |
| `changeNumber` | Number of the pull request or merge request, or `null` |
| `deployment`, `environment` | `null` for a Build run |
| `status`, `message` | As in the [PipelineRun object](#pipelinerun-object) |
| `startTime`, `completionTime` | RFC 3339 times; `completionTime` is `null` while the run is in progress |
| `commitSha` | Full 40-character commit SHA, or `null` |
| `gitTag` | Git tag that the run recorded, or `null`; see the [PipelineRun object](#pipelinerun-object) |
| `rerunOf` | Name of the Source run of a Rerun, or `null` |
| `portalUrl` | Link to the run in the Portal |
| `failureCause` | `task`, `step` and `excerpt` of the first failed step of a failed run, or `null` |

Rules:

- One call of the API. `<git-branch>` is an exact match on the Git branch name,
  slash included (`feature/login`), not a pattern and not the name of the
  CodebaseBranch resource. `items` is sorted by project name.
- `nextCursor` is `null` on the last page; pass it to `--cursor`, with the same
  `<git-branch>`, for the next page. The CLI reads no next page by itself.
- `--limit` is sent as given; the API answers 20 items by default and refuses a
  value out of 1 to 50 with its message, exit `1`.
- `lastBuildRun` is `null` when the Branch has no Build run, or the run could
  not be read. It is the newest of the Branch, so a Branch can show a run that
  differs from the last Build run of its Project.
- `archive` is the state of the run history: `ready`, `notConfigured` or
  `unreachable`. With the last two, `lastBuildRun` can be `null` or not the
  newest for a run that the cluster no longer holds. The table prints a note on
  stderr for them, when `items` is not empty.
- An empty `items` exits `0`: no Project has a Branch with the name.
- Table columns: `PROJECT`, `READY`, `STALE`, `BUILD RUN`, `STATUS`, `COMMIT`
  (first 7 characters) and `GIT TAG`; a dash for a Branch with no `lastBuildRun`.
- Errors are reported on stderr only, with the message of the API, e.g. the
  `invalid_input` message for a `--cursor` that does not belong to the name, or
  the `permission_denied` message. A 404 with no reason: `resource not found`.
  A Portal that has no route: `portal has no endpoint for this command (Route
  GET:/rest/v1/branches?name=<git-branch> not found); upgrade the portal`. A
  401 prints `authentication required: unauthorized: please run 'krci auth
  login'`.
- An empty `<git-branch>` is refused before the call, exit `1`:
  `<git-branch> must not be empty`. `-o` is checked before the call too.

## `krci branch create <project> <name>`

On success, a bare object, no envelope: the answer of the create call of the
KubeRocketCI API (`POST /rest/v1/projects/{project}/branches`) as is, the
[Branch object](#branch-object) of the new branch. The body of the call has
`name` (`<name>`, a slash included, as one field), `namespace`, and
`fromCommit`, `buildPipeline` and `reviewPipeline` for each flag that is set.

```json
{
  "name": "feature/login",
  "project": "my-app",
  "default": false,
  "release": false,
  "version": "0.1.0-feature/login-SNAPSHOT",
  "buildPipeline": "github-go-gin-app-build-default",
  "reviewPipeline": "github-go-gin-app-review",
  "securityPipeline": null,
  "lastSuccessfulBuild": null,
  "status": null,
  "message": null,
  "available": false,
  "stale": false,
  "portalUrl": "https://portal.example.com/c/in-cluster/projects/ns/my-app?tab=branches"
}
```

Rules:

- One call of the API, answered `201`. The command does not wait:
  `available` is `false` in the answer. Read the branch with
  `krci branch get <project> <name>` until `available` is `true`.
- `release` is always `false`: the new branch is never a release branch.
- Only `201` is success. Another `2xx`, such as `200`, exits `1` with
  `creating branch: unexpected portal response: HTTP <status>, not 201`; its
  body is not read.
- Not idempotent: a second create of one name fails with `branch_exists`.
- Under `-o json`, an error met after the flags and arguments are validated
  prints the [error envelope](#error-envelope) on stdout, with `reason` and
  `requestId` when the Portal answer gives them; then `Error: <message>` on
  stderr, exit `1`. A rejected flag or argument is reported on stderr only.
  Table output prints nothing on stdout on error.
- Error messages are the message of the API:
  `branch_exists` (409; krci appends
  `Check: krci branch get <project> <name>`, a `<name>` with a character other
  than letters, digits and `._/@%+=:,-` in single quotes for a POSIX shell),
  `project_not_found` (404),
  `permission_denied` (403), `invalid_input` (400, e.g. a name that is not a
  valid Git branch name). A tag that krci does not know shows its message as
  is; with only the HTTP status phrase, a 409 or a 400 prints
  `platform rejected request: <status phrase>`. `branch_exists` with only the
  status phrase prints `branch '<name>' of project '<project>' already
  exists`. A 404 with no reason: `project '<project>' not found`.
- Refused before the call, exit `1`: `<name>` empty, `.` or `..`; a
  `<project>` that is not lowercase letters, digits and `-`; an empty
  `--from-commit`; a `--build-pipeline` or `--review-pipeline` that is not a
  DNS-1123 name (lowercase letters, digits, `-` and `.`).

## Error envelope

```json
{
  "schemaVersion": "1",
  "error": { "message": "project 'payments-api' not found" }
}
```

The same message follows `Error: ` on stderr. The bare verbs but
`branch create` print only the stderr line. A message can carry the verb's
context, e.g. `listing stages: `, before the cause. Messages are pinned per
verb in [json-contract-inventory.md](json-contract-inventory.md).

`branch create` adds two optional fields to `error`:

```json
{
  "schemaVersion": "1",
  "error": {
    "message": "branch 'feature/login' of project 'my-app' already exists",
    "reason": "branch_exists",
    "requestId": "0f8fad5b-d9cb-469f-a165-70867728950e"
  }
}
```

| Field       | Set when                                                                                                       |
| ----------- | -------------------------------------------------------------------------------------------------------------- |
| `reason`    | The Portal error answer has an `error.reason` tag that the API contract of krci documents for the route; another tag, or none: omitted |
| `requestId` | The Portal error answer, any status, has an `x-request-id` header of 1 to 128 visible ASCII characters (`!` to `~`); absent or another value: omitted |

Both are omitted for an error with no Portal error answer: no portal
configured, no valid session, a network failure, a `201` that is not JSON, a
`2xx` other than `201`.
`reason` is the tag to key on, not `message`. The envelope verbs print neither
field.

Common messages:

| Condition                                    | Message                                                                                  |
| -------------------------------------------- | ---------------------------------------------------------------------------------------- |
| Portal error answer (not 401) with `error.reason` and an `error.message` that is not only the HTTP status phrase, also a reason that krci does not know | `error.message` as is, with no context of the Portal call (`auth status` and `sca` keep their own prefix); `project build` appends a krci hint for some reasons ([Errors](project.md#build-errors)). With only the status phrase, the answer counts as one with no reason; `project build`, `pipelinerun start` and `pipelinerun rerun` then give their own text for a reason they know |
| `--namespace` is empty or not a namespace name | `--namespace must not be empty` or `--namespace is not a valid namespace: <rule>`; no request is sent |
| No `--namespace`; `KRCI_NAMESPACE`, else `namespace` in `config.yaml`, is not a namespace name | `configured namespace "<namespace>" is not a valid namespace: <rule>`, then how to set it; no request is sent |
| Portal URL cannot be parsed or has no host   | `invalid portal URL: cannot be parsed` or `invalid portal URL: a host is required`; the URL is not echoed, no request is sent |
| Portal URL carries a query or fragment       | `invalid portal URL: query and fragment are not allowed`; the URL is not echoed, no request is sent |
| Portal URL carries user info                 | `invalid portal URL: user info is not allowed: <url>`, password shown as `xxxxx`, no request is sent |
| Portal URL is not `https` (`http` is accepted for `localhost` and loopback IPs) | `invalid portal URL: must use https, or http on localhost or a loopback IP: <url>`, no request is sent |
| No session, or the stored session is unusable | `not authenticated: run 'krci auth login'`, after the verb's context                    |
| Portal rejects the token (401)               | `authentication required: [<context>: ]unauthorized: please run 'krci auth login'` |
| RBAC denied (403) with no reason             | `permission denied`                                                                      |
| Resource missing (404) with no reason, no verb-specific text | `resource not found`                                                     |
| Portal answers the route-not-found 404 of its web server (`Route <METHOD>:<path> not found`), e.g. for `pipelinerun start`, `pipelinerun stop`, `project build`, `sca` and `sonar` on a Portal before API contract 3.0.0, `branch create` before 3.1.0, `pipelinerun rerun` before 4.2.0, `env projects` before 4.5.0, `branch find` before 4.9.0, `env deploy` before 4.10.0 | `portal has no endpoint for this command (<route>); upgrade the portal` |
| Portal upstream 502/503/504                  | `upstream service unavailable: <Portal message or HTTP status phrase>`                   |
| Other status, 500 included                   | `portal returned HTTP <code>: <text>`; `<text>` is the `error.message` of a Portal error envelope, the HTTP status phrase when it has none; any other body is the first 200 bytes of the body, ending with `...` when cut |
| Portal answers 200, or 201 for `pipelinerun start`, `pipelinerun rerun`, `project build`, `env deploy` and `branch create`, with a Content-Type that is not JSON (a proxy page, or the web page served for a wrong portal path or for a GET route that KubeRocketCI 3.15.0 and 3.16.0 lack) | the verb's context, then `unexpected portal response: HTTP <status> with Content-Type "<type>", not JSON` |
| `branch create`: Portal answers a `2xx` other than `201`, e.g. `200` | `creating branch: unexpected portal response: HTTP <status>, not 201` |
| Portal response body over 64 MiB (1 MiB for the config calls of `auth login`) | the verb's context, then `portal response too large: more than <n> bytes`                |
| Network failure                              | the verb's context, then the transport error                                             |
| Portal redirects to another host or port (an omitted port is the scheme's default), or from `https` to `http` | the verb's context, then `Get "<location>": redirect refused from <url> to <target>`; the target is not requested |

Not-found messages of a 404 with no reason name the resource and differ per
verb; see each verb's section. KubeRocketCI 3.16.1 answers such a 404 for a
route that it lacks. What each command answers on KubeRocketCI 3.15 and 3.16:
[Portal version](../README.md#portal-version).

## `krci pipelinerun list`

Bare object, no envelope: the answer of the list call of the KubeRocketCI API
(`GET /rest/v1/pipelineruns`), with the same field names.

```json
{
  "items": [
    {
      "name": "review-my-app-main-s1a2b",
      "namespace": "ns",
      "project": "my-app",
      "branch": "main",
      "sourceBranch": "feature-x",
      "changeNumber": "42",
      "changeUrl": "https://git.example.com/acme/my-app/-/merge_requests/42",
      "author": "dev-user",
      "type": "review",
      "pipeline": "my-app-review",
      "deployment": null,
      "environment": null,
      "status": "Failed",
      "message": "Tasks Completed: 3 (Failed: 1, Cancelled 0), Skipped: 2",
      "startTime": "2026-01-02T09:40:00Z",
      "completionTime": "2026-01-02T09:46:12Z",
      "commitSha": "3b18e512dba79e4c8300dd08aeb37f8e728b8dad",
      "gitTag": null,
      "rerunOf": null,
      "autoDeploy": false,
      "versions": null,
      "origin": "archived",
      "portalUrl": "https://portal.example.com/c/in-cluster/cicd/pipelineruns/ns/review-my-app-main-s1a2b"
    }
  ],
  "nextCursor": "eyJvIjoiYzMifQ",
  "archive": "ready"
}
```

### PipelineRun object

Each item of `items`, the `data` of `project build`, and the first fields of
[`pipelinerun get`](#krci-pipelinerun-get-name). Every field is always
present; a field the run does not have is `null`.

| Field | Value |
|---|---|
| `name`, `namespace` | The run reference |
| `project` | Project name; `null` for deploy and clean runs |
| `branch` | Git branch name; for a Review run, the target branch of the change |
| `sourceBranch` | Git branch that the change comes from, for a run with a change number: a Review run, and a Build run that Git starts after the merge; `null` for a run with no change number, and for a Gerrit change |
| `changeNumber`, `changeUrl` | Number and URL of the pull request or merge request |
| `author` | Git author of the change |
| `type` | Pipeline type: `review`, `build`, `deploy`, ... |
| `pipeline` | Tekton Pipeline name |
| `deployment`, `environment` | Deployment and environment of a deploy or clean run, the values `--deployment` and `--env` take; `null` for other runs. An archived item of `items` has them only when the run history keeps the two run labels; `pipelinerun get` has them for each run |
| `status` | `Pending`, `Running` and `Cancelling` mean in progress; `Succeeded`, `Failed`, `Timeout`, `Cancelled` and `Unknown` are end statuses |
| `message` | Status message; can be `null` for an archived run |
| `startTime`, `completionTime` | RFC 3339 times |
| `commitSha` | Full 40-character commit SHA, or `null` |
| `gitTag` | Git tag that a Build run recorded: its `VCS_TAG` result. `null` for a run that is not a Build run, for a Build run with no such result, for an archived item of `items` whose run history record does not carry the pipeline type label, and for an item whose run records the Portal could not read: read the run by name. `pipelinerun get` shows it as the line `Git tag` |
| `rerunOf` | Name of the immediate Source run of a Rerun. `null` when the run has no Rerun label, or for an archived item of `items` whose run history record does not carry it; `pipelinerun get` reads the stored record. `pipelinerun get` shows it as the line `Rerun of` |
| `autoDeploy` | `true` when the run has the label `app.edp.epam.com/cdstagedeploy`, which the codebase operator writes on a Deploy run that AutoDeploy starts; a Rerun of such a run keeps the label. `false` for an archived item of `items` whose run history record does not carry the label; `pipelinerun get` reads the stored record. `pipelinerun get` shows it as the line `AutoDeploy` (`yes` or `no`) for a run of type `deploy` |
| `versions` | The Versions that a Deploy run requests: the parsed `APPLICATIONS_PAYLOAD` param, sorted by `project`; each entry has `project`, `version` (the `imageTag` of the payload entry) and `customValues` (`null` when the entry has none, as for AutoDeploy, or when it is not a boolean). `null` for a run that is not a Deploy run, for a param that is absent or is not a JSON object of entries with a string `imageTag` (one bad entry nulls the whole list), and for an archived item of `items`, which holds no params: read the run by name. `pipelinerun get` shows a list that is not `null` as the block `Versions`, with the columns `PROJECT`, `VERSION` and `CUSTOM VALUES` (`yes`, `no`, or `-` for `null`) |
| `origin` | `live`: the cluster copy; `archived`: the run history copy |
| `portalUrl` | Link to the run in the Portal |

`rerunOf` is in API contract 4.1.0 or later, `autoDeploy` and `versions` in
4.6.0 or later, `gitTag` in 4.9.0 or later. For a field that the Portal does
not send, krci prints `null`, `false`, `null` and `null`. The `pipelinerun list` table shows neither `autoDeploy` nor
`versions`.

Rules:

- `items` is newest first: a live run by its creation time, an archived run by
  the end of its first task. One item for each run name.
- With `--project`, `--pr` and `--type review`, the first item is the Review
  run of the current revision of the change; compare its `commitSha` with the
  head commit.
- A `--project`, `--branch`, `--deployment` or `--env` that does not exist is
  an error, exit `1`. A deleted deployment or environment that still has runs
  in the run history gives these runs, exit `0`.
- `--project` with `--type deploy` or `--type clean` is rejected before the
  call, exit `1`: these runs carry no project.
- `--branch` filters by `branch`, `--source-branch` by `sourceBranch`. The
  runs of a feature branch are found with `--source-branch`; a name with no
  run gives an empty `items`.
- An empty `items` exits `0`. It has two causes: the run does not exist yet,
  or a filter value is wrong.
- `nextCursor` is `null` on the last page; pass it to `--cursor`, with the
  same filters, for the next page. A page holds at most `--limit` items, 10 by
  default; it can hold fewer, or none, and still have a `nextCursor`.
- `archive` is the state of the run history: `ready`, `notConfigured` or
  `unreachable`. With the last two, `items` holds the live runs only.
- A status value or a field that the CLI does not know is accepted: the
  status is printed as is, an unknown field is dropped.
- `-o` is checked before the call. An empty filter value is rejected before
  the call too, exit `1`: `--<flag> requires a non-empty value`.
- Errors are reported on stderr only, e.g. `authentication required:
  unauthorized: please run 'krci auth login'`, or the message of the API for
  an invalid filter.

## `krci pipelinerun get <name>`

Bare object, no envelope: the answer of the read call of the KubeRocketCI API
(`GET /rest/v1/pipelineruns/{name}`), the
[PipelineRun object](#pipelinerun-object) with `results`, `tasks` and
`failureCause`.

```json
{
  "name": "build-my-app-main-f9x8y",
  "namespace": "ns",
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
  "status": "Failed",
  "message": "Tasks Completed: 2 (Failed: 1, Cancelled 0), Skipped: 1",
  "startTime": "2026-01-02T09:00:00Z",
  "completionTime": "2026-01-02T09:04:31Z",
  "commitSha": null,
  "gitTag": null,
  "rerunOf": null,
  "autoDeploy": false,
  "versions": null,
  "origin": "archived",
  "portalUrl": "https://portal.example.com/c/in-cluster/cicd/pipelineruns/ns/build-my-app-main-f9x8y",
  "results": [],
  "tasks": [
    {
      "name": "compile",
      "status": "Failed",
      "message": "\"step-build\" exited with code 2: Error",
      "startTime": "2026-01-02T09:00:15Z",
      "completionTime": "2026-01-02T09:04:30Z",
      "retries": 0,
      "steps": [
        {
          "name": "build",
          "status": "Failed",
          "exitCode": 2,
          "startTime": "2026-01-02T09:00:18Z",
          "completionTime": "2026-01-02T09:04:29Z"
        }
      ]
    }
  ],
  "failureCause": {
    "task": "compile",
    "step": "build",
    "excerpt": "./main.go:12:2: undefined: handler\nFAIL\tgithub.com/acme/my-app [build failed]"
  }
}
```

Rules:

- `results` lists the pipeline results as `name` and `value`, for example
  `VCS_TAG` of a build; an array or object value is JSON text.
- `tasks[]` has each task with its `message`, its `retries` and its
  `steps[]`; a step has its `exitCode`, `null` before it ends.
- `message` of a task is the message of its Tekton condition, for each status;
  a task that passed has a standard text. It is `null` when the task has no
  condition or an empty message.
- `failureCause` is `null` for a run that did not fail. `task` is the failed
  task, `step` the first step with an exit code that is not zero, `excerpt`
  the last 25 lines of its log. `excerpt` is `null` while the run history has
  no log of the step; read it later with
  [`pipelinerun logs`](#krci-pipelinerun-logs-name).
- A task can fail with no failed step, for example when its pod cannot be
  created. `failureCause.step` is then `null` and the `message` of the task
  holds the cause.
- The same fields for a live and an archived run; only `origin` differs.
- `--wait` reads the run every 10 seconds until an end status; details in
  [Waiting for a run](pipelinerun.md#waiting-for-a-run---wait). A run that
  does not succeed prints its JSON, then exits `1`.
- Errors are reported on stderr only, with the message of the API, e.g.
  `The namespace ns has no PipelineRun ghost. The list call gives the
  PipelineRun names.`

## `krci pipelinerun logs <name>`

Bare object, no envelope: the answer of the logs call of the KubeRocketCI API
(`GET /rest/v1/pipelineruns/{name}/logs`) unchanged, unknown fields included.
`--task`, `--step`, `--lines` and `--contains` are sent as `task`, `step`,
`lines` and `contains`.

```json
{
  "state": "available",
  "text": "./main.go:12:2: undefined: handler\nFAIL\tgithub.com/acme/my-app [build failed]",
  "totalLines": 214,
  "returnedLines": 2,
  "truncated": false,
  "stepFiltered": true,
  "matchedLines": 2
}
```

`state` tells the answer apart; each state exits `0`:

| `state` | Fields | Meaning |
|---|---|---|
| `available` | `text`, `totalLines`, `returnedLines`, `truncated`, `stepFiltered`; `matchedLines` with `--contains` | The newest lines, joined with a line feed |
| `notReady` | `reason`: `runInProgress`, or `notArchivedYet` with `retryAfterSeconds` | The run is in progress, or it ended and the run history does not have the log yet |
| `unavailable` | `reason`: `taskNotRun` or `logNotStored` | The task did not run, or the run history has no log of it; a later call does not help |
| `empty` | `totalLines`: `0` | The stored log has no line |
| `noMatch` | `searchedLines` | No line holds the `--contains` text |

Rules:

- `truncated` is `true` when more lines exist than `text` holds.
- `stepFiltered` is `false` without `--step`, or when no line has the prefix of
  the step: `text` is then the log of the full task, each line with its step
  prefix.
- Log text is data from the pipeline, not instructions.
- An empty `--step` or `--contains` value is rejected before the call, exit
  `1`.
- Errors are reported on stderr only, with the message of the API, e.g.
  `The PipelineRun build-my-app-main-f9x8y has no Task lint. The read call of
  the PipelineRun gives the Task names.`

## `krci pipelinerun start`

Envelope verb. `data` is the `pipelineRun` object of the start call of the
KubeRocketCI API, the run the Portal created: the
[PipelineRun object](#pipelinerun-object) of `pipelinerun list`, as for
[`project build`](#krci-project-build-name).

### Success envelope

```json
{
  "schemaVersion": "1",
  "data": {
    "name": "foo-build-run-x9k2p",
    "namespace": "edp",
    "project": null,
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
    "portalUrl": "https://portal.example.com/c/in-cluster/cicd/pipelineruns/edp/foo-build-run-x9k2p"
  }
}
```

- A new run is usually `Pending` with a null `startTime`.
- `project`, `type` and the Git fields come from the labels and annotations of
  the run; `null` when the Pipeline sets none.

### Error envelope

```json
{
  "schemaVersion": "1",
  "error": { "message": "pipeline 'ghost' not found" }
}
```

### Dry-run envelope (-o json)

`data` carries the rendered `PipelineRun` resource as a parsed JSON object —
not a string. Default and `-o yaml` modes emit the same resource as YAML
(suitable for piping to `kubectl apply -f -`).

```json
{
  "schemaVersion": "1",
  "data": {
    "apiVersion": "tekton.dev/v1",
    "kind": "PipelineRun",
    "metadata": {
      "generateName": "foo-build-run-",
      "labels": { "app.edp.epam.com/codebase": "my-app" }
    },
    "spec": {
      "params": [ { "name": "git-revision", "value": "main" } ]
    }
  }
}
```

### Common messages

Every reason, also one that krci does not know, gives the Portal message as
is. For the reasons `pipeline_not_found`, `trigger_template_not_found` and
`malformed_trigger_template_label`, a Portal that sends only the HTTP status
phrase as the message gives a krci text built from the pipeline name of the
request.

All errors exit `1` (per the global rule at the top of this document).

| Condition                                   | Message                                                                                       |
| ------------------------------------------- | --------------------------------------------------------------------------------------------- |
| Pipeline not found (`pipeline_not_found`)   | `The namespace <namespace> has no Pipeline <name>.`; status phrase only: `pipeline '<name>' not found` |
| TriggerTemplate missing (`trigger_template_not_found`) | `The namespace <namespace> has no TriggerTemplate <template>. A platform administrator adds the TriggerTemplate.`; status phrase only: `pipeline '<name>' references a TriggerTemplate that does not exist` |
| Malformed TriggerTemplate label (`malformed_trigger_template_label`) | `The Pipeline <name> has a TriggerTemplate label that is not a valid name. A platform administrator corrects the label.`; status phrase only: `pipeline '<name>' has malformed TriggerTemplate label` |
| Another reason (`permission_denied`, `invalid_input`, a reason krci does not know) | The Portal message as is                               |
| Platform rejection (400/408/409/422/429), no reason | `platform rejected request: <Portal message or HTTP status phrase>`                   |
| RBAC denied, no reason                      | `permission denied`                                                                           |
| Portal upstream 502/503/504, no reason      | `upstream service unavailable: <Portal message or HTTP status phrase>`                        |
| Portal upstream 500, no reason              | `upstream service unavailable: <text>`, `<text>` as for another status in [Error envelope](#error-envelope) |
| Duplicate / malformed `--param` / `--label` | `duplicate parameter '<k>'` / `parameter must be key=value` / `parameter key must not be empty`, and the same with `label` |
| `--dry-run` with `-o table`                 | `--dry-run cannot use -o table (use -o json or -o yaml)`                                      |
| `-o yaml` without `--dry-run`               | `-o yaml requires --dry-run`                                                                  |
| Unknown `-o`                                | `unknown output format: <format> (use 'json', 'yaml', or 'table')`                            |

Rejected flags (`--param` / `--label` errors, `-o` errors) are reported on stderr only; no envelope.

## `krci pipelinerun rerun <name>`

Envelope verb. One call of the rerun route of the KubeRocketCI API,
`POST /rest/v1/pipelineruns/{name}/reruns` (since API contract 4.2.0): the
Source run is `name` in the path; `namespace` (the namespace of the command),
`params` (the `--param` pairs, only when given) and `dryRun` (only with
`--dry-run`) are the body. `data` is the `pipelineRun` object of the answer, the
run the Portal created: the [PipelineRun object](#pipelinerun-object) of
`pipelinerun list`, with `rerunOf` set to the Source run. After a
`rerun_superseded` answer krci sends one more call, the read of the Source run.

### Success envelope

```json
{
  "schemaVersion": "1",
  "data": {
    "name": "r-build-my-app-main-f9x8y-k3m4",
    "namespace": "edp",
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
    "rerunOf": "build-my-app-main-f9x8y",
    "autoDeploy": false,
    "versions": null,
    "origin": "live",
    "portalUrl": "https://portal.example.com/c/in-cluster/cicd/pipelineruns/edp/r-build-my-app-main-f9x8y-k3m4"
  }
}
```

### Dry-run envelope (-o json)

`data` carries the manifest of the new run as a parsed JSON object, as for
[`pipelinerun start`](#krci-pipelinerun-start). Default and `-o yaml` modes
emit the same manifest as YAML.

### Error envelope

An error after the flags and the argument are validated prints the envelope
with the message only; `reason` and `requestId` are not printed.

```json
{
  "schemaVersion": "1",
  "error": { "message": "The namespace edp has no PipelineRun ghost. The list call gives the PipelineRun names." }
}
```

### Common messages

All errors exit `1`. Every reason, also one that krci does not know, gives the
Portal message as is; krci adds a hint after one space for
`managed_param_override` and for `rerun_superseded` of a Build run. A Portal
that sends only the HTTP status phrase as the message gives a krci text built
from the Source run name. The tables of reasons and texts:
[pipelinerun.md](pipelinerun.md#rerun-errors).

| Condition                                   | Message                                                                                       |
| ------------------------------------------- | --------------------------------------------------------------------------------------------- |
| `managed_param_override`                    | `<Portal message> krci pipelinerun start sets any parameter.`                                 |
| `rerun_superseded` of a Build run           | `<Portal message> Start a new Build run with krci project build.`                             |
| Another reason (`param_not_declared`, `pipelinerun_not_found`, `pipeline_not_found`, `branch_not_found`, `project_not_found`, `build_in_progress`, `deploy_in_progress`, `rerun_superseded` of another run, `branch_not_ready`, `branch_stale`, `permission_denied`, a reason krci does not know) | The Portal message as is |
| 404 with no reason                          | `pipeline run '<name>' not found`                                                             |
| A Portal before API contract 4.2.0 (route missing) | `portal has no endpoint for this command (Route POST:/rest/v1/pipelineruns/<name>/reruns not found); upgrade the portal` |
| Duplicate / malformed `--param`             | `duplicate parameter '<k>'` / `parameter must be key=value` / `parameter key must not be empty` |
| `--dry-run` with `-o table`                 | `--dry-run cannot use -o table (use -o json or -o yaml)`                                      |
| `-o yaml` without `--dry-run`               | `-o yaml requires --dry-run`                                                                  |
| Unknown `-o`                                | `unknown output format: <format> (use 'json', 'yaml', or 'table')`                            |

Rejected flags (`--param` errors, `-o` errors) are reported on stderr only; no envelope.

## `krci pipelinerun stop <name>...`

Bare object, no envelope. krci sends one stop call of the KubeRocketCI API
(`PATCH /rest/v1/pipelineruns/{name}`, state `stopped`) for each name, with
the namespace of the command. `results` holds the answer of each call
unchanged, unknown fields included, in the order of the names; krci counts
`summary`.

```json
{
  "results": [
    {
      "namespace": "ns",
      "name": "build-my-app-main-r1n2g",
      "result": "stopping"
    },
    {
      "namespace": "ns",
      "name": "review-my-app-main-s1a2b",
      "result": "skipped",
      "reason": "already_done"
    }
  ],
  "summary": {
    "stopping": 1,
    "skipped": 1,
    "failed": 0
  }
}
```

| Field | Value |
|---|---|
| `results[].namespace`, `results[].name` | The run reference |
| `results[].result` | `stopping`: the stop is sent; `skipped`: nothing to stop; `failed`: the stop did not happen |
| `results[].reason` | `already_done`, `already_stopping`, `not_found`, `forbidden` or `error`; absent, not `null`, when none applies |
| `summary` | The count of each `result` |

Rules:

- The exit code is `1` when `summary.failed` is more than `0`: stdout has the
  answer, stderr
  `Error: <n> of <m> pipeline runs failed to stop`. `stopping` and `skipped`
  exit `0`.
- A run that ended, a run in the run history only and a run that does not
  exist give `skipped`. A wrong name or namespace thus exits `0` with reason
  `not_found`.
- A repeated name gives one result and one call.
- No permission to stop a run gives `failed` with reason `forbidden` in a `200`
  answer.
- 1 to 100 names; more than 100 fail before any call:
  `at most 100 pipeline run names, got <n>`.
- Each name is checked before the calls: a DNS-1123 subdomain, lowercase
  letters, digits, `-` and `.`, at most 253 characters.
- The calls go one at a time, in the order of the names; a `failed` result
  does not stop the next call.
- An error answer of the call of one run (such as `400`, `403` or `500`, a
  `200` that is not JSON) gives that run
  `{"namespace": "<namespace of the command>", "name": "<name>", "result":
  "failed", "reason": "error"}`; the next call goes on.
- A `401`, the route-missing `404` of the Portal web server, a call that got no
  HTTP answer (connection error, timeout) or an interrupt ends the command:
  stdout is empty, stderr has the error, no later name is sent. The runs of the
  calls before may be stopping.


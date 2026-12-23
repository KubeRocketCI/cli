# Upgrading `krci`

Changes of `krci` that a user or a script sees, by release. `CHANGELOG.md` lists
every commit of a tag; this guide lists what a script or a user must change.

## Unreleased

### All commands

- Changed: krci pins KubeRocketCI API contract 4.11.0. `auth status` with
  `KRCI_TOKEN`, or with a stored token whose claims cannot be read, refuses a
  Portal of API contract 4 with a minor version below 11: `portal API contract
  4.10.0 is older than krci API contract 4.11.0; upgrade the portal to API
  contract 4.11.0 or later`. No other command and no stored session checks the
  version. Upgrade krci together with the Portal. The `auth status` messages
  name `krci API contract 4.11.0`.

## v0.27.0

### `pipelinerun list`

- Changed: a `--deployment` or `--env` that does not exist exits `1` with the
  message of the Portal, not `0` with an empty `items`. An environment with no
  run still exits `0`.
- Changed: `--project` with `--type deploy` or `--type clean` is a usage error
  before any request. Use `--deployment` and `--env`; find them with `krci
  project deployments <project>`.

### `project deployments`

- Changed: a project that does not exist exits `1`, not `0` with empty `rows`.
  A project of no deployment still exits `0`.

### `sonar issues`

- Changed: a project, `--branch` or `--pr` that SonarQube does not know exits
  `1`, not `0` with empty `issues`. No matching issue still exits `0`.

## v0.26.0

### All commands

- Changed: krci pins KubeRocketCI API contract 4.10.0. No KubeRocketCI release
  serves API contract 4.x. `auth status`
  with `KRCI_TOKEN`, or with a stored token whose claims cannot be read,
  refuses a Portal of API contract 3.x; a krci release of API contract 3.x
  refuses a Portal of API contract 4.x the same way. It also refuses a Portal
  of API contract 4 with a minor version below 10: `portal API contract 4.9.0
  is older than krci API contract 4.10.0; upgrade the portal to API contract
  4.10.0 or later`. A newer minor version and any patch version pass. No other
  command and no stored session checks the version. Upgrade krci together with
  the Portal. The `auth status` messages name `krci API contract 4.10.0`.

### `version`

- Changed: `krci version` prints two more lines, `krci API contract: <version>`
  and `portal API contract: <version>`. The first line is unchanged; a script
  that reads the whole output must read the first line.
- Added: `-o json`. `data` has `version`, `commit`, `built`, `contractVersion`
  (krci), `portalContractVersion` and `portalContractError`.
- Changed: with a portal URL and a token (the stored session or `KRCI_TOKEN`),
  the command makes one call of `GET /rest/v1/config`; an expired session is
  refreshed first. It exits `0` also without them or without an answer. See
  [json-schemas.md](json-schemas.md#krci-version).

### `env deploy`

- Added: `krci env deploy <deployment> <env> --version <project>=<version>`
  starts a Deploy run of the environment with one Version for each Project of
  the deployment, and prints the new run as `project build` does. `--version`
  is repeatable and required. `--custom-values <project>=true|false` is
  repeatable and sets the custom values of a Project that has a `--version`.
  `--dry-run` prints the manifest of the run and creates nothing. It makes one
  call of `POST /rest/v1/deployments/{deployment}/environments/{environment}/deploys`
  and takes `-o`. The route needs API contract 4.10.0; an older Portal answers
  `portal has no endpoint for this command (Route
  POST:/rest/v1/deployments/<deployment>/environments/<env>/deploys not
  found); upgrade the portal`.
- Added: a value without `=`, a Project named twice and a custom-values value
  that is not `true` or `false` are usage errors before any request. The
  Portal reasons `permission_denied`, `deployment_not_found`,
  `environment_not_found`, `version_not_found`, `deploy_in_progress`,
  `deploy_template_not_found`, `deploy_template_misconfigured`,
  `project_version_missing`, `project_not_in_deployment` and `invalid_input`
  print the message of the Portal. Find the Versions with `krci env projects`
  and `krci project versions`; follow the run with `krci pipelinerun get
  <name> --wait`. See [env.md](env.md#env-deploy) and
  [json-schemas.md](json-schemas.md#krci-env-deploy-deployment-env).

### `branch find`

- Added: `krci branch find <git-branch>` finds the Branches of every Project
  of the namespace that have the Git branch name, each with `lastBuildRun`:
  the newest Build run of the Branch. It makes one call of `GET
  /rest/v1/branches` and takes `--limit`, `--cursor` and `-o`. The route needs
  API contract 4.9.0; an older Portal answers `portal has no endpoint for this
  command (Route GET:/rest/v1/branches?name=<git-branch> not found); upgrade
  the portal`. See [branch.md](branch.md#branch-find) and
  [json-schemas.md](json-schemas.md#krci-branch-find-git-branch).

### `pipelinerun get`, `pipelinerun list`, `pipelinerun start`, `project build`

- Added: the JSON object of a run has the fields `rerunOf` (the name of the
  immediate Source run of a Rerun, else `null`), `autoDeploy` (`true` for a
  Deploy run that AutoDeploy starts), `versions` (the Versions that a
  Deploy run requests, else `null`) and `gitTag` (the Git tag that a Build run
  recorded, else `null`). `rerunOf` needs a Portal of API contract 4.1.0 or
  later, `autoDeploy` and `versions` 4.6.0 or later, `gitTag` 4.9.0 or later;
  for a Portal that does not send them krci prints `null`, `false`, `null` and
  `null`. A script that checks the object against a closed field list must
  accept the four fields. See
  [json-schemas.md](json-schemas.md#pipelinerun-object).
- Added: `pipelinerun get` prints the line `Git tag` after `Commit` when the
  run has a `gitTag`, none otherwise. The `list` table is unchanged.
- Added: `pipelinerun get` prints the line `Rerun of` with the name of the
  Source run when `rerunOf` is set, none otherwise. The `list` table is
  unchanged.
- Added: `pipelinerun get` prints the line `AutoDeploy` (`yes` or `no`) for a
  Deploy run, and the block `Versions` (project, version, custom values) when
  `versions` is not `null`. The `list` table is unchanged.

### `env projects`

- Changed: `env projects <deployment> <env>` makes one call of
  `GET /rest/v1/deployments/{deployment}/environments/{environment}/projects`
  and no longer reads the Stages, the CDPipeline and the Argo CD Applications
  through the resource routes. The route needs API contract 4.5.0; an older
  Portal answers `portal has no endpoint for this command (Route
  GET:/rest/v1/deployments/<deployment>/environments/<env>/projects not
  found); upgrade the portal`. The command sends the namespace as `namespace`.
- Changed: each entry of `data.projects` is a row of the route, with every
  field the route sends: `project`, `deployed`, `deployedVersion`, `health`,
  `sync`, `customValues`, `imageDigest`, `versionSource`, `latestVersion`,
  `stableVersion`, `operation`, `conditions`, `ingressUrls`, `argocdUrl`,
  `deployedAt`. The envelope `{schemaVersion, data: {projects}}` is the same.
  A script that reads the removed fields must change; see
  [json-schemas.md](json-schemas.md#krci-env-projects-deployment-env).
- Removed: `name` (now `project`), `status` (now `health`), `version` (now
  `deployedVersion`), `valuesOverride` (now `customValues`) and `imageTag`,
  which has no replacement. `health` and `sync` keep the case of Argo CD:
  `Healthy` and `OutOfSync`, not `healthy` and `outofsync`.
- Added: `deployed`, `versionSource`, `latestVersion` and `stableVersion`. A
  project that was never deployed has `deployed: false` and `deployedVersion:
  null`, not the placeholder `NaN`.
- Changed: `projects` is in the order of the Portal; krci no longer sorts it.
- Changed: the table has the columns `PROJECT`, `DEPLOYED_VERSION`, `HEALTH`,
  `SYNC`, `LATEST` and `STABLE`, not `PROJECT`, `STATUS`, `SYNC`, `VERSION`,
  `IMAGE_SHA` and `INGRESS`. The `Conditions` block is the same.
- Changed: a missing deployment or environment prints the message of the
  Portal, e.g. `The Deployment my-pipeline has no Environment wat.`, not
  `environment "wat" not found in deployment "my-pipeline"`; the old text is
  the message of an answer with no reason. The exit codes are the same.
  See [env.md](env.md#env-projects).

### `pipelinerun rerun`

- Added: `pipelinerun rerun <name>` (flags `--param`, `--dry-run`, `-o`, and
  the namespace flag): one call of `POST /rest/v1/pipelineruns/{name}/reruns`
  that runs the Source run again. The output is the one of `pipelinerun start`:
  the created run as a table or in the `-o json` envelope, or the manifest with
  `--dry-run`. An error after the flags and the argument are validated prints
  the error envelope with the message only on stdout under `-o json`; a rejected
  flag or argument prints nothing on stdout. Every failure exits `1`. The route
  exists since API contract 4.2.0; a Portal before it answers route-not-found:
  `portal has no endpoint for this command (Route POST:/rest/v1/pipelineruns/<name>/reruns not found); upgrade the portal`.
  After a `rerun_superseded` answer krci sends one more call, the read of the
  Source run, to add the hint `Start a new Build run with krci project build.`
  to the message of a Build run. See
  [pipelinerun.md](pipelinerun.md#pipelinerun-rerun) and
  [json-schemas.md](json-schemas.md#krci-pipelinerun-rerun-name).

## v0.25.0

### All commands

- Changed: krci pins KubeRocketCI API contract 3.1.0. A Portal of API contract
  3.0.0 serves every command but `branch create`. The `auth status` messages
  name `krci API contract 3.1.0`.
- Changed: an error answer that the messages of
  [Error envelope](json-schemas.md#error-envelope) show with its body, a `500`
  included, shows the `error.message` of a Portal error envelope, else the HTTP
  status phrase: `upstream service unavailable: Internal Server Error`,
  `portal returned HTTP 500: Internal Server Error`. Before: the body as is,
  `{"error":{...}}`. A body that is not the envelope is shown as before.

### `branch create`

- Added: `branch create <project> <name>` (flags `--from-commit`,
  `--build-pipeline`, `--review-pipeline`): one call of
  `POST /rest/v1/projects/{project}/branches`. `-o json` prints the API answer
  unchanged, the Branch object of `branch get`; an error after the flags and
  arguments are validated prints the error envelope
  `{"schemaVersion":"1","error":{"message":…,"reason":…,"requestId":…}}` on
  stdout, `reason` and `requestId` only when the Portal answer gives them. A
  rejected flag or argument prints nothing on stdout. The command does not
  wait: read the branch with `branch get` until `available` is `true`. A second
  create of one name exits `1` with `reason` `branch_exists`. See
  [branch.md](branch.md#branch-create) and
  [Error envelope](json-schemas.md#error-envelope).

## v0.24.0

### All commands

- Changed: krci pins KubeRocketCI API contract 3.0.0: KubeRocketCI 3.17 or
  later. A Portal of API contract 2.x or 1.x has no route for
  `pipelinerun start`, `pipelinerun stop`, `project build`, `sca` and `sonar`:
  `portal has no endpoint for this command (...); upgrade the portal`. Use krci
  v0.23.0 or earlier with such a Portal.
- Changed: `auth status` with `KRCI_TOKEN`, on a Portal of API contract 2.x or
  with no `contractVersion`, names the Portal releases: `upgrade the portal to
  API contract 3.x (KubeRocketCI 3.17 or later, krci-portal 0.11.0 or later)`;
  see [auth.md](auth.md#exit-codes).

### `pipelinerun start`

- Changed: one call of `POST /rest/v1/pipelineruns`, answered `201`. The JSON
  output is unchanged.

### `pipelinerun stop`

- Changed: one call of `PATCH /rest/v1/pipelineruns/{name}` for each name, a
  repeated name once, one call at a time in the order of the names. A `failed`
  run does not stop the others. `results` holds the answer of each call in the
  order of the names; krci counts `summary`. The JSON shape is unchanged.
- Changed: a name may have dots (a DNS-1123 subdomain). Before:
  `<name> "my.run" must be a valid DNS-1123 name: lowercase alphanumeric and '-', no dots`.
- Changed: more than 100 names fails before any call with
  `at most 100 pipeline run names, got <n>`. Before: the API message
  ``The input is not valid. `runs` must have 100 or fewer items.``
- Changed: an error answer of the call of one run (such as `500` or `403`)
  gives that run `failed` with reason `error`, and the next call goes on; the
  command exits `1`. Before: one call for all names, and an error answer
  printed nothing.
- Changed: a `401`, a route-missing `404` (`portal has no endpoint for this
  command (...); upgrade the portal`) and a call that got no HTTP answer
  (connection error, timeout) end the command with that error and no output.

### `project build`

- Changed: one call of `POST /rest/v1/projects/{project}/branches/{branch}/builds`.
  Without `--branch`, krci reads the project first and builds its
  `defaultBranch`: two calls.
- Changed: without `--branch`, a project with no default branch fails with
  `project 'my-app' has no default branch; pass --branch`, and a missing
  project with the message of `project get`. Before: the reason
  `branch_not_specified` of the Portal.
- Changed: the krci text of a branch reason names the branch, also without
  `--branch`: `branch 'main' of project 'my-app' not found`. Before:
  `the default branch of project 'my-app' not found`.
- Changed: `--branch .` and `--branch ..` fail before any call:
  `--branch must not be "." or ".."`.

### `sca get`, `sca components`, `sca findings`

- Changed: without `--branch`, krci reads the Project (`GET /rest/v1/projects/{project}`,
  in the namespace of the command) and sends its `spec.defaultBranch`: two
  calls. Before, one call, and the Portal read the default branch. With
  `--branch`: one call.
- Changed: `--namespace` sets the namespace of that Project read.
- Changed: without `--branch`, a Project with no `spec.defaultBranch` fails with
  `project my-app has no spec.defaultBranch configured — pass --branch explicitly`.
- Changed: `--branch .` and `--branch ..` fail before any call:
  `--branch must not be "." or ".."`.
- Changed: a `502`, `503` or `504` of the Project read, without `--branch`,
  prints `upstream service unavailable: <message>`, without the prefix
  `upstream unavailable (dependency-track): `.
- Unchanged: the JSON output and the not-found message.

### `sca list`, `sca components`

- Changed (breaking): `--page-size` takes 1 to 100. A value from 101 to 500
  fails before any call: `--page-size must be between 1 and 100`. Before: krci
  accepted up to 500 and the Portal lowered a value above 100 to 100.

### `sca list`, `sonar list`, `sonar get`, `sonar gate`, `sonar issues`

- Changed: the routes moved to `/rest/v1/sca/projects` and
  `/rest/v1/sonar/projects[/{projectKey}[/quality-gate|/issues]]`. The output
  and the flags are unchanged.

## v0.23.0

### `project build`

- Changed: an error with a reason tag that `project build` knows shows the
  Portal message, which names the objects and the namespace, then the krci
  hint of the reason, on stderr and in the `-o json` error output. Before,
  krci built its own text from the request, e.g.
  `project 'my-app' not found`; now
  `The namespace krci has no Project my-app.` Hints:
  - `branch_not_specified`: `Pass --branch.`
  - `branch_not_ready`: `Check: krci project get <project>`
  - `build_in_progress`: `Check: krci pipelinerun list --project <project> --status running`;
    before, the Portal message with no hint.
  - `managed_param_override`: `krci pipelinerun start sets any parameter.`
  - `gitlab_ci_not_supported`: `Start the build from the Portal.`

  A Portal that sends only the HTTP status phrase as the message gives the
  krci text as before. See [project.md](project.md#build-errors).

### `pipelinerun start`

- Changed: `pipeline_not_found`, `trigger_template_not_found` and
  `malformed_trigger_template_label` show the Portal message, on stderr and
  in the `-o json` error output. Before, krci built its own text from the
  pipeline name, e.g. `pipeline 'foo-build' not found`; now
  `The namespace edp has no Pipeline foo-build.` A Portal that sends only the
  HTTP status phrase as the message gives the krci text as before.

## v0.22.0

All JSON changes below are in one release, with no alias.

### All commands

- Changed: krci pins KubeRocketCI API contract 2.6.0. No KubeRocketCI release
  serves API contract 2.x. What KubeRocketCI 3.15 and 3.16 answer:
  [Portal version](../README.md#portal-version).
- Added: global flag `--namespace`, short `-n`: the namespace of the command,
  over `KRCI_NAMESPACE` and `namespace` in `config.yaml`. Every command that
  sends or reads in a namespace uses it; `sonar` and `sca` send none. It is not
  saved. With `--namespace`, no configured namespace is needed. See
  [Namespace](../README.md#namespace).
- Changed: an error answer of the API with a reason tag shows the message of
  the API as is, on stderr and in the `-o json` error output, also for a tag
  that krci does not know. Before, a 404 with an unknown tag showed as
  `project '<name>' not found` or `pipeline '<name>' not found`, and other
  statuses with an unknown tag showed a generic message.
- Changed: `namespace not configured` names `--namespace` as one way to set it.
- Changed: a `KRCI_NAMESPACE` or `namespace` in `config.yaml` that is not a
  namespace name fails before the first Portal call:
  `configured namespace "<namespace>" is not a valid namespace: <rule>`.
- Changed: `project list`, `branch list`, `deployment list` and `env list`
  read one page with one call: `--limit` (1 to 100, default 50, sent as given;
  the API refuses another value) and `--cursor` (the `nextCursor` of the
  `-o json` output; an empty value or a value that starts with `-` is refused).
  The table prints `No <objects> found` for an empty list, and a note on
  stderr when more exist.
- Changed: a deployment or environment name is checked before the Portal
  call: lowercase letters, digits and `-`, starting and ending with a letter
  or digit, at most 63 characters. Applies to `deployment get`, `env list`,
  `get`, `projects`, `pods`, `events`, and to `pipelinerun list` with
  `--deployment`, `--env`, `--project` and `--type`. A longer name exits `1`
  with `<deployment> is not a valid deployment name: use at most 63
  characters` (the placeholder and noun of the argument or flag) and nothing
  on stdout. Before, a name of up to 253 characters went to the Portal;
  `--project` and `--type` took any value.

### `auth status`

- Added: with `KRCI_TOKEN`, or a stored token whose claims cannot be read,
  `auth status` checks the API contract version of the Portal: the same major
  version as krci passes. Another major version, no `contractVersion`, or a
  value that is not `major.minor.patch` exits `1` with a message that names
  the side to upgrade; see [auth.md](auth.md#exit-codes). A stored
  session with readable claims, `auth login` and every other command get no
  version check.

### `project list`

- Changed: one call of the Projects route. `-o json` prints the API answer
  unchanged: field order, `null` fields and unknown fields are kept.
- JSON:
  - Changed: an array becomes an object with `items` (the Projects, sorted by
    name) and `nextCursor`. With no `--limit`, a page holds at most 50
    Projects; before, the list held every Codebase. A script that needs all
    Projects passes `nextCursor` to `--cursor` until it is `null`.
  - Added: `defaultBranch`, `ciTool`, `versioningType`, `message`,
    `portalUrl`.
  - Changed: `type`, `language`, `buildTool`, `gitServer` and `status` are
    `null` for a missing value; before, `""`. `framework` and `gitUrl` are
    always present, `null` for a missing value; before, left out.
- Added: flags `--type`, `--search`, `--limit`, `--cursor`.
- Changed: the table shows the default branch, the CI tool and the
  versioning type.

### `project get`

- Changed: one call of the Projects route. `-o json` prints the API answer
  unchanged: the Project object of `project list`, with the same field
  changes.
- Changed: `<name>` is checked before the call, with the rule of the other
  project commands: lowercase letters, digits and `-`, at most 253
  characters. Before, any name went to the Portal.
- Changed: an unknown project shows the message of the API,
  `The namespace <namespace> has no Project <name>.`; before,
  `project "<name>" not found`.
- Changed: the table shows the default branch, the CI tool, the versioning
  type, the message and the Portal URL.

### `branch list` and `branch get`

- Added: `branch list <project>` (flags `--limit`, `--cursor`) and
  `branch get <project> <branch>`: the Branches of a Project, one call of the
  API each. `-o json` prints the API answer unchanged. `<branch>` is the Git
  branch name, a slash included. See [branch.md](branch.md).

### `deployment list`

- Changed: one call of the Deployments route. `-o json` prints the API answer
  unchanged: field order, `null` fields and unknown fields are kept.
- JSON:
  - Changed: an array becomes an object with `items` and `nextCursor`.
  - Renamed: `applications` → `projects`; `stages` → `environments`, the
    environment names in promotion order; `detailedMessage` → `message`.
  - Added: `portalUrl`.
  - Changed: `description` and `message` are always present, `null` when
    empty; `status` can be `null`.
- Added: flags `--limit`, `--cursor`.
- Changed: the table has the columns `NAME`, `PROJECTS`, `ENVIRONMENTS`,
  `STATUS`, `AVAILABLE`.

### `deployment get`

- Changed: one call of the Deployments route. `-o json` prints the API answer
  unchanged: the Deployment object of `deployment list`.
- JSON:
  - Renamed: `applications` → `projects`; `detailedMessage` → `message`.
  - Changed: `stages`, a list of environment objects, becomes `environments`,
    the environment names in promotion order.
  - Removed: the environment fields (`order`, `triggerType`, `qualityGates`,
    `namespace`, `clusterName`, `description`, `status`, `detailedMessage`,
    `available`); `env get` reads them.
  - Added: `portalUrl`.
  - Changed: `description` and `message` are always present, `null` when
    empty; `status` can be `null`.
- Changed: an unknown deployment shows the message of the API,
  `The namespace <namespace> has no Deployment <name>.`; before,
  `deployment "<name>" not found`.
- Changed: the table shows `Projects`, `Environments` and `Portal URL`, and no
  environments table or `Messages` block.

### `env list`

- Changed: one call of the Environments route for one deployment:
  `env list <deployment>`. Removed: flags `--deployment` and `--cluster`.
  Added: flags `--limit`, `--cursor`.
- Changed: `-o json` prints the API answer unchanged, with no envelope; an
  error prints nothing on stdout.
- JSON:
  - Removed: the envelope `schemaVersion` and `data`.
  - Renamed: `data.stages` → `items`. Added: `nextCursor`.
  - Changed: the list holds one deployment, in the order of its
    environments; before, every deployment, sorted by deployment, then order.
  - Each item is the Environment object of `env get`: Renamed: `env` →
    `name`. Added: `deployPipeline`, `cleanPipeline`, `qualityGates`,
    `message`, `available`, `portalUrl`.
  - Changed: `status`, `cluster`, `namespace` and `triggerType`, before
    always a string, can be `null`.

### `env get`

- Changed: one call of the Environments route. `-o json` prints the API answer
  unchanged, with no envelope; an error prints nothing on stdout.
- JSON:
  - Removed: the envelope `schemaVersion` and `data`.
  - Renamed: `env` → `name`; `detailedMessage` → `message`.
  - Moved: `infrastructure.cluster`, `infrastructure.namespace`,
    `infrastructure.triggerType`, `infrastructure.deployPipeline`,
    `infrastructure.cleanPipeline` → the top level, same names.
  - Renamed in `qualityGates[]`: `stepName` → `name`, `autotestName` →
    `autotestProject`, `branchName` → `autotestBranch`.
  - Removed: `description`.
  - Moved: `projects` → `env projects`.
  - Added: `available`, `portalUrl`.
  - Changed: `status`, `cluster`, `namespace`, `triggerType` and
    `deployPipeline`, before always a string, can be `null`.
- Changed: an unknown deployment or environment shows the message of the API,
  e.g. `The Deployment my-pipeline has no Environment prod.`

### `env projects`

- Added: `env projects <deployment> <env>`, the `projects` list that `env get`
  showed, with the same fields, in the envelope:
  `{"schemaVersion":"1","data":{"projects":[...]}}`. It reads through the
  resource routes, in `--namespace`, else the configured namespace.

### `pipelinerun start`

- JSON:
  - Changed: `data` is the run the Portal created, the
    [PipelineRun object](json-schemas.md#pipelinerun-object) of
    `pipelinerun list`. Removed: `pr`, `started`, `duration`; the object has
    `changeNumber`, `startTime` and `completionTime`. A field with no value is
    `null`; before, `""`.
- Changed: the table has the `pipelinerun list` columns: `PR` becomes
  `CHANGE`.

### `pipelinerun stop`

- Added: `pipelinerun stop <name>...`: stops 1 to 100 pipeline runs with one
  call. `-o json` prints the API answer unchanged: `results` (`namespace`,
  `name`, `result`, `reason`) and `summary`. Exit `1` when a run failed to
  stop; `stopping` and `skipped` exit `0`. See
  [pipelinerun.md](pipelinerun.md#pipelinerun-stop).

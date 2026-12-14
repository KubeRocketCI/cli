# Changelog

Changes of `krci` that a user or a script sees. Release notes of each tag
list the commits on GitHub.

## Unreleased

All JSON changes below are in one release, with no alias.

### All commands

- Changed: krci pins KubeRocketCI API contract 2.6.0.
- Added: global flag `--namespace`, short `-n`: the namespace of the command.
  It is not saved. With `--namespace`, no configured namespace is needed. See
  [Namespace](README.md#namespace).
- Changed: `project list`, `project get`, `project build`, `deployment list`,
  `deployment get`, `env list`, `env get`, `pipelinerun list`, `get`, `logs`
  and `start` send no `namespace` with no `--namespace`, and the Portal
  default namespace applies; `branch list`, `branch get` and
  `pipelinerun stop` do the same. Before, they read in the configured
  namespace (`KRCI_NAMESPACE` or `namespace` in `config.yaml`). To keep a
  namespace that is not the Portal default, pass `--namespace`.
  `project deployments`, `project versions`, `env projects`, `env pods` and
  `env events` read in `--namespace`, else the configured namespace.
- Changed: an error answer of the API with a reason tag shows the message of
  the API as is, on stderr and in the `-o json` error output, also for a tag
  that krci does not know. Before, a 404 with an unknown tag showed as
  `project '<name>' not found` or `pipeline '<name>' not found`, and other
  statuses with an unknown tag showed a generic message.
- Changed: `namespace not configured` names `--namespace` as one way to set it.
- Changed: `project list`, `branch list`, `deployment list` and `env list`
  read one page with one call: `--limit` (1 to 100, default 50, sent as given;
  the API refuses another value) and `--cursor` (the `nextCursor` of the
  `-o json` output; an empty value or a value that starts with `-` is refused).
  The table prints `No <objects> found` for an empty list, and a note on
  stderr when more exist.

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
  branch name, a slash included. See [docs/branch.md](docs/branch.md).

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

### `pipelinerun stop`

- Added: `pipelinerun stop <name>...`: stops 1 to 100 pipeline runs with one
  call. `-o json` prints the API answer unchanged: `results` (`namespace`,
  `name`, `result`, `reason`) and `summary`. Exit `1` when a run failed to
  stop; `stopping` and `skipped` exit `0`. See
  [docs/pipelinerun.md](docs/pipelinerun.md#pipelinerun-stop).

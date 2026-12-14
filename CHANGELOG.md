# Changelog

Changes of `krci` that a user or a script sees. Release notes of each tag
list the commits on GitHub.

## Unreleased

### Added

- Global flag `--namespace`, short `-n`: the namespace of the command. It is
  not saved. See [Namespace](README.md#namespace).
- `pipelinerun stop <name>...`: stops 1 to 100 pipeline runs with one call.
  `-o json` prints the answer of the API: `results` (`namespace`, `name`,
  `result`, `reason`) and `summary`. Exit `1` when a run failed to stop;
  `stopping` and `skipped` exit `0`. See
  [docs/pipelinerun.md](docs/pipelinerun.md#pipelinerun-stop).
- `branch list <project>` (flags `--limit`, `--cursor`) and
  `branch get <project> <branch>`: the Branches of a Project, one call of the
  API each; `-o json` is the API answer as is. `<branch>` is the Git branch
  name, a slash included. See [docs/branch.md](docs/branch.md).

### Changed

- krci pins KubeRocketCI API contract 2.6.0.
- `pipelinerun list`, `get`, `logs`, `start` and `project build` send no
  `namespace` with no `--namespace`, and the Portal default namespace applies.
  Before, they sent the configured namespace (`KRCI_NAMESPACE` or `namespace`
  in `config.yaml`). To keep a namespace that is not the Portal default, pass
  `--namespace`.
- An error answer of the API with a reason tag shows the message of the API as
  is, on stderr and in the `-o json` error output, also for a tag that krci
  does not know. Before, a 404 with an unknown tag showed as
  `project '<name>' not found` or `pipeline '<name>' not found`, and other
  statuses with an unknown tag showed a generic message.
- `namespace not configured` names `--namespace` as one way to set it. With
  `--namespace`, no configured namespace is needed.

### `env list`, `env get` and `env projects`

- Added: `env projects <deployment> <env>`, the `projects` list that
  `env get` showed, with the same fields, in the envelope:
  `{"schemaVersion":"1","data":{"projects":[...]}}`. It reads through the
  resource routes, in `--namespace`, else the configured namespace.
- Changed: `env list <deployment>` and `env get <deployment> <env>` are one call
  of the Environments routes each. The JSON output is the API answer with no
  envelope; an error prints nothing on stdout. With no `--namespace` they send
  no namespace, and the Portal default applies. An API error shows its message,
  e.g. `The Deployment my-pipeline has no Environment prod.`
- Changed: `env list` takes the deployment as a required argument and has
  `--limit` and `--cursor`. Removed: `--deployment` and `--cluster`.
- `env list` JSON: `data.stages` becomes `items`, with `nextCursor`. Each item
  is the Environment object of `env get`. The list holds one deployment, in
  the order of its environments; before, it held every deployment, sorted by
  deployment, then order.
- `env get` JSON, and each `env list` item:
  - Renamed: `env` → `name`; `detailedMessage` → `message`.
  - Moved: `infrastructure.cluster`, `infrastructure.namespace`,
    `infrastructure.triggerType`, `infrastructure.deployPipeline`,
    `infrastructure.cleanPipeline` → the top level, same names.
  - Renamed in `qualityGates[]`: `stepName` → `name`, `autotestName` →
    `autotestProject`, `branchName` → `autotestBranch`.
  - Removed: `description`. Moved: `projects` → `env projects`.
  - Added: `available`, `portalUrl`; in `env list` items also
    `deployPipeline`, `cleanPipeline`, `qualityGates`, `message`.
  - `status`, `cluster`, `namespace`, `triggerType` and `deployPipeline`, before
    always a string, can now be `null`.

### `project list` and `project get`

- Changed: `project list` and `project get` read the Projects routes of the
  KubeRocketCI API, one call each, and print its answer unchanged. They send
  `--namespace` as `namespace`; with no `--namespace` they send none, and the
  Portal default namespace applies. Before, they read in the configured
  namespace.
  - `project list` JSON: an array becomes an object with `items` (the
    Projects, sorted by name) and `nextCursor`.
  - `project list` returns at most 50 Projects with no `--limit`, at most
    100 with it; before, every Codebase. A script that needs all Projects
    passes `nextCursor` to `--cursor` until it is `null`.
  - New fields of each Project: `defaultBranch`, `ciTool`, `versioningType`,
    `message`, `portalUrl`.
  - `type`, `language`, `buildTool`, `gitServer` and `status`: `null` for a
    missing value, before `""`. `framework` and `gitUrl`: always present,
    `null` for a missing value; before, left out.
  - New flags of `project list`: `--type`, `--search`, `--limit`,
    `--cursor`.
  - `project get` rejects a name that is empty, `.` or `..` before the
    call.
  - `-o` is checked before the call.
  - Errors show the message of the API, such as
    `The namespace ns has no Project my-app.`, before `project "my-app" not
    found`. A 401 shows `authentication required: unauthorized: please run
    'krci auth login'`, with no `listing projects:` or `getting project`
    context.
  - The table output shows the default branch, the CI tool and the
    versioning type; `project get` also shows the message and the Portal
    URL.

### `deployment list` and `deployment get`

- Each is one call of a Deployments route of the API; `-o json` prints the
  JSON value of the API answer with no change: field order, `null` fields and
  unknown fields are kept. They need a Portal with the Deployments routes.
- JSON fields, `deployment list` items and `deployment get`:
  - `applications` is renamed `projects`.
  - `stages` is renamed `environments`: the environment names in promotion
    order. `deployment get` no longer lists the environment objects (`order`,
    `triggerType`, `qualityGates`, `namespace`, `clusterName`, `description`,
    `status`, `detailedMessage`, `available`); `krci env get` reads them.
  - `detailedMessage` is renamed `message`.
  - New field `portalUrl`: the link to the deployment page of the Portal.
  - `description` and `message` are always present, `null` when empty;
    `status` can be `null`.
- `deployment list -o json` is an object with `items` and `nextCursor`, not an
  array. New flags `--limit` (1 to 100, default 50) and `--cursor`: the list
  is one page.
- With no `--namespace`, they send no `namespace`, and the Portal default
  namespace applies. Before, they read in the configured namespace
  (`KRCI_NAMESPACE` or `namespace` in `config.yaml`).
- An unknown deployment shows the message of the API,
  `The namespace <namespace> has no Deployment <name>.`; before,
  `deployment "<name>" not found`.
- `-o` is checked before the Portal call.
- Table: `deployment list` has the columns `NAME`, `PROJECTS`,
  `ENVIRONMENTS`, `STATUS`, `AVAILABLE`. `deployment get` shows `Projects`,
  `Environments` and `Portal URL`, and no environments table or `Messages`
  block.

# `krci env` — e2e test cases

Covers the `env` command group (alias `e`) and its subcommands `list`
(alias `ls`), `get`, `projects`, `pods`, `events` and `deploy`. Source: `pkg/cmd/env/`,
`pkg/cmd/internal/discovery/`, and `docs/json-schemas.md`.

The `env` group surfaces KRCI `Stage` resources as user-facing
"environments". `list` takes a deployment and returns its environments in
order, the answer of the Environments route with no envelope. `get` takes two
positionals (`<deployment> <env>`) and returns one Environment object, also
with no envelope. `projects` takes the same positionals and returns the
deployed state of each project: deployed version, health, sync, latest and
stable version.
`pods` and `events` take the same positionals and read the namespace of an
environment on the cluster the Portal runs on.
`deploy` starts a Deploy run; every `deploy` row against the Portal uses `--dry-run`
or fails before a run exists, so no row creates a PipelineRun.

Every row is a self-contained contract a Haiku agent can execute. See
`../runner.md` for the agent brief and the **expect grammar** reference.

## Placeholders resolved per run

| Placeholder            | Meaning                                                                                              | Example         |
|------------------------|------------------------------------------------------------------------------------------------------|-----------------|
| `{{DEPLOYMENT_OK}}`    | A deployment (CDPipeline) that exists and has at least one Stage in the configured namespace.        | `tekton`        |
| `{{ENV_OK}}`           | A `Stage.spec.name` that exists under `{{DEPLOYMENT_OK}}` (e.g. `dev`, `stage`, `prod`, `qa`).       | `dev`           |
| `{{ENV_MULTI_INGRESS}}` | An env on `{{DEPLOYMENT_OK}}` with a project whose JSON row has **>=2 ingress URLs**.                | `dev`           |
| `{{DEPLOYMENT_MISSING}}` | A deployment name that does NOT exist in the cluster.                                              | `does-not-exist`|
| `{{ENV_MISSING}}`      | An env name that does NOT exist on `{{DEPLOYMENT_OK}}`.                                              | `nope`          |
| `{{PROJECT_DEPLOYED}}` | A project (Codebase) registered in `{{DEPLOYMENT_OK}}.spec.applications` with a real Application.   | `krci-portal`   |
| `{{DEPLOYMENT_LOCAL}}` | A deployment with an env on the cluster the Portal runs on (`Stage.spec.clusterName` = `in-cluster`). | `tekton`       |
| `{{ENV_LOCAL}}`        | That env of `{{DEPLOYMENT_LOCAL}}`; its namespace has at least one pod.                              | `dev`           |
| `{{DEPLOYMENT_REMOTE}}` | A deployment with an env on another cluster (`Stage.spec.clusterName` is not `in-cluster`).         | `tekton`        |
| `{{ENV_REMOTE}}`       | That env of `{{DEPLOYMENT_REMOTE}}`.                                                                 | `prod`          |
| `{{NAMESPACE_OTHER}}`  | A namespace with no deployment `{{DEPLOYMENT_OK}}`.                                                  | `team-b`        |
| `{{DEPLOY_VERSION_FLAGS}}` | One `--version <project>=<version>` flag for each Project of `{{DEPLOYMENT_OK}}`, each with a Version that exists in `{{ENV_OK}}`. | `--version payments-api=1.4.2` |

The orchestrator fills these; the table never hard-codes them.

---

## 1. Help & discovery (env: `offline`)

Fast, idempotent, no portal — these are the first line of defence.

| ID       | Command                          | Env     | Setup | Expect                                                                                                                                  |
|----------|----------------------------------|---------|-------|-----------------------------------------------------------------------------------------------------------------------------------------|
| ENV-H-01 | `krci env --help`                | offline | —     | `exit=0; stdout~/Inspect KRCI environments/; stdout~/^Aliases:$/; stdout~/^\s+env, e$/; stdout~/^\s+list\s/; stdout~/^\s+get\s/; stdout~/^\s+projects\s/; stdout~/^\s+pods\s/; stdout~/^\s+events\s/` |
| ENV-H-02 | `krci e --help`                  | offline | —     | `exit=0; stdout~/Inspect KRCI environments/`                                                                                            |
| ENV-H-03 | `krci env list --help`           | offline | —     | `exit=0; stdout~/^\s+krci env list <deployment> \[flags\]$/; stdout~/--limit int/; stdout~/--cursor string/; stdout~/-o, --output string/; stdout!~/--deployment/; stdout!~/--cluster/; stdout~/^Aliases:$/; stdout~/^\s+list, ls$/` |
| ENV-H-04 | `krci env ls --help`             | offline | —     | `exit=0; stdout~/List the environments of one deployment/`                                                                              |
| ENV-H-05 | `krci env get --help`            | offline | —     | `exit=0; stdout~/^Usage:$/; stdout~/^\s+krci env get <deployment> <env> \[flags\]$/; stdout~/-o, --output string/; stdout!~/--pr/`     |
| ENV-H-06 | `krci env`                       | offline | —     | `exit=0; stdout~/^Available Commands:$/; stdout~/^\s+list\s/; stdout~/^\s+get\s/; stdout~/^\s+projects\s/; stdout~/^\s+pods\s/; stdout~/^\s+events\s/` |
| ENV-H-07 | `krci env pods --help`           | offline | —     | `exit=0; stdout~/^Usage:$/; stdout~/^\s+krci env pods <deployment> <env> \[flags\]$/; stdout~/-o, --output string/; stdout~/reads only the cluster it runs on/` |
| ENV-H-08 | `krci env events --help`         | offline | —     | `exit=0; stdout~/^\s+krci env events <deployment> <env> \[flags\]$/; stdout~/--pod string/; stdout~/--warnings/; stdout~/-o, --output string/; stdout~/one hour by default/` |
| ENV-H-09 | `krci env projects --help`       | offline | —     | `exit=0; stdout~/^\s+krci env projects <deployment> <env> \[flags\]$/; stdout~/-o, --output string/; stdout~/deployed state/` |
| ENV-H-10 | `krci env deploy --help`         | offline | —     | `exit=0; stdout~/^\s+krci env deploy <deployment> <env> \[flags\]$/; stdout~/--version stringArray/; stdout~/--custom-values stringArray/; stdout~/--dry-run/; stdout~/-o, --output string/; stdout~/krci env projects/; stdout~/krci project versions/; stdout~/krci pipelinerun get/` |

## 2. Argument validation (env: `offline`)

Wrong shape of invocation must fail fast with a helpful message and a
non-zero exit. Catches DNS-1123, output-format, and arg-count regressions.

| ID       | Command                                              | Env     | Setup | Expect                                                                  |
|----------|------------------------------------------------------|---------|-------|-------------------------------------------------------------------------|
| ENV-V-01 | `krci env get`                                       | offline | —     | `exit=1; stderr~/requires a deployment and an env/`                     |
| ENV-V-02 | `krci env get only-one`                              | offline | —     | `exit=1; stderr~/requires a deployment and an env/`                     |
| ENV-V-03 | `krci env get a b c`                                 | offline | —     | `exit=1; stderr~/requires a deployment and an env/`                     |
| ENV-V-04 | `krci env get BAD_NAME prod`                         | offline | —     | `exit=1; stderr~/<deployment> is not a valid deployment name/`         |
| ENV-V-05 | `krci env get my-pipeline Bad_Env`                   | offline | —     | `exit=1; stderr~/<env> is not a valid environment name/`                |
| ENV-V-06 | `krci env list Bad_Name`                             | offline | —     | `exit=1; stderr~/<deployment> is not a valid deployment name/`         |
| ENV-V-07 | `krci env list`                                      | offline | —     | `exit=1; stderr~/requires a deployment/`                                |
| ENV-V-08 | `krci env list my-pipeline -o yaml`                  | offline | —     | `exit=1; stderr~/unknown output format/`                                |
| ENV-V-09 | `krci env get my-pipeline prod -o yaml`              | offline | —     | `exit=1; stderr~/unknown output format/`                                |
| ENV-V-10 | `krci env list my-pipeline --unknown-flag`           | offline | —     | `exit=1; stderr~/unknown flag: --unknown-flag/`                         |
| ENV-V-11 | `krci env get --unknown-flag a b`                    | offline | —     | `exit=1; stderr~/unknown flag: --unknown-flag/`                         |
| ENV-V-12 | `krci env list my-pipeline stray-positional`         | offline | —     | `exit=1; stderr~/requires a deployment/`                                |
| ENV-V-13 | `krci env list my-pipeline --cursor --limit 5`       | offline | —     | `exit=1; stderr~/flag needs an argument: --cursor/`                     |
| ENV-V-14 | `krci env list my-pipeline --deployment x`           | offline | —     | `exit=1; stderr~/unknown flag: --deployment/`                           |
| ENV-V-15 | `krci env pods only-one`                             | offline | —     | `exit=1; stderr~/requires a deployment and an env/`                     |
| ENV-V-16 | `krci env events my-pipeline dev --pod Bad_Pod`      | offline | —     | `exit=1; stderr~/--pod must be a valid DNS-1123 name/`                 |
| ENV-V-17 | `krci env events my-pipeline dev --pod --warnings`   | offline | —     | `exit=1; stderr~/flag needs an argument: --pod/`                        |
| ENV-V-18 | `krci env get $(printf 'd%.0s' $(seq 64)) dev -o json` | offline | —   | `exit=1; stdout_empty; stderr~/<deployment> is not a valid deployment name: use at most 63 characters/` |
| ENV-V-19 | `krci env get my-pipeline $(printf 'e%.0s' $(seq 64))` | offline | —   | `exit=1; stderr~/<env> is not a valid environment name: use at most 63 characters/`                  |
| ENV-V-20 | `krci env list $(printf 'd%.0s' $(seq 64))`          | offline | —     | `exit=1; stderr~/<deployment> is not a valid deployment name: use at most 63 characters/`           |
| ENV-V-21 | `krci env pods $(printf 'd%.0s' $(seq 64)) dev`      | offline | —     | `exit=1; stderr~/<deployment> is not a valid deployment name: use at most 63 characters/`           |
| ENV-V-22 | `krci env pods my-pipeline $(printf 'e%.0s' $(seq 64))` | offline | —  | `exit=1; stderr~/<env> is not a valid environment name: use at most 63 characters/`                  |
| ENV-V-23 | `krci env events $(printf 'd%.0s' $(seq 64)) dev`    | offline | —     | `exit=1; stderr~/<deployment> is not a valid deployment name: use at most 63 characters/`           |
| ENV-V-24 | `krci env events my-pipeline $(printf 'e%.0s' $(seq 64))` | offline | — | `exit=1; stderr~/<env> is not a valid environment name: use at most 63 characters/`                  |
| ENV-V-25 | `krci env list my-pipeline --cursor ""`              | offline | —     | `exit=1; stderr~/--cursor/`                                             |
| ENV-V-26 | `krci env projects only-one`                         | offline | —     | `exit=1; stderr~/requires a deployment and an env/`                     |
| ENV-V-27 | `krci env deploy only-one --version a=1`             | offline | —     | `exit=1; stderr~/requires a deployment and an env/`                     |
| ENV-V-28 | `krci env deploy my-pipeline dev`                    | offline | —     | `exit=1; stderr~/--version is required/`                                |
| ENV-V-29 | `krci env deploy my-pipeline dev --version my-app`   | offline | —     | `exit=1; stderr~/must be <project>=<version>/`                          |
| ENV-V-30 | `krci env deploy my-pipeline dev --version my-app=1 --version my-app=2` | offline | — | `exit=1; stderr~/names the project my-app twice/`                  |
| ENV-V-31 | `krci env deploy my-pipeline dev --version my-app=1 --custom-values my-app=yes` | offline | — | `exit=1; stderr~/the value must be true or false/`    |
| ENV-V-32 | `krci env deploy my-pipeline dev --version my-app=1 --custom-values my-lib=true` | offline | — | `exit=1; stderr~/names the project my-lib, which has no --version/` |
| ENV-V-33 | `krci env deploy my-pipeline dev --version my-app=1 -o table --dry-run` | offline | — | `exit=1; stderr~/--dry-run cannot use -o table/`             |
| ENV-V-34 | `krci env deploy Bad_Name dev --version my-app=1`    | offline | —     | `exit=1; stderr~/<deployment> is not a valid deployment name/`          |

## 3. `list` — happy paths (env: `portal`)

Requires `krci auth status` → Authenticated. The JSON output is the answer of
the Environments route: `items` and `nextCursor`, no envelope.

| ID       | Command                                                     | Env    | Setup                              | Expect                                                                                                                 |
|----------|-------------------------------------------------------------|--------|------------------------------------|------------------------------------------------------------------------------------------------------------------------|
| ENV-L-01 | `krci env list {{DEPLOYMENT_OK}}`                           | portal | DEPLOYMENT_OK has environments     | `exit=0; stdout~/^ENV/; stdout~/ORDER/; stdout~/CLUSTER/; stdout~/NAMESPACE/; stdout~/TRIGGER/; stdout~/DEPLOY/; stdout~/GATES/; stdout~/STATUS/; stdout~/AVAILABLE/` |
| ENV-L-02 | `krci env list {{DEPLOYMENT_OK}} -o json`                   | portal | DEPLOYMENT_OK has environments     | `exit=0; stdout_json.items.0.deployment={{DEPLOYMENT_OK}}; stdout_json.nextCursor:exists; stdout!~/schemaVersion/`   |
| ENV-L-03 | `krci env list {{DEPLOYMENT_OK}} --limit 1 -o json`         | portal | DEPLOYMENT_OK has >=2 environments | `exit=0; stdout_json.items:len=1; stdout_json.items.0.order:exists`                                                    |
| ENV-L-04 | `krci env list {{DEPLOYMENT_OK}} --limit 101`               | portal | —                                  | `exit=1; stderr~/must be 100 or less/; stdout_empty`                                                                  |
| ENV-L-07 | `krci env ls {{DEPLOYMENT_OK}} -o json`                     | portal | DEPLOYMENT_OK has environments     | `exit=0; stdout_json.items:exists`                                                                                     |

## 4. `list` — JSON shape (env: `portal`)

Verifies every documented field is present on the first item.

| ID       | Command                                    | Env    | Setup                          | Expect                                                                                                                                                                                    |
|----------|--------------------------------------------|--------|--------------------------------|-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| ENV-J-01 | `krci env list {{DEPLOYMENT_OK}} -o json`  | portal | DEPLOYMENT_OK has environments | `exit=0; stdout_json.items.0.name:exists; stdout_json.items.0.deployment:exists; stdout_json.items.0.order:exists; stdout_json.items.0.cluster:exists; stdout_json.items.0.namespace:exists; stdout_json.items.0.triggerType:exists; stdout_json.items.0.deployPipeline:exists; stdout_json.items.0.cleanPipeline:exists; stdout_json.items.0.qualityGates:exists; stdout_json.items.0.status:exists; stdout_json.items.0.message:exists; stdout_json.items.0.available:exists; stdout_json.items.0.portalUrl:exists` |

## 5. `get` and `projects` — happy paths (env: `portal`)

| ID       | Command                                                       | Env    | Setup                        | Expect                                                                                                                                              |
|----------|---------------------------------------------------------------|--------|------------------------------|-----------------------------------------------------------------------------------------------------------------------------------------------------|
| ENV-G-01 | `krci env get {{DEPLOYMENT_OK}} {{ENV_OK}}`                   | portal | env exists                   | `exit=0; stdout~/^Environment:/; stdout~/^Deployment:/; stdout~/^Status:/; stdout~/^Cluster:/; stdout~/^Deploy Pipeline:/; stdout~/^Quality Gates \([0-9]+\)/; stdout!~/^Projects/` |
| ENV-G-02 | `krci env get {{DEPLOYMENT_OK}} {{ENV_OK}} -o json`           | portal | env exists                   | `exit=0; stdout_json.deployment={{DEPLOYMENT_OK}}; stdout_json.name={{ENV_OK}}; stdout_json.qualityGates:exists; stdout_json.portalUrl:exists; stdout!~/schemaVersion/; stdout!~/"projects"/` |
| ENV-G-03 | `krci env projects {{DEPLOYMENT_OK}} {{ENV_OK}} -o json`      | portal | env exists with >=1 project  | `exit=0; stdout_json.schemaVersion=1; stdout_json.data.projects.0.project:exists; stdout_json.data.projects.0.ingressUrls:exists`                      |
| ENV-G-04 | `krci env get {{DEPLOYMENT_OK}} {{ENV_OK}} -o json`           | portal | env exists                   | `exit=0; stdout_json.cluster:exists; stdout_json.namespace:exists; stdout_json.triggerType:exists; stdout_json.deployPipeline:exists; stdout_json.cleanPipeline:exists` |
| ENV-G-05 | `krci env projects {{DEPLOYMENT_OK}} {{ENV_OK}} -o json`      | portal | env exists with >=1 project  | `exit=0; stdout_json.data.projects.0.conditions:exists; stdout_json.data.projects.0.operation:exists`                                              |

## 6. `projects` — table and rows (env: `portal`)

Verifies the table columns, which no longer include the image digest and the
ingress URLs, and that the JSON rows carry the ingress URLs.

| ID       | Command                                                            | Env    | Setup                                | Expect                                                                                                                                |
|----------|--------------------------------------------------------------------|--------|--------------------------------------|---------------------------------------------------------------------------------------------------------------------------------------|
| ENV-T-01 | `krci env projects {{DEPLOYMENT_OK}} {{ENV_OK}}`                   | portal | env has projects                     | `exit=0; stdout~/PROJECT/; stdout~/DEPLOYED_VERSION/; stdout~/HEALTH/; stdout~/SYNC/; stdout~/LATEST/; stdout~/STABLE/; stdout!~/IMAGE_SHA/; stdout!~/INGRESS/` |
| ENV-T-02 | `krci env projects {{DEPLOYMENT_OK}} {{ENV_MULTI_INGRESS}} -o json` | portal | project with >=2 ingress URLs       | `exit=0; stdout_json.data.projects.0.ingressUrls:exists`                                                                              |
| ENV-T-03 | `krci env projects {{DEPLOYMENT_OK}} {{ENV_OK}} -o json`           | portal | project deployed                     | `exit=0; stdout_json.data.projects.0.deployed:exists; stdout_json.data.projects.0.health:exists`                                                                                   |

## 7. Not-found errors (env: `portal`)

`list`, `get` and `projects` print the message of the API on stderr. Under
`-o json`, `projects` also prints the error envelope on stdout.

| ID       | Command                                                            | Env    | Setup                              | Expect                                                                                                              |
|----------|--------------------------------------------------------------------|--------|------------------------------------|---------------------------------------------------------------------------------------------------------------------|
| ENV-E-01 | `krci env get {{DEPLOYMENT_MISSING}} {{ENV_OK}}`                   | portal | deployment absent                  | `exit=1; stderr~/has no Deployment {{DEPLOYMENT_MISSING}}/`                                                         |
| ENV-E-02 | `krci env get {{DEPLOYMENT_OK}} {{ENV_MISSING}} -o json`           | portal | env absent on deployment           | `exit=1; stdout_empty; stderr~/has no Environment {{ENV_MISSING}}/`                                                |
| ENV-E-03 | `krci env projects {{DEPLOYMENT_MISSING}} {{ENV_OK}} -o json`      | portal | —                                  | `exit=1; stdout_json.schemaVersion=1; stdout_json.error.message:exists; stderr~/has no Deployment {{DEPLOYMENT_MISSING}}/` |
| ENV-E-04 | `krci env projects {{DEPLOYMENT_OK}} {{ENV_MISSING}}`              | portal | —                                  | `exit=1; stderr~/has no Environment {{ENV_MISSING}}/`                                                              |
| ENV-E-05 | `krci env list {{DEPLOYMENT_MISSING}}`                             | portal | deployment absent                  | `exit=1; stderr~/has no Deployment {{DEPLOYMENT_MISSING}}/; stdout_empty`                                          |
| ENV-E-06 | `krci env list {{DEPLOYMENT_OK}} -n {{NAMESPACE_OTHER}}`           | portal | DEPLOYMENT_OK not in NAMESPACE_OTHER | `exit=1; stderr~/The namespace {{NAMESPACE_OTHER}} has no Deployment {{DEPLOYMENT_OK}}/`                       |
| ENV-E-07 | `KRCI_NAMESPACE={{NAMESPACE_OTHER}} krci env list {{DEPLOYMENT_OK}}` | portal | DEPLOYMENT_OK not in NAMESPACE_OTHER; no `-n` | `exit=1; stderr~/The namespace {{NAMESPACE_OTHER}} has no Deployment {{DEPLOYMENT_OK}}/` |

## 8. `pods` (env: `portal`)

The pods of an environment on the Portal's own cluster. The JSON row
asserts the documented shape of a pod and of its first container.

| ID       | Command                                                    | Env    | Setup                                 | Expect                                                                                                                                  |
|----------|------------------------------------------------------------|--------|---------------------------------------|-----------------------------------------------------------------------------------------------------------------------------------------|
| ENV-P-01 | `krci env pods {{DEPLOYMENT_LOCAL}} {{ENV_LOCAL}}`         | portal | namespace has >=1 pod                 | `exit=0; stdout~/^POD/; stdout~/PROJECT/; stdout~/STATUS/; stdout~/READY/; stdout~/RESTARTS/; stdout~/CREATED/; stdout~/[0-9]+\/[0-9]+/` |
| ENV-P-02 | `krci env pods {{DEPLOYMENT_LOCAL}} {{ENV_LOCAL}} -o json` | portal | first pod by name reports a container | `exit=0; stdout_json.schemaVersion=1; stdout_json.data.deployment={{DEPLOYMENT_LOCAL}}; stdout_json.data.env={{ENV_LOCAL}}; stdout_json.data.cluster:exists; stdout_json.data.namespace:exists; stdout_json.data.pods.0.name:exists; stdout_json.data.pods.0.project:exists; stdout_json.data.pods.0.status:exists; stdout_json.data.pods.0.phase:exists; stdout_json.data.pods.0.readyContainers:exists; stdout_json.data.pods.0.totalContainers:exists; stdout_json.data.pods.0.restarts:exists; stdout_json.data.pods.0.lastRestartAt:exists; stdout_json.data.pods.0.owner:exists; stdout_json.data.pods.0.conditions:exists; stdout_json.data.pods.0.containers.0.name:exists; stdout_json.data.pods.0.containers.0.state:exists; stdout_json.data.pods.0.containers.0.image:exists; stdout_json.data.pods.0.containers.0.imageID:exists; stdout_json.data.pods.0.containers.0.sidecar:exists; stdout_json.data.pods.0.containers.0.exitCode:exists; stdout_json.data.pods.0.containers.0.lastTermination:exists` |

## 9. `events` (env: `portal`)

The Kubernetes events of the same environment. Kubernetes keeps an event for
one hour by default, so a row that needs an event says so under Setup.

| ID        | Command                                                                        | Env    | Setup                   | Expect                                                                                                            |
|-----------|--------------------------------------------------------------------------------|--------|-------------------------|-------------------------------------------------------------------------------------------------------------------|
| ENV-EV-01 | `krci env events {{DEPLOYMENT_LOCAL}} {{ENV_LOCAL}}`                           | portal | env exists              | `exit=0; stdout~/^FIRST_SEEN/; stdout~/LAST_SEEN/; stdout~/TYPE/; stdout~/REASON/; stdout~/OBJECT/; stdout~/COUNT/; stdout~/MESSAGE/` |
| ENV-EV-02 | `krci env events {{DEPLOYMENT_LOCAL}} {{ENV_LOCAL}} -o json`                   | portal | namespace has >=1 event | `exit=0; stdout_json.schemaVersion=1; stdout_json.data.deployment={{DEPLOYMENT_LOCAL}}; stdout_json.data.env={{ENV_LOCAL}}; stdout_json.data.namespace:exists; stdout_json.data.events.0.type:exists; stdout_json.data.events.0.reason:exists; stdout_json.data.events.0.message:exists; stdout_json.data.events.0.involvedObject.kind:exists; stdout_json.data.events.0.involvedObject.name:exists; stdout_json.data.events.0.count:exists; stdout_json.data.events.0.firstSeen:exists; stdout_json.data.events.0.lastSeen:exists; stdout_json.data.events.0.source:exists` |
| ENV-EV-03 | `krci env events {{DEPLOYMENT_LOCAL}} {{ENV_LOCAL}} --warnings -o json`        | portal | env exists              | `exit=0; stdout_json.data.events:exists; stdout!~/"type": "Normal"/`                                              |
| ENV-EV-04 | `krci env events {{DEPLOYMENT_LOCAL}} {{ENV_LOCAL}} --pod no-such-pod -o json` | portal | no pod of that name     | `exit=0; stdout_json.data.events:len=0`                                                                           |
| ENV-EV-05 | `krci env events {{DEPLOYMENT_LOCAL}} {{ENV_LOCAL}} --pod no-such-pod`         | portal | no pod of that name     | `exit=0; stderr~/No events found in namespace /`                                                                  |

## 10. `pods` and `events` — refusals (env: `portal`)

A missing deployment or env is exit `1`; `pods` and `events` name it in their
own text (`projects` shows the Portal message, see section 7). An environment on another
cluster is exit `1` with a message that names the cluster; under `-o json`
the error envelope is on stdout.

| ID        | Command                                                        | Env    | Setup                    | Expect                                                                                                                                                 |
|-----------|----------------------------------------------------------------|--------|--------------------------|--------------------------------------------------------------------------------------------------------------------------------------------------------|
| ENV-PE-01 | `krci env pods {{DEPLOYMENT_MISSING}} {{ENV_OK}}`              | portal | deployment absent        | `exit=1; stderr~/deployment "{{DEPLOYMENT_MISSING}}" not found/; stdout_empty`                                                                         |
| ENV-PE-02 | `krci env events {{DEPLOYMENT_OK}} {{ENV_MISSING}} -o json`    | portal | env absent on deployment | `exit=1; stdout_json.schemaVersion=1; stdout_json.error.message:exists; stderr~/environment "{{ENV_MISSING}}" not found in deployment "{{DEPLOYMENT_OK}}"/`    |
| ENV-PE-03 | `krci env pods {{DEPLOYMENT_REMOTE}} {{ENV_REMOTE}}`           | portal | env on another cluster   | `exit=1; stderr~/environment "{{ENV_REMOTE}}" of deployment "{{DEPLOYMENT_REMOTE}}" runs on cluster/; stderr~/only on its own cluster/; stdout_empty` |
| ENV-PE-04 | `krci env events {{DEPLOYMENT_REMOTE}} {{ENV_REMOTE}} -o json` | portal | env on another cluster   | `exit=1; stdout_json.schemaVersion=1; stdout_json.error.message:exists`                                                                                |

## 11. `deploy` — dry runs and refusals (env: `portal`)

Every row carries `--dry-run` or is refused before a run exists. `--dry-run`
prints the manifest of the Deploy run as YAML, or in the JSON envelope under
`-o json`; it checks the Deployment, the Environment and the Versions, and
creates nothing. The Portal message is on stderr, also under `-o json`, where
stdout holds the error envelope.

| ID        | Command                                                                                        | Env    | Setup                               | Expect                                                                                                                  |
|-----------|------------------------------------------------------------------------------------------------|--------|-------------------------------------|-------------------------------------------------------------------------------------------------------------------------|
| ENV-D-01  | `krci env deploy {{DEPLOYMENT_OK}} {{ENV_OK}} {{DEPLOY_VERSION_FLAGS}} --dry-run`             | portal | DEPLOY_VERSION_FLAGS valid          | `exit=0; stdout~/^kind: PipelineRun$/; stdout~/APPLICATIONS_PAYLOAD/; stdout~/app.edp.epam.com\/pipelinetype: deploy/` |
| ENV-D-02  | `krci env deploy {{DEPLOYMENT_OK}} {{ENV_OK}} {{DEPLOY_VERSION_FLAGS}} --dry-run -o json`      | portal | DEPLOY_VERSION_FLAGS valid          | `exit=0; stdout_json.schemaVersion=1; stdout_json.data.kind=PipelineRun; stdout_json.data.spec.params:exists`          |
| ENV-D-03  | `krci env deploy {{DEPLOYMENT_MISSING}} {{ENV_OK}} {{DEPLOY_VERSION_FLAGS}} --dry-run`        | portal | deployment absent                   | `exit=1; stdout_empty; stderr~/has no Deployment {{DEPLOYMENT_MISSING}}/`                                              |
| ENV-D-04  | `krci env deploy {{DEPLOYMENT_OK}} {{ENV_MISSING}} {{DEPLOY_VERSION_FLAGS}} --dry-run`        | portal | env absent on deployment            | `exit=1; stdout_empty; stderr~/has no Environment {{ENV_MISSING}}/`                                                    |
| ENV-D-05  | `krci env deploy {{DEPLOYMENT_OK}} {{ENV_OK}} {{DEPLOY_VERSION_FLAGS}} --version no-such-project=1.0.0 --dry-run` | portal | DEPLOY_VERSION_FLAGS valid | `exit=1; stdout_empty; stderr~/does not deploy the Project no-such-project/`                                  |
| ENV-D-06  | `krci env deploy {{DEPLOYMENT_OK}} {{ENV_OK}} {{DEPLOY_VERSION_FLAGS}} --dry-run -n {{NAMESPACE_OTHER}}` | portal | DEPLOYMENT_OK not in NAMESPACE_OTHER | `exit=1; stderr~/The namespace {{NAMESPACE_OTHER}} has no Deployment {{DEPLOYMENT_OK}}/`                       |
| ENV-D-07  | `krci env deploy {{DEPLOYMENT_MISSING}} {{ENV_OK}} {{DEPLOY_VERSION_FLAGS}} --dry-run -o json` | portal | deployment absent                   | `exit=1; stdout_json.schemaVersion=1; stdout_json.error.message:exists; stderr~/has no Deployment {{DEPLOYMENT_MISSING}}/` |

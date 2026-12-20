# `krci env` — Environments (Stages)

Inspect KRCI environments — the `Stage` resources surfaced as
"environments" in the Portal — without leaving the terminal. Lists the
environments of one deployment in order or shows one environment: target
cluster and namespace, trigger type, Deploy and Clean pipelines, and quality
gates. Shows the deployed state of the projects of an environment: deployed
version, health, sync, and the latest and stable version. For an environment
on the cluster the Portal runs on, lists the pods of its namespace and the
Kubernetes events of that namespace.

**Alias:** `e`

## Subcommands

| Command                                     | Purpose                                                                |
|---------------------------------------------|------------------------------------------------------------------------|
| `env list <deployment>` (`ls`)              | The environments of one deployment, in order                           |
| `env get <deployment> <env>`                | One environment: target, pipelines, quality gates, status              |
| `env projects <deployment> <env>`           | The deployed state of the projects of one environment                  |
| `env pods <deployment> <env>`               | The pods of one environment, with the state of every container         |
| `env events <deployment> <env>`             | The Kubernetes events of one environment, newest first                 |

Every subcommand accepts `-o, --output` with `table` (default) or `json`.

`list`, `get` and `projects` need KubeRocketCI 3.17.1 or later; `pods` and
`events` also work on 3.15 and 3.16. What KubeRocketCI 3.15 and 3.16 answer:
[Portal version](../README.md#portal-version).

Every subcommand works in the namespace of the command: the namespace of the
deployments and environments. It is `--namespace` (`-n`), else
`KRCI_NAMESPACE`, else `namespace` in `config.yaml`. `list`, `get` and
`projects` send it as `namespace`; `pods` and `events` read in it. `pods` and `events`
read the target namespace of the environment, not this one. See
[Namespace](../README.md#namespace).

`<env>` everywhere refers to `Stage.spec.name` (the short user-facing
identifier `dev`, `stage`, `prod`, `qa`), not the compound K8s resource
name.

## `env list`

```bash
krci env list my-pipeline
```

```
ENV     ORDER  CLUSTER       NAMESPACE           TRIGGER  DEPLOY  CLEAN  GATES  STATUS   AVAILABLE
dev     0      in-cluster    my-pipeline-dev     Auto     deploy  clean  1      created  Yes
qa      1      in-cluster    my-pipeline-qa      Manual   deploy  -      1      created  Yes
prod    2      prod-cluster  my-pipeline-prod    Manual   deploy  -      2      failed   No

Messages (1):
  - prod: failed to serve handler: previous stage not found
```

One call of the KubeRocketCI API: the environments of the deployment, in
their order. `<deployment>` is required. On a terminal the `ENV` cell links to
the environment in the Portal. `Messages` lists the status message of each
environment that has one.

| Flag            | Purpose                                                                      |
|-----------------|------------------------------------------------------------------------------|
| `--limit`       | Maximum number of environments, 1 to 100 (default 50); sent as given         |
| `--cursor`      | The `nextCursor` of the `-o json` output, to read the next page; not empty   |
| `-o, --output`  | `table` (default) or `json`                                                  |

An empty list is success: `items: []`, exit `0`; the table view prints
`No environments found`. When more environments exist, a note on stderr says
so; the `nextCursor` of `-o json` reads the next page with `--cursor`.

### JSON

```bash
krci env list my-pipeline -o json
```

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
        { "type": "manual", "name": "dev-approval", "autotestProject": null, "autotestBranch": null }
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

The answer of the API with no change and no envelope. Field rules:
[Environment object](json-schemas.md#environment-object).

Scripting — the status of each environment:

```bash
krci env list my-pipeline -o json | jq -r '.items[] | "\(.name): \(.status)"'
```

## `env get`

```bash
krci env get my-pipeline prod
```

```
Environment:       prod
Deployment:        my-pipeline
Order:             2
Status:            created
Available:         Yes
Cluster:           in-cluster
Namespace:         my-pipeline-prod
Trigger Type:      Manual
Deploy Pipeline:   deploy-with-helm
Clean Pipeline:    clean-helm
Portal:            https://portal.example.com/c/in-cluster/cdpipelines/ns/my-pipeline/stages/prod

Quality Gates (2):
  - manual: stage-approval
  - autotests: smoke (autotests: smoke-tests, branch: main)
```

One call of the KubeRocketCI API. A `Message` line follows `Status` when the
environment reports a status message. A missing value shows as `-`.

`<deployment>` and `<env>` are **both positional and both required**. Each uses
lowercase letters, digits and `-`, starts and ends with a letter or digit, and
has at most 63 characters. Invalid input fails with exit `1` before contacting
the Portal: `<deployment> is not a valid deployment name: …` or
`<env> is not a valid environment name: …`.

### Errors

```bash
$ krci env get nope dev
Error: The namespace ns has no Deployment nope.

$ krci env get my-pipeline wat
Error: The Deployment my-pipeline has no Environment wat.
```

Both exit `1`; the message is the one of the API. `list` and `get` print no
JSON on an error, also under `-o json`.

### JSON

```bash
krci env get my-pipeline prod -o json
```

```json
{
  "name": "prod",
  "deployment": "my-pipeline",
  "order": 2,
  "cluster": "in-cluster",
  "namespace": "my-pipeline-prod",
  "triggerType": "Manual",
  "deployPipeline": "deploy-with-helm",
  "cleanPipeline": "clean-helm",
  "qualityGates": [
    { "type": "manual", "name": "stage-approval", "autotestProject": null, "autotestBranch": null },
    { "type": "autotests", "name": "smoke", "autotestProject": "smoke-tests", "autotestBranch": "main" }
  ],
  "status": "created",
  "message": null,
  "available": true,
  "portalUrl": "https://portal.example.com/c/in-cluster/cdpipelines/ns/my-pipeline/stages/prod"
}
```

The answer of the API with no change and no envelope. Field rules:
[Environment object](json-schemas.md#environment-object).

Scripting — the autotests gates of this env:

```bash
krci env get my-pipeline prod -o json |
  jq -r '.qualityGates[] | select(.type=="autotests") | "\(.name): \(.autotestProject)@\(.autotestBranch)"'
```

## `env projects`

```bash
krci env projects my-pipeline prod
```

```
Projects (3):
PROJECT   DEPLOYED_VERSION   HEALTH     SYNC        LATEST   STABLE
foo       1.2.0              Healthy    Synced      1.3.0    1.2.0
bar       2.0.1              Degraded   OutOfSync   2.0.1    -
baz       -                  -          -           0.1.0    -
```

The deployed state of the projects of one environment: one call of the
KubeRocketCI API, one row for each project of the deployment, in the order
of the API. The route needs API contract 4.5.0 or later; see
[Portal version](../README.md#portal-version). `<deployment>` and `<env>`
follow the rules of `env get`.

### Output blocks

1. **Projects table** — column order: `PROJECT`, `DEPLOYED_VERSION`,
   `HEALTH`, `SYNC`, `LATEST`, `STABLE`.
2. **Conditions** — printed only when a project carries an Argo CD condition
   or a sync operation that did not succeed:

   ```
   Conditions (2):
     - foo: ComparisonError: Failed to load live state: failed to get cluster info for "https://k8s.example.com": dial tcp: i/o timeout
     - foo: operation Error: ComparisonError: Failed to load target state
   ```

   This is where the reason behind an `Unknown` or `Degraded` health lives:
   an unreachable target cluster, a chart that fails to render, a
   `build/<version>` revision that does not exist. Multi-line messages are
   collapsed to one row.

Projects table semantics:

- **DEPLOYED_VERSION** — `deployedVersion`, the Version that Argo CD is told
  to run; `-` for a project that is not deployed
- **HEALTH** — `health`, as Argo CD reports it: `Healthy` (green),
  `Degraded` / `Missing` (red), `Progressing` (blue, same color as a running
  pipeline run); `-` when the project has no Argo CD application
- **SYNC** — `sync`, as Argo CD reports it: `Synced`, `OutOfSync`, `Unknown`;
  `-` when the project has no Argo CD application
- **LATEST** — `latestVersion`, the newest Version of the Version source: the
  Branch that the project is built from, or the Stable versions of the
  previous environment; `-` when the source has none
- **STABLE** — `stableVersion`, the newest Version that this environment
  promoted; `-` when it promoted none

The image digest, the ingress URLs, the Argo CD link, the Version source and
the custom values flag are in `-o json`.

### Errors

```bash
$ krci env projects nope dev
Error: The namespace ns has no Deployment nope.

$ krci env projects my-pipeline wat
Error: The Deployment my-pipeline has no Environment wat.
```

Both exit `1`; the message is the one of the API. An answer of 404 with no
reason reads `environment "wat" not found in deployment "my-pipeline"`. A
missing permission is exit `1` with the message of the API. Under `-o json` the
message is also written to stdout as
`{"schemaVersion":"1","error":{"message":"…"}}`.

### JSON envelope

```bash
krci env projects my-pipeline prod -o json
```

```json
{
  "schemaVersion": "1",
  "data": {
    "projects": [
      {
        "project": "foo",
        "deployed": true,
        "deployedVersion": "1.2.0",
        "health": "Healthy",
        "sync": "Synced",
        "customValues": false,
        "imageDigest": "sha256:abc12345...",
        "versionSource": { "branch": "main" },
        "latestVersion": "1.3.0",
        "stableVersion": "1.2.0",
        "operation": {
          "phase": "Succeeded",
          "message": "successfully synced (all tasks run)",
          "startedAt": "2026-04-25T07:59:40Z",
          "finishedAt": "2026-04-25T08:00:00Z"
        },
        "conditions": [],
        "ingressUrls": ["https://foo.prod.example.com"],
        "argocdUrl": "/applications/my-pipeline-prod-foo",
        "deployedAt": "2026-04-25T08:00:00Z"
      },
      {
        "project": "bar",
        "deployed": true,
        "deployedVersion": "2.0.1",
        "health": "Degraded",
        "sync": "OutOfSync",
        "customValues": true,
        "imageDigest": null,
        "versionSource": { "environment": "qa" },
        "latestVersion": "2.0.1",
        "stableVersion": null,
        "operation": null,
        "conditions": [
          {
            "type": "ComparisonError",
            "message": "Failed to load live state: failed to get cluster info for \"https://k8s.example.com\": dial tcp: i/o timeout",
            "lastTransitionTime": "2026-04-25T08:03:12Z"
          }
        ],
        "ingressUrls": [],
        "argocdUrl": "/applications/my-pipeline-prod-bar",
        "deployedAt": null
      },
      {
        "project": "baz",
        "deployed": false,
        "deployedVersion": null,
        "health": null,
        "sync": null,
        "customValues": false,
        "imageDigest": null,
        "versionSource": { "branch": "main" },
        "latestVersion": "0.1.0",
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

The rows are the rows of the API, with every field it sends. Field rules:
[json-schemas.md](json-schemas.md#krci-env-projects-deployment-env). A project
that was never deployed has `deployed: false` and `deployedVersion: null`.
`health` and `sync` keep the case of Argo CD.

### Scripting examples

```bash
# Projects that aren't healthy in this env
krci env projects my-pipeline prod -o json |
  jq -r '.data.projects[] | select(.health != "Healthy" and .health != null) | "\(.project): \(.health)"'

# Projects that are not deployed yet
krci env projects my-pipeline prod -o json |
  jq -r '.data.projects[] | select(.deployed | not) | .project'

# Projects that run an older Version than the latest of their source
krci env projects my-pipeline prod -o json |
  jq -r '.data.projects[] | select(.deployed and .latestVersion != .deployedVersion) | "\(.project): \(.deployedVersion) -> \(.latestVersion)"'

# All ingress URLs for one project in this env
krci env projects my-pipeline prod -o json |
  jq -r '.data.projects[] | select(.project=="foo") | .ingressUrls[]'

# Why is a project Unknown or Degraded? Argo CD conditions and the last operation
krci env projects my-pipeline prod -o json |
  jq -r '.data.projects[] | .project as $n | (.conditions[] | "\($n): \(.type): \(.message)"),
         (select(.operation != null and .operation.phase != "Succeeded") | "\($n): operation \(.operation.phase): \(.operation.message)")'
```

## `env pods`

```bash
krci env pods my-pipeline dev
```

```
POD                    PROJECT   STATUS             READY   RESTARTS     CREATED
bar-5d8f7c6b9d-abcde   bar       Running            1/1     0            2d ago
foo-6c9f7d9b8-x2x9k    foo       CrashLoopBackOff   0/1     7 (2m ago)   31m ago
seed-29857080-jm9bh    -         Completed          0/1     0            3h ago

Details (1):
  - foo-6c9f7d9b8-x2x9k/foo: waiting (CrashLoopBackOff): back-off 5m0s restarting failed container=foo; last termination: Error, exit 1
      image: registry.example.com/ns/foo:1.2.0@sha256:abc12345
```

Lists every pod in the namespace of the environment (`namespace` of
`env get`), sorted by name. This is where the reason behind a `Degraded`
or `Progressing` project of `env projects` shows: a crash loop, an image that
cannot be pulled, a pod that cannot be scheduled.

Columns:

- **PROJECT** — the project of the deployment whose name the pod carries in
  its `app.kubernetes.io/instance` label, the label the Portal reads to find
  the pods of an application; `-` for any other pod of the namespace
- **STATUS**, **READY** — the values `kubectl get pods` prints for the pod.
  On a TTY the status is green for a pod that runs with every container
  ready or has completed, red for a failed pod, yellow otherwise
- **RESTARTS** — the restart count `kubectl get pods` prints, followed by
  the time of the newest restart it counts
- **CREATED** — the pod's creation time, relative

### Details

The block below the table is printed only when a pod has something to add:

- one line per container that is not running ready, did not exit with `0`,
  or has been restarted: its state, the reason, a non-zero exit code, the
  message, and how its previous run ended; an init container is marked
  `(init)`, a sidecar `(sidecar)`. A second line names the image the
  container asks for and the short digest the kubelet pulled
- one line for a pod that carries its own `status.reason` or
  `status.message` (`Evicted`, `NodeLost`), with that reason and message
- for a pod that reports no container yet, one line per condition that
  holds it back, such as `PodScheduled False (Unschedulable)` with the
  scheduler's message

Multi-line messages are collapsed to one row.

### Limits

- The Portal reads the namespace with your session: you need the right to
  list pods there, otherwise the command fails with
  `listing pods in namespace "<namespace>": permission denied`.
- The Portal reads only the cluster it runs on, the one a Stage names
  `in-cluster`. An environment on another cluster is refused with exit `1`:

  ```bash
  $ krci env pods my-pipeline prod
  Error: environment "prod" of deployment "my-pipeline" runs on cluster "prod-cluster"; the Portal reads pods and events only on its own cluster
  ```

- Container logs are not part of the output. The `message` of a terminated
  container is its termination message, which most images leave empty.
- A missing deployment is reported as `deployment "<deployment>" not found`, a
  missing environment as `environment "<env>" not found in deployment
  "<deployment>"`.
- An empty namespace is success: `data.pods: []`, exit `0`, with
  `No pods found in namespace <namespace>.` to stderr in table mode.

### JSON envelope

```bash
krci env pods my-pipeline dev -o json
```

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

Field rules:

- `pods[]` is always an array, sorted by `name`.
- `status`, `readyContainers`, `totalContainers` and `restarts` are the
  `STATUS`, `READY` and `RESTARTS` values of `kubectl get pods`: a sidecar
  (an init container that restarts always) counts as a container. `phase`
  is the Kubernetes pod phase. `lastRestartAt` → the time of the newest
  restart `restarts` counts, `null` without one.
- `project` → `null` for a pod whose `app.kubernetes.io/instance` label is
  not the name of a project of the deployment.
- `createdAt` → the pod's creation time. `node` → `null` until the pod is
  scheduled. `owner` → the controller of the pod (a `ReplicaSet` for a
  Deployment, a `StatefulSet`, a `DaemonSet`, a `Job`), or its first owner
  when none is marked as the controller; `null` for a pod without owners.
- `reason`, `message` → the pod's own `status.reason` and `status.message`
  (`Evicted`, `NodeLost`), `null` when the pod sets none.
- `conditions[]` is always an array and carries only the conditions that
  hold the pod back: a condition that is not `True`, or a `DisruptionTarget`
  that is. `[]` for a healthy pod. `reason`, `message` and
  `lastTransitionTime` are `null` when Kubernetes omits them.
- `containers[]` is always an array: the containers the kubelet reported,
  init containers first (`init: true`), `[]` for a pod not yet scheduled.
  `sidecar: true` marks an init container with `restartPolicy: Always`,
  which runs beside the containers; `false` for every other container.
- `containers[].image` → the image the pod asks for. `imageID` → the
  `imageID` the container runtime reports, `null` until the image is
  present. `imageDigest` → the registry digest in it, the full `sha256:...`
  that `env projects` reports as `imageDigest` and `project versions` as
  `digest`; `null` when `imageID` names none. A bare `sha256:...` `imageID`
  is the image's local ID on the node (an image loaded onto the node, not
  pulled), not a registry digest. The Details line shows the short registry
  digest, else the short image ID.
- `containers[].state` is one of `waiting`, `running`, `terminated`.
  `reason` and `message` belong to a `waiting` or `terminated` state,
  `exitCode` and `finishedAt` to a `terminated` one, `startedAt` to a
  `running` or `terminated` one; each is `null` otherwise.
- `containers[].lastTermination` → how the previous run of a restarted
  container ended, `null` for a container that has not been restarted.
- The pod spec is not part of the output.

### Scripting examples

```bash
# Pods that are not fully ready, with the status kubectl would show
krci env pods my-pipeline dev -o json |
  jq -r '.data.pods[] | select(.readyContainers < .totalContainers) | "\(.name): \(.status)"'

# Why is each container of one project not running?
krci env pods my-pipeline dev -o json |
  jq -r '.data.pods[] | select(.project=="foo") | .name as $p | .containers[] |
         select(.state != "running") | "\($p)/\(.name): \(.state) \(.reason // "") \(.message // "")"'

# How did the previous run of every restarted container end?
krci env pods my-pipeline dev -o json |
  jq -r '.data.pods[] | .name as $p | .containers[] | select(.lastTermination != null) |
         "\($p)/\(.name): \(.lastTermination.reason // "-") exit \(.lastTermination.exitCode)"'

# The conditions that hold each pod back, such as why it is not scheduled
krci env pods my-pipeline dev -o json |
  jq -r '.data.pods[] | .name as $p | .conditions[] | "\($p): \(.type)=\(.status) \(.reason // ""): \(.message // "")"'
```

## `env events`

```bash
krci env events my-pipeline dev
```

```
FIRST_SEEN   LAST_SEEN   TYPE      REASON         OBJECT                      COUNT   MESSAGE
30m ago      2m ago      Warning   BackOff        Pod/foo-6c9f7d9b8-x2x9k     42      Back-off restarting failed container foo in pod foo-6c9f7d9b8-x2x9k
31m ago      4m ago      Normal    Pulled         Pod/foo-6c9f7d9b8-x2x9k     8       Container image "registry.example.com/ns/foo:1.2.0" already present on machine
31m ago      31m ago     Normal    Scheduled      Pod/foo-6c9f7d9b8-x2x9k     1       Successfully assigned my-pipeline-dev/foo-6c9f7d9b8-x2x9k to node-1
52m ago      40m ago     Warning   FailedCreate   ReplicaSet/bar-7b9c8d7f6c   3       pods "bar-7b9c8d7f6c-" is forbidden: exceeded quota
```

Lists the Kubernetes events in the namespace of the environment, newest
first by the time last seen: what the scheduler, the kubelet and the
controllers reported about its pods and workloads. Events about workloads
are listed with those about pods: a ReplicaSet that a quota stops from
creating its pod reports it here, while `env pods` shows no pod at all.

### Filters

```bash
# Only what went wrong
krci env events my-pipeline dev --warnings

# The events of one pod (take the name from `env pods`)
krci env events my-pipeline dev --pod foo-6c9f7d9b8-x2x9k

# Combined
krci env events my-pipeline dev --pod foo-6c9f7d9b8-x2x9k --warnings
```

| Flag            | Purpose                                                         |
|-----------------|-----------------------------------------------------------------|
| `--pod`         | Only the events about the pod of this exact name                |
| `--warnings`    | Only the events of type `Warning`                               |
| `-o, --output`  | `table` (default) or `json`                                     |

`--pod` selects by the object of the event, so it also finds the events of a
pod that is already gone.

On a TTY `Warning` is yellow and a long `MESSAGE` is truncated with `...`;
piped output keeps the full text on one line.

### Limits

- Kubernetes keeps an event for a limited time, one hour by default. An
  environment that broke earlier may have no event left; `env pods` still
  shows the state of its containers.
- The right to list events in the namespace, the cluster the Portal runs
  on, and a missing deployment or environment are handled as for `env pods`.
- No event is success: `data.events: []`, exit `0`, with
  `No events found in namespace <namespace>.` to stderr in table mode.

### JSON envelope

```bash
krci env events my-pipeline dev --warnings -o json
```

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

Field rules:

- `events[]` is always an array, newest first by `lastSeen`.
- `count`, `firstSeen` and `lastSeen` are the values `kubectl get events`
  derives: an event recorded as a series reports the series count and its
  last observed time, an event without a count happened once.
- `source` → the component that reported the event (`kubelet`,
  `default-scheduler`, a controller), `null` when the event names none.
- `involvedObject` carries the `kind` and `name` of the object the event is
  about.

### Scripting examples

```bash
# One line per warning
krci env events my-pipeline dev --warnings -o json |
  jq -r '.data.events[] | "\(.involvedObject.kind)/\(.involvedObject.name): \(.reason): \(.message)"'

# Which objects report the most warnings?
krci env events my-pipeline dev --warnings -o json |
  jq -r '.data.events | group_by(.involvedObject.kind + "/" + .involvedObject.name)[] |
         "\(map(.count) | add)\t\(.[0].involvedObject.kind)/\(.[0].involvedObject.name)"' |
  sort -rn
```

## Status colors (TTY only)

The match ignores case: `env projects` prints `Healthy`, the other commands
print `healthy`.

| Value           | Color   | Same as             |
|-----------------|---------|---------------------|
| `healthy`       | green   | —                   |
| `degraded`      | red     | —                   |
| `missing`       | red     | —                   |
| `progressing`   | blue    | running pipelinerun |
| anything else (`suspended`, `unknown`, …) | unstyled | — |

## Typical workflows

```bash
# Which environments does a deployment have, and what state are they in?
krci env list my-pipeline

# Drill into one environment
krci env get my-pipeline prod

# What is deployed there?
krci env projects my-pipeline prod

# Quick status loop, JSON-friendly
krci env list my-pipeline -o json |
  jq -r '.items[] | "\(.name): \(.status)"'

# Pre-deploy sanity check — every project healthy in prod?
krci env projects my-pipeline prod -o json |
  jq -e 'all(.data.projects[]; .health == "Healthy" or .health == null)' >/dev/null
```

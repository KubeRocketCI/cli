# KubeRocketCI CLI

| :heavy_exclamation_mark: Please refer to the [KubeRocketCI documentation](https://docs.kuberocketci.io/) to get the notion of the main concepts and guidelines. |
| --- |

`krci` is the command-line companion for the [KubeRocketCI](https://kuberocketci.io)
platform — inspect projects, deployments, pipeline runs, and SonarQube state
straight from the terminal, with JSON output ready for agent workflows.

## From chat to fix — CLI + AI agent

`krci` is built to pair with an AI coding assistant (Claude Code, Cursor,
Copilot CLI, etc.). Every data command emits predictable JSON under
`-o json`, so an agent can **discover** resources by filter (no hard-coded
names) and then **drill in** — a list → get chain the agent plans on its
own from your natural-language question.

### *"Check all my PRs that have failed and analyze the logs"*

```bash
# 1. Discover failed runs for the author — no run names needed up front
krci run list --author "jane" --status failed -o json

# 2. For each name in .items[].name, read the run:
#    tasks, steps, failed step and the last lines of its log
krci run get <name> -o json

# 3. Search a task log for a cause outside the excerpt
krci run logs <name> --task <task> --contains error
```

### *"What's the reason the pipeline is failing on PR 44?"*

```bash
# The first Review run of the change is for its current revision;
# get shows its failure cause
run=$(krci run list --project my-app --pr 44 --type review --limit 1 -o json | jq -r '.items[0].name')
krci run get "$run" -o json | jq '.failureCause'
```

### *"Build main and tell me the version it produced"*

```bash
# --wait blocks until the run ends and exits 1 unless it succeeded;
# the build's VCS_TAG result is the Git tag
run=$(krci project build my-app -o json | jq -r '.data.name')
krci run get "$run" --wait -o json | jq -r '.results[] | select(.name == "VCS_TAG") | .value'
```

### *"Check quality gates for each of my projects"*

```bash
# sonar list already carries the per-project quality-gate verdict
krci sonar list -o json | jq '.data.projects[] | {key, qualityGateStatus}'

# Drill into any red ones
krci sonar gate <key> -o json
krci sonar issues <key> --severity BLOCKER,CRITICAL -o json
```

### *"Is `keycloak-operator` healthy right now?"*

```bash
# One-shot snapshot: measures + gate + top offenders
krci sonar get keycloak-operator -o json
krci sonar issues keycloak-operator --severity BLOCKER,CRITICAL -o json
```

### Target state

Questions we want the agent to answer next, keeping the same
list-then-drill pattern:

```bash
# "On which environments is version 1.4.2 of payments-api deployed?"
# "Which deployments include the payments-api application?"
# "Show me the promotion history for my-pipeline."
```

Why this works: the CLI only talks to the KubeRocketCI Portal (no direct
cluster access), tokens stay encrypted on disk, and the JSON shapes are
stable enough to treat `krci` as a first-class agent tool.

## What it does

| Area          | What you get                                                                     | Docs                                      |
|---------------|----------------------------------------------------------------------------------|-------------------------------------------|
| Authentication | OIDC + PKCE browser flow, AES-256-GCM token storage, OS keyring integration      | [`docs/auth.md`](docs/auth.md)            |
| Projects       | List and inspect projects, list their built image versions, build a branch      | [`docs/project.md`](docs/project.md)      |
| Branches       | List the branches of a project, read one by its Git branch name                 | [`docs/branch.md`](docs/branch.md)        |
| Deployments    | List and inspect deployments, their projects, and their environments in order    | [`docs/deployment.md`](docs/deployment.md)|
| Environments   | List the envs of a deployment; targets, gates, deployed projects, pods, events   | [`docs/env.md`](docs/env.md)              |
| Pipeline runs  | Find, follow, and diagnose Tekton runs; read task and step logs                  | [`docs/pipelinerun.md`](docs/pipelinerun.md) |
| SonarQube      | Projects, quality gates, measures, and issues via the Portal's Sonar binding     | [`docs/sonar.md`](docs/sonar.md)          |
| SCA            | Dependency-Track projects, dependencies, and vulnerability findings              | [`docs/sca.md`](docs/sca.md)              |

Every data command accepts `-o table` (default) or `-o json`. Tables render
nicely on a TTY, plain text into pipes, JSON for automation.

## Install

<details>
<summary><b>macOS</b></summary>

```bash
brew tap KubeRocketCI/homebrew-tap
brew install krci
```

</details>

<details>
<summary><b>Linux</b></summary>

```bash
curl -fsSL "https://github.com/KubeRocketCI/cli/releases/latest/download/krci_Linux_$(uname -m | sed s/aarch64/arm64/).tar.gz" | tar -xz krci
sudo install krci /usr/local/bin/
```

</details>

<details>
<summary><b>Windows</b></summary>

In PowerShell:

```powershell
$dir = "$env:LOCALAPPDATA\Programs\krci"
Invoke-WebRequest https://github.com/KubeRocketCI/cli/releases/latest/download/krci_Windows_x86_64.zip -OutFile "$env:TEMP\krci.zip"
Expand-Archive "$env:TEMP\krci.zip" $dir -Force
$path = [Environment]::GetEnvironmentVariable("Path", "User")
if (($path -split ";") -notcontains $dir) { [Environment]::SetEnvironmentVariable("Path", "$path;$dir", "User") }
```

</details>

Check the installation with `krci version` (on Windows, in a new terminal).

`krci pipelinerun list`, `get`, `logs`, `stop`, `krci project list`, `get`,
`build`, `krci deployment list` and `get` need KubeRocketCI 3.17 or later
(krci-portal 0.11.0 or later, API contract 2.6.0).
Against an older Portal they fail with
`portal has no endpoint for this command (...); upgrade the portal`.

## 30-second tour

```bash
# Sign in
krci auth login --portal-url https://portal.example.com

# See what's there
krci project list
krci deployment list
krci pipelinerun list --project keycloak-operator

# Find the Review run of a change, then read its failure cause
krci run list --project keycloak-operator --pr 336 --type review
krci run get <name>

# Check a SonarQube gate
krci sonar gate keycloak-operator
```

Each command has a `--help` page. Deeper walk-throughs live in `docs/` —
start with the area you care about.

## Commands

```
krci [--portal-url <url>] [--namespace <namespace>]
  auth        login | status | logout
  project     list | get <name> | deployments <name> | versions <name> | build <name>
  branch      list <project> | get <project> <branch>
  deployment  list | get <name>
  env         list <deployment> | get | projects | pods | events <deployment> <env>
  pipelinerun list | get <name> | logs <name> | start <pipeline> | stop <name>...   (also filters, --wait)
  sonar       list | get | gate | issues <project>
  sca         list | get | components | findings <project>
  version
```

**Aliases:** `project` → `proj`, `deployment` → `dp`, `env` → `e`, `pipelinerun` → `run`

## Configuration

| Flag                | Env               | Description                                                                  |
|---------------------|-------------------|------------------------------------------------------------------------------|
| `--portal-url`      | `KRCI_PORTAL_URL` | KubeRocketCI Portal URL: `https`, or `http` for `localhost` and loopback IPs |
| `--namespace`, `-n` | —                 | Namespace of the command; not saved. See [Namespace](#namespace)             |

Issuer URL, cluster name, and namespace are auto-discovered from the
Portal on `auth login`.

| Path                         | Purpose                                     |
|------------------------------|---------------------------------------------|
| `~/.config/krci/config.yaml` | Portal URL and discovered metadata          |
| `~/.config/krci/tokens.enc`  | AES-encrypted tokens; key in the OS keyring or `~/.config/krci/.keyfile` |

### Namespace

`--namespace` (`-n`) is a global flag. Its value is a Kubernetes namespace
name: lowercase letters, digits and `-`, at most 63 characters; the CLI checks
it before the first Portal call.

| Commands | With `--namespace` | With no `--namespace` |
|---|---|---|
| `pipelinerun list`, `get`, `logs`, `start`, `project list`, `get`, `build`, `branch list`, `get` | The CLI sends the value as `namespace` | The CLI sends no `namespace`; the Portal default namespace applies |
| `pipelinerun stop` | The CLI sends the value as `namespace` of each run | The CLI sends no `namespace`; the Portal default namespace applies |
| `env list`, `env get` | The CLI sends the value as `namespace` | The CLI sends no `namespace`; the Portal default namespace applies |
| `deployment list`, `get` | The CLI sends the value as `namespace` | The CLI sends no `namespace`; the Portal default namespace applies |
| `project deployments`, `versions`, `env projects`, `pods`, `events` | The CLI reads in that namespace | The CLI reads in the configured namespace: `KRCI_NAMESPACE`, else `namespace` in `config.yaml` (the Portal default at login) |
| `sonar`, `sca`, `auth status` with `KRCI_TOKEN` | The CLI checks the value and sends no `namespace` | — |
| `auth login`, `auth logout`, `auth status` with a stored session, `version` | No effect; the value is not checked | — |

With `--namespace`, no configured namespace is needed.

## Build from source

```bash
make build        # → dist/krci
make ci           # lint → test → build
```

Requires Go 1.27+. For running against a local portal, see
[`docs/development.md`](docs/development.md).

## License

[Apache License 2.0](LICENSE)

## Related reading

- [KubeRocketCI Documentation](https://docs.kuberocketci.io/)
- [Developer Guide](https://docs.kuberocketci.io/docs/next/developer-guide)
- [Install KubeRocketCI](https://docs.kuberocketci.io/docs/next/operator-guide/installation-overview)

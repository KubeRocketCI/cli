# `krci sca` — Software Composition Analysis from the terminal

Inspect the Dependency-Track (DT) state surfaced by the KubeRocketCI Portal —
projects, dependencies, and vulnerability findings — without leaving the
terminal. The CLI reuses the Dep-Track binding already configured on the
Portal (`DEPENDENCY_TRACK_URL` / `DEPENDENCY_TRACK_API_KEY`), so no extra
credentials are required.

## Subcommands

| Command                          | Purpose                                                                   |
|----------------------------------|---------------------------------------------------------------------------|
| `sca list`                       | List SCA projects known to Dependency-Track                               |
| `sca get <codebase>`             | Project overview: risk score, severity counts, last BOM import           |
| `sca components <codebase>`      | Dependencies with outdated / direct / severity filters                    |
| `sca findings <codebase>`        | Flat vulnerability listing (CVE-level), unpaginated, server-cap 1000 rows |

All commands accept `-o, --output` with `table` (default) or `json`.
The global flag `--namespace` (`-n`) has no effect on the Dependency-Track
calls: they take no namespace. It sets the namespace of the Project read that
`get`, `components` and `findings` make when `--branch` is omitted. The CLI
checks its value.

All commands need KubeRocketCI 3.17.1 or later. What KubeRocketCI 3.15 and
3.16 answer: [Portal version](../README.md#portal-version).

### Codebase + branch addressing

Every per-codebase verb takes a positional `<codebase>` and an optional
`--branch`. When `--branch` is omitted, krci reads the Project of the codebase
(`GET /rest/v1/projects/<codebase>`) and uses its `spec.defaultBranch` as the
Dep-Track project "version": two Portal calls. With `--branch`, krci makes one
call and does not read the Project. You can supply an explicit branch name or
release tag. `--branch ""`, `--branch .` and `--branch ..` fail before any call:
`--branch requires a non-empty value`, `--branch must not be "." or ".."`.

### Severity filter (inclusive, server-side)

`--severity` accepts case-insensitive values `critical | high | medium | low | info`.
The filter is **inclusive**: `--severity=high` returns rows at HIGH or above;
`--severity=medium` returns CRITICAL + HIGH + MEDIUM. `INFO` implicitly
includes `UNASSIGNED`. Applied server-side on both `findings` and `components`,
so any server-side cap (`truncated=true`) applies only to matching rows.

## `sca list`

```bash
krci sca list
```

```
NAME             VERSION    CLASSIFIER     ACTIVE   LAST_BOM      RISK   VULNS (C/H/M/L)
payments-api     main       APPLICATION    yes      2h ago        12.5   1/3/8/2
loyalty-api      develop    APPLICATION    yes      6h ago        0.0    0/0/0/0

2 projects, page 1 of 1 (page-size 25)
```

Flags: `--search`, `--page`, `--page-size` (1 to 100), `--include-inactive`,
`--include-children`. Defaults exclude inactive projects and child versions
to match the Portal UI.

Pick dirty projects from a script:

```bash
krci sca list -o json | jq -r '.data.items[] | select(.metrics.critical>0) | .name'
```

## `sca get`

```bash
krci sca get payments-api
```

```
payments-api @ main

Codebase         payments-api
Branch           main
Classifier       APPLICATION
Active           yes
Is latest        yes
Risk score       12.5
Last BOM         2026-04-18 09:12 UTC (CycloneDX 1.4), 2h ago
Last vuln scan   1h ago

Vulnerabilities:
  Critical          1
  High              3
  Medium            8
  Low               2
  Info/Unassigned   0
  Total             14

Components:
  Total        120
  Vulnerable   12
```

Target an explicit branch or pull a single metric:

```bash
krci sca get payments-api --branch=release/1.0
krci sca get payments-api -o json | jq -r '.data.project.riskScore'
```

When Dependency-Track has no project for the codebase and branch (the branch was never
scanned), `get`, `components`, and `findings` exit `1`:

```bash
$ krci sca get infra-gitops
Error: project infra-gitops not found — use 'krci sca list --search=infra-gitops' to find projects known to Dep-Track
$ krci sca get infra-gitops --branch=release/9.9
Error: project infra-gitops not found
```

The same error is returned for a codebase that does not exist. Without
`--branch`, a codebase whose Project has no `spec.defaultBranch` exits `1` with
`project <codebase> has no spec.defaultBranch configured — pass --branch explicitly`.
With `--branch` the Portal queries Dependency-Track by name and version only and
does not read the Codebase.
`krci sca list --search=<codebase>` lists the versions Dependency-Track has.

## `sca components`

```bash
krci sca components payments-api --only-outdated
```

```
COMPONENT                CURRENT    LATEST    OUTDATED   LICENSE      RISK   VULNS (C/H/M/L)
log4j-core               2.11.2     2.24.0    yes        Apache-2.0   9.8    1/0/0/0
commons-text             1.9        1.13.1    yes        Apache-2.0   5.5    0/1/0/0

2 components, page 1 of 1 (page-size 50)
```

`--page` starts at 1; `--page-size` takes 1 to 100 (default 50).

Combined filters are **AND** — `--only-outdated`, `--only-direct`, and
`--severity` are all applied server-side. The portal auto-pages across the
full project (up to a safety cap) to evaluate the severity filter before
paginating; if the cap is reached, the response carries `truncated=true`:

```bash
# Outdated direct dependencies with at least one HIGH or CRITICAL finding
krci sca components payments-api --only-direct --only-outdated --severity=high

# Explicit branch
krci sca components payments-api --branch=release/1.0
```

## `sca findings`

```bash
krci sca findings payments-api --severity=high
```

```
COMPONENT       VERSION    VULN_ID          SRC   SEVERITY   CVSS        ANALYSIS   SUPPRESSED
log4j-core      2.11.2     CVE-2021-44228   NVD   CRITICAL   10.0 (v3)   NOT_SET    no
commons-text    1.9        CVE-2022-42889   NVD   CRITICAL   9.8 (v3)    NOT_SET    no
```

Sort: severity desc → component.name asc → vulnerability.vulnId asc.
Default excludes suppressed findings (`--include-suppressed` to opt in).

Filter by upstream vulnerability source (e.g. `NVD`, `GITHUB`, `OSV`):

```bash
krci sca findings payments-api --source=NVD
```

Very large projects are capped server-side at 1000 rows. Both `--severity`
and `--source` are applied before the cap, so `truncated=true` means more
**matching** findings exist, not just more total findings. Narrow further with
`--branch` when still truncated:

```
(findings truncated to 1000 rows — narrow with --severity or --source to reduce the upstream result set)
```

Script-friendly CVE extraction:

```bash
krci sca findings payments-api -o json | jq -r '.data.items[].vulnerability.vulnId'
```

## Exit codes

| Exit | Meaning                                                                   |
|------|---------------------------------------------------------------------------|
| `0`  | Command succeeded, including a list with no rows                          |
| `1`  | Any failure — validation, auth, not-found, upstream unavailable, bad flag |

A `502`, `503` or `504` of a Dependency-Track call prints
`upstream unavailable (dependency-track): upstream service unavailable: <message>`.
The same status of the Project read that gives the default branch prints
`upstream service unavailable: <message>`.

An interrupted command dies by the signal (shell status 130 for SIGINT, 143 for
SIGTERM; `130` on Windows) instead of exiting `1`. See
[json-schemas.md](json-schemas.md) for its stdout and stderr output.

## JSON output

Every command emits a stable `{ "schemaVersion": "1", "data": { … } }`
envelope under `-o json`. See `docs/json-schemas.md` for the exact payload
for each verb.

## Typical workflows

```bash
# Find the dirtiest projects
krci sca list -o json \
  | jq -r '.data.items | sort_by(-(.riskScore // 0)) | .[0:5][] | "\(.name)@\(.version)  risk=\(.riskScore // 0)"'

# Zoom into one
krci sca get payments-api
krci sca components payments-api --only-outdated
krci sca findings payments-api --severity=high

# CI gate — fail when CRITICALs exist on main
if [ "$(krci sca findings payments-api --severity=critical -o json \
        | jq '.data.items | length')" -gt 0 ]; then
  echo "new criticals"; exit 1
fi
```

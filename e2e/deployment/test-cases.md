# `krci deployment` — e2e test cases

Covers the `deployment` command group: `list` and `get`. Source:
`pkg/cmd/deployment/` and `docs/deployment.md`.

Each verb is one call of a Deployments route; `-o json` is the API answer
with no envelope.

Every row is a self-contained contract a Haiku agent can execute. See
`../runner.md` for the agent brief and the **expect grammar** reference.

## Placeholders resolved per run

| Placeholder              | Meaning                                                    | Example        |
|--------------------------|------------------------------------------------------------|----------------|
| `{{DEPLOYMENT_OK}}`      | A deployment with at least one environment.                | `my-pipeline`  |
| `{{DEPLOYMENT_MISSING}}` | A deployment name that does not exist.                     | `does-not-exist-xyz` |
| `{{NAMESPACE_OTHER}}`    | A namespace other than the configured one, with no deployment `{{DEPLOYMENT_OK}}`. | `team-b` |

---

## 1. Argument validation (env: `offline`)

Wrong shape of invocation must fail fast with a helpful message and a
non-zero exit, before any Portal call.

| ID       | Command                                                  | Env     | Setup | Expect                                                                     |
|----------|----------------------------------------------------------|---------|-------|----------------------------------------------------------------------------|
| DEP-V-01 | `krci deployment get`                                    | offline | —     | `exit=1; stderr~/requires a deployment name/; stderr~/krci deployment list/` |
| DEP-V-02 | `krci deployment get BAD_NAME`                           | offline | —     | `exit=1; stderr~/<name> is not a valid deployment name: use lowercase letters/` |
| DEP-V-03 | `krci deployment get $(printf 'd%.0s' $(seq 64))`        | offline | —     | `exit=1; stderr~/<name> is not a valid deployment name: use at most 63 characters/` |
| DEP-V-04 | `krci deployment get $(printf 'd%.0s' $(seq 64)) -o json` | offline | —    | `exit=1; stdout_empty; stderr~/<name> is not a valid deployment name: use at most 63 characters/` |
| DEP-V-05 | `krci deployment list -o yaml`                           | offline | —     | `exit=1; stdout_empty; stderr~/unknown output format/`                     |
| DEP-V-06 | `krci deployment get my-pipeline -o yaml`                | offline | —     | `exit=1; stdout_empty; stderr~/unknown output format/`                     |
| DEP-V-07 | `krci deployment list --cursor --limit 5`                | offline | —     | `exit=1; stderr~/flag needs an argument: --cursor/`                        |

## 2. `deployment list` and `get` (env: `portal`)

| ID       | Command                                                   | Env    | Setup                      | Expect                                                                                                           |
|----------|-----------------------------------------------------------|--------|----------------------------|------------------------------------------------------------------------------------------------------------------|
| DEP-L-01 | `krci deployment list`                                    | portal | —                          | `exit=0; stdout~/^NAME\s+PROJECTS\s+ENVIRONMENTS\s+STATUS\s+AVAILABLE$/`                                         |
| DEP-L-02 | `krci deployment list -o json`                            | portal | —                          | `exit=0; stdout_json.items.0.projects:exists; stdout_json.items.0.environments:exists; stdout_json.nextCursor:exists; stdout!~/schemaVersion/` |
| DEP-L-03 | `krci deployment list --limit 1 -o json`                  | portal | two or more deployments    | `exit=0; stdout_json.items:len=1; stdout_json.nextCursor!=null`                                                  |
| DEP-L-04 | `krci deployment list --limit 101`                        | portal | —                          | `exit=1; stdout_empty; stderr~/must be 100 or less/`                                                             |
| DEP-L-05 | `krci deployment list -n {{NAMESPACE_OTHER}} -o json`     | portal | —                          | `exit=0; stdout_json.items:exists`                                                                               |
| DEP-G-01 | `krci deployment get {{DEPLOYMENT_OK}} -o json`           | portal | —                          | `exit=0; stdout_json.name={{DEPLOYMENT_OK}}; stdout_json.environments:exists; stdout_json.portalUrl:exists`      |
| DEP-G-02 | `krci deployment get {{DEPLOYMENT_MISSING}}`              | portal | —                          | `exit=1; stdout_empty; stderr~/has no Deployment {{DEPLOYMENT_MISSING}}/`                                        |
| DEP-G-03 | `krci deployment get {{DEPLOYMENT_OK}} -n {{NAMESPACE_OTHER}}` | portal | —                     | `exit=1; stderr~/The namespace {{NAMESPACE_OTHER}} has no Deployment {{DEPLOYMENT_OK}}/`                         |
| DEP-G-04 | `KRCI_NAMESPACE={{NAMESPACE_OTHER}} krci deployment get {{DEPLOYMENT_OK}}` | portal | no `-n` | `exit=1; stderr~/The namespace {{NAMESPACE_OTHER}} has no Deployment {{DEPLOYMENT_OK}}/` |

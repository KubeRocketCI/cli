# `krci deployment` — e2e test cases

Covers the `deployment` command group: `list` and `get`. Source:
`pkg/cmd/deployment/` and `docs/deployment.md`.

Every row is a self-contained contract a Haiku agent can execute. See
`../runner.md` for the agent brief and the **expect grammar** reference.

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

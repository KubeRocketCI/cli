# `krci branch` — e2e test cases

Covers the `branch` command group. Source: `pkg/cmd/branch/`. Row IDs use
`BR-<SECTION>-NN` (`BR-H` help, `BR-V` validation, `BR-L` list, `BR-G` get).

`krci branch list <project>` lists one page of the branches of a project;
`krci branch get <project> <branch>` reads one branch by its Git branch name.
Each sends one call of the KubeRocketCI API; `-o json` is the API answer as
is. Read-only.

Every row is a self-contained contract a Haiku agent can execute. See
`../runner.md` for the agent brief and the **expect grammar** reference.

## Placeholders resolved per run

| Placeholder                  | Meaning                                              | Example              |
|------------------------------|------------------------------------------------------|----------------------|
| `{{BRANCH_PROJECT}}`         | A project with at least two branches.                | `test-go-app`        |
| `{{BRANCH_SLASH}}`           | A Git branch of `{{BRANCH_PROJECT}}` with a slash.   | `release/1.0`        |
| `{{BRANCH_PROJECT_MISSING}}` | A name that does not exist anywhere in the cluster.  | `does-not-exist-xyz` |
| `{{NAMESPACE_OTHER}}`        | A namespace with no project `{{BRANCH_PROJECT}}`.    | `team-b`             |

The orchestrator fills these; the table never hard-codes them.

---

## 1. Help & discovery (env: `offline`)

| ID      | Command                    | Env     | Setup | Expect                                                                                              |
|---------|----------------------------|---------|-------|-----------------------------------------------------------------------------------------------------|
| BR-H-01 | `krci branch --help`       | offline | —     | `exit=0; stdout~/Read the branches of a project/; stdout~/^\s+list\s/; stdout~/^\s+get\s/`          |
| BR-H-02 | `krci branch`              | offline | —     | `exit=0; stdout~/^Available Commands:$/`                                                            |
| BR-H-03 | `krci branch list --help`  | offline | —     | `exit=0; stdout~/krci branch list <project> \[flags\]/; stdout~/--limit int/; stdout~/--cursor string/; stdout~/^\s+list, ls$/` |
| BR-H-04 | `krci branch get --help`   | offline | —     | `exit=0; stdout~/krci branch get <project> <branch> \[flags\]/; stdout~/-o, --output string/`       |

## 2. Argument validation (env: `offline`)

| ID      | Command                              | Env     | Setup | Expect                                                              |
|---------|--------------------------------------|---------|-------|---------------------------------------------------------------------|
| BR-V-01 | `krci branch list`                   | offline | —     | `exit=1; stderr~/requires a project name/`                          |
| BR-V-02 | `krci branch list My_App`            | offline | —     | `exit=1; stderr~/<project> must be a valid DNS-1123 name/`          |
| BR-V-03 | `krci branch list my-app --cursor=`  | offline | —     | `exit=1; stderr~/--cursor requires a non-empty value/`              |
| BR-V-04 | `krci branch list my-app -o yaml`    | offline | —     | `exit=1; stderr~/unknown output format/`                            |
| BR-V-05 | `krci branch get my-app`             | offline | —     | `exit=1; stderr~/requires a project name and a Git branch name/`    |
| BR-V-06 | `krci branch get my-app ..`          | offline | —     | `exit=1; stderr~/<branch> must not be "\." or "\.\."/`             |

## 3. `branch list` (env: `portal`)

| ID      | Command                                                     | Env    | Setup                | Expect                                                                                              |
|---------|-------------------------------------------------------------|--------|----------------------|-----------------------------------------------------------------------------------------------------|
| BR-L-01 | `krci branch list {{BRANCH_PROJECT}}`                       | portal | —                    | `exit=0; stdout~/^NAME\s+DEFAULT\s+RELEASE\s+STATUS\s+READY\s+STALE$/`                             |
| BR-L-02 | `krci branch ls {{BRANCH_PROJECT}} -o json`                 | portal | —                    | `exit=0; stdout_json.items:exists; stdout_json.nextCursor:exists; stdout_json.items.0.stale:exists` |
| BR-L-03 | `krci branch list {{BRANCH_PROJECT}} --limit 1 -o json`     | portal | two or more branches | `exit=0; stdout_json.items:len=1; stdout_json.nextCursor!=null`                                     |
| BR-L-04 | `krci branch list {{BRANCH_PROJECT}} --limit 1`             | portal | two or more branches | `exit=0; stderr~/more exist/`                                                                       |
| BR-L-05 | `krci branch list {{BRANCH_PROJECT}} --limit 101`           | portal | —                    | `exit=1; stderr~/limit. must be 100 or less/; stdout!~/./`                                          |
| BR-L-06 | `krci branch list {{BRANCH_PROJECT_MISSING}}`               | portal | —                    | `exit=1; stderr~/has no Project/`                                                                   |
| BR-L-07 | `krci branch list {{BRANCH_PROJECT}} -n {{NAMESPACE_OTHER}}` | portal | project not in NAMESPACE_OTHER | `exit=1; stderr~/The namespace {{NAMESPACE_OTHER}} has no Project {{BRANCH_PROJECT}}/`             |
| BR-L-08 | `KRCI_NAMESPACE={{NAMESPACE_OTHER}} krci branch list {{BRANCH_PROJECT}}` | portal | project not in NAMESPACE_OTHER; no `-n` | `exit=1; stderr~/The namespace {{NAMESPACE_OTHER}} has no Project {{BRANCH_PROJECT}}/` |

## 4. `branch get` (env: `portal`)

| ID      | Command                                                         | Env    | Setup | Expect                                                                                    |
|---------|-----------------------------------------------------------------|--------|-------|-------------------------------------------------------------------------------------------|
| BR-G-01 | `krci branch get {{BRANCH_PROJECT}} {{BRANCH_SLASH}} -o json`   | portal | —     | `exit=0; stdout_json.name={{BRANCH_SLASH}}; stdout_json.buildPipeline:exists; stdout_json.stale:exists; stdout_json.portalUrl:exists` |
| BR-G-02 | `krci branch get {{BRANCH_PROJECT}} {{BRANCH_SLASH}}`           | portal | —     | `exit=0; stdout~/^Name:\s+/; stdout~/^Stale:\s+/; stdout~/^Build pipeline:\s+/`           |
| BR-G-03 | `krci branch get {{BRANCH_PROJECT}} does/not/exist`             | portal | —     | `exit=1; stderr~/has no Branch does\/not\/exist/`                                         |
| BR-G-04 | `krci branch get {{BRANCH_PROJECT_MISSING}} main`               | portal | —     | `exit=1; stderr~/has no Project/`                                                         |

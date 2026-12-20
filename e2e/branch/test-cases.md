# `krci branch` — e2e test cases

Covers the `branch` command group. Source: `pkg/cmd/branch/`. Row IDs use
`BR-<SECTION>-NN` (`BR-H` help, `BR-V` validation, `BR-L` list, `BR-G` get,
`BR-F` find, `BR-C` create).

`krci branch list <project>` lists one page of the branches of a project;
`krci branch get <project> <branch>` reads one branch by its Git branch name;
`krci branch find <git-branch>` finds the branches of every project that have
a Git branch name, with the newest build run of each, one page;
`krci branch create <project> <name>` creates a branch. Each sends one call
of the KubeRocketCI API; `-o json` is the API answer as is. `list`, `get` and
`find` are read-only.

The `BR-C` rows that create a Branch have env `portal-write`
([Environment classes](../README.md#environment-classes)): `/e2e` runs them
only when named (`/e2e branch portal-write` or a row ID), never re-runs them,
and puts the per-run `{{RUN_ID}}` in each Git branch name they create. The CLI
has no delete: the run ends with the created names and the command that
deletes their CodebaseBranches
([Cleanup of `portal-write` rows](../README.md#cleanup-of-portal-write-rows)).

Every row is a self-contained contract a Haiku agent can execute. See
`../runner.md` for the agent brief and the **expect grammar** reference.

## Placeholders resolved per run

| Placeholder                  | Meaning                                              | Example              |
|------------------------------|------------------------------------------------------|----------------------|
| `{{BRANCH_PROJECT}}`         | A project with at least two branches.                | `test-go-app`        |
| `{{BRANCH_SLASH}}`           | A Git branch of `{{BRANCH_PROJECT}}` with a slash.   | `release/1.0`        |
| `{{BRANCH_PROJECT_MISSING}}` | A name that does not exist anywhere in the cluster.  | `does-not-exist-xyz` |
| `{{NAMESPACE_OTHER}}`        | A namespace with no project `{{BRANCH_PROJECT}}`.    | `team-b`             |
| `{{BRANCH_FROM}}`            | A Git branch of `{{BRANCH_PROJECT}}` to start from.  | `main`               |
| `{{BRANCH_BUILD_PIPELINE}}`  | A build pipeline name for a new branch.              | `github-go-build-default` |
| `{{BRANCH_REVIEW_PIPELINE}}` | A review pipeline name for a new branch.             | `github-go-review`   |
| `{{BRANCH_NEW_PREFIX}}`      | First part of each Git branch name that a row creates; letters, digits, `-` and `_`. | `e2e` |
| `{{BRANCH_NAMESPACE}}`       | The namespace of `{{BRANCH_PROJECT}}`; only the cleanup command uses it. | `krci` |
| `{{RUN_ID}}`                 | One value per run, the same in every row: `date +%s`. Not in `fixtures.env`. | `1765900000` |

The orchestrator fills these; the table never hard-codes them. Each Git
branch name that a row creates starts with `{{BRANCH_NEW_PREFIX}}-{{RUN_ID}}`:
unique per run.

---

## 1. Help & discovery (env: `offline`)

| ID      | Command                    | Env     | Setup | Expect                                                                                              |
|---------|----------------------------|---------|-------|-----------------------------------------------------------------------------------------------------|
| BR-H-01 | `krci branch --help`       | offline | —     | `exit=0; stdout~/Read, find and create branches/; stdout~/^\s+list\s/; stdout~/^\s+get\s/; stdout~/^\s+find\s/; stdout~/^\s+create\s/` |
| BR-H-02 | `krci branch`              | offline | —     | `exit=0; stdout~/^Available Commands:$/`                                                            |
| BR-H-03 | `krci branch list --help`  | offline | —     | `exit=0; stdout~/krci branch list <project> \[flags\]/; stdout~/--limit int/; stdout~/--cursor string/; stdout~/^\s+list, ls$/` |
| BR-H-04 | `krci branch get --help`   | offline | —     | `exit=0; stdout~/krci branch get <project> <branch> \[flags\]/; stdout~/-o, --output string/`       |
| BR-H-05 | `krci branch create --help` | offline | —    | `exit=0; stdout~/krci branch create <project> <name> \[flags\]/; stdout~/--from-commit string/; stdout~/--build-pipeline string/; stdout~/--review-pipeline string/; stdout~/-o, --output string/` |
| BR-H-06 | `krci branch create --help` | offline | —    | `exit=0; stdout~/creates the Git branch/; stdout~/default branch of the project/; stdout~/until available is true/; stdout~/branch_exists/` |
| BR-H-07 | `krci branch find --help`  | offline | —     | `exit=0; stdout~/krci branch find <git-branch> \[flags\]/; stdout~/--limit int/; stdout~/--cursor string/; stdout~/-o, --output string/` |

## 2. Argument validation (env: `offline`)

| ID      | Command                              | Env     | Setup | Expect                                                              |
|---------|--------------------------------------|---------|-------|---------------------------------------------------------------------|
| BR-V-01 | `krci branch list`                   | offline | —     | `exit=1; stderr~/requires a project name/`                          |
| BR-V-02 | `krci branch list My_App`            | offline | —     | `exit=1; stderr~/<project> must be a valid DNS-1123 name/`          |
| BR-V-03 | `krci branch list my-app --cursor=`  | offline | —     | `exit=1; stderr~/--cursor requires a non-empty value/`              |
| BR-V-04 | `krci branch list my-app -o yaml`    | offline | —     | `exit=1; stderr~/unknown output format/`                            |
| BR-V-05 | `krci branch get my-app`             | offline | —     | `exit=1; stderr~/requires a project name and a Git branch name/`    |
| BR-V-06 | `krci branch get my-app ..`          | offline | —     | `exit=1; stderr~/<branch> must not be "\." or "\.\."/`             |
| BR-V-07 | `krci branch create my-app`          | offline | —     | `exit=1; stderr~/requires a project name and a Git branch name/`    |
| BR-V-08 | `krci branch create My_App x`        | offline | —     | `exit=1; stderr~/<project> must be a valid DNS-1123 name/`          |
| BR-V-09 | `krci branch create my-app ..`       | offline | —     | `exit=1; stderr~/<name> must not be "\." or "\.\."/`               |
| BR-V-10 | `krci branch create my-app x --from-commit=` | offline | — | `exit=1; stderr~/--from-commit requires a non-empty value/`       |
| BR-V-11 | `krci branch create my-app x --build-pipeline My_Build` | offline | — | `exit=1; stderr~/--build-pipeline must be a valid DNS-1123 name/` |
| BR-V-12 | `krci branch create my-app x --from-commit --review-pipeline r` | offline | — | `exit=1; stderr~/flag needs an argument: --from-commit/` |
| BR-V-13 | `krci branch create my-app x --wait` | offline | —     | `exit=1; stderr~/unknown flag: --wait/`                             |
| BR-V-14 | `krci branch create my-app x -o yaml` | offline | —    | `exit=1; stderr~/unknown output format/; stdout_empty`              |
| BR-V-15 | `krci branch create my-app .. -o json` | offline | —   | `exit=1; stderr~/<name> must not be "\." or "\.\."/; stdout_empty`  |
| BR-V-16 | `krci branch find`                   | offline | —     | `exit=1; stderr~/requires a Git branch name/`                       |
| BR-V-17 | `krci branch find ''`                | offline | —     | `exit=1; stderr~/<git-branch> must not be empty/`                   |
| BR-V-18 | `krci branch find main --cursor=`    | offline | —     | `exit=1; stderr~/--cursor requires a non-empty value/`              |
| BR-V-19 | `krci branch find main -o yaml`      | offline | —     | `exit=1; stderr~/unknown output format/; stdout_empty`              |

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

## 5. `branch find` (env: `portal`)

| ID      | Command                                                     | Env    | Setup                                   | Expect                                                                                       |
|---------|-------------------------------------------------------------|--------|-----------------------------------------|----------------------------------------------------------------------------------------------|
| BR-F-01 | `krci branch find {{BRANCH_FROM}}`                          | portal | —                                       | `exit=0; stdout~/^PROJECT\s+READY\s+STALE\s+BUILD RUN\s+STATUS\s+COMMIT\s+GIT TAG$/; stdout~/^{{BRANCH_PROJECT}}\s+/` |
| BR-F-02 | `krci branch find {{BRANCH_FROM}} -o json`                  | portal | —                                       | `exit=0; stdout_json.items:exists; stdout_json.nextCursor:exists; stdout_json.archive:exists; stdout_json.items.0.name={{BRANCH_FROM}}; stdout_json.items.0.stale:exists` |
| BR-F-03 | `krci branch find {{BRANCH_FROM}} --limit 1 -o json`        | portal | two or more projects with the branch    | `exit=0; stdout_json.items:len=1; stdout_json.nextCursor!=null`                              |
| BR-F-04 | `krci branch find {{BRANCH_FROM}} --limit 1`                | portal | two or more projects with the branch    | `exit=0; stderr~/more exist/`                                                                |
| BR-F-05 | `krci branch find {{BRANCH_FROM}} --limit 51`               | portal | —                                       | `exit=1; stderr~/limit. must be 50 or less/; stdout!~/./`                                    |
| BR-F-06 | `krci branch find {{BRANCH_PROJECT_MISSING}} -o json`       | portal | no project has the Git branch           | `exit=0; stdout_json.items:len=0`                                                            |
| BR-F-07 | `krci branch find {{BRANCH_PROJECT_MISSING}}`               | portal | no project has the Git branch           | `exit=0; stdout~/No branches found/`                                                         |
| BR-F-08 | `krci branch find {{BRANCH_FROM}} --cursor forged`          | portal | —                                       | `exit=1; stderr~/cursor. is not the nextCursor/; stdout!~/./`                                |

## 6. `branch create` (env: `portal`, `portal-write`)

A `portal-write` row creates the Git branch names in its Setup column, after
`creates`. Its Setup step, when it has one, runs before its command. The
orchestrator lists those names at the end of the run, whatever the verdict.

| ID      | Command                                                         | Env    | Setup | Expect                                                                                    |
|---------|-----------------------------------------------------------------|--------|-------|-------------------------------------------------------------------------------------------|
| BR-C-01 | `krci branch create {{BRANCH_PROJECT}} {{BRANCH_NEW_PREFIX}}-{{RUN_ID}}-new` | portal-write | creates `{{BRANCH_NEW_PREFIX}}-{{RUN_ID}}-new` | `exit=0; stdout~/^Name:\s+{{BRANCH_NEW_PREFIX}}-{{RUN_ID}}-new$/; stdout~/^Ready:\s+No$/; stdout~/^Build pipeline:\s+/` |
| BR-C-02 | `krci branch create {{BRANCH_PROJECT}} {{BRANCH_NEW_PREFIX}}-{{RUN_ID}}-flags --from-commit {{BRANCH_FROM}} --build-pipeline {{BRANCH_BUILD_PIPELINE}} --review-pipeline {{BRANCH_REVIEW_PIPELINE}} -o json` | portal-write | creates `{{BRANCH_NEW_PREFIX}}-{{RUN_ID}}-flags` | `exit=0; stdout_json.name={{BRANCH_NEW_PREFIX}}-{{RUN_ID}}-flags; stdout_json.buildPipeline={{BRANCH_BUILD_PIPELINE}}; stdout_json.reviewPipeline={{BRANCH_REVIEW_PIPELINE}}` |
| BR-C-03 | `krci branch create {{BRANCH_PROJECT}} {{BRANCH_NEW_PREFIX}}-{{RUN_ID}}/release/0.4.3 -o json` | portal-write | creates `{{BRANCH_NEW_PREFIX}}-{{RUN_ID}}/release/0.4.3` | `exit=0; stdout_json.name={{BRANCH_NEW_PREFIX}}-{{RUN_ID}}/release/0.4.3; stdout_json.project={{BRANCH_PROJECT}}` |
| BR-C-04 | `krci branch create {{BRANCH_PROJECT}} {{BRANCH_NEW_PREFIX}}-{{RUN_ID}}-twice` | portal-write | creates `{{BRANCH_NEW_PREFIX}}-{{RUN_ID}}-twice` with `krci branch create {{BRANCH_PROJECT}} {{BRANCH_NEW_PREFIX}}-{{RUN_ID}}-twice` first (exit 0) | `exit=1; stderr~/has a Branch with the Git branch {{BRANCH_NEW_PREFIX}}-{{RUN_ID}}-twice/; stderr~/Check: krci branch get {{BRANCH_PROJECT}} {{BRANCH_NEW_PREFIX}}-{{RUN_ID}}-twice/; stdout_empty` |
| BR-C-05 | `krci branch create {{BRANCH_PROJECT_MISSING}} {{BRANCH_NEW_PREFIX}}-no-project -o json` | portal | creates nothing | `exit=1; stderr~/has no Project {{BRANCH_PROJECT_MISSING}}/; stdout_json.schemaVersion=1; stdout_json.error.reason=project_not_found; stdout_json.error.message~/has no Project {{BRANCH_PROJECT_MISSING}}/` |
| BR-C-06 | `krci branch create {{BRANCH_PROJECT}} {{BRANCH_NEW_PREFIX}}-{{RUN_ID}}-json -o json` | portal-write | creates `{{BRANCH_NEW_PREFIX}}-{{RUN_ID}}-json` | `exit=0; stdout_json.name={{BRANCH_NEW_PREFIX}}-{{RUN_ID}}-json; stdout_json.release=false; stdout_json.available=false; stdout_json.stale:exists; stdout_json.status:exists; stdout_json.portalUrl:exists` |
| BR-C-07 | `krci branch create {{BRANCH_PROJECT}} {{BRANCH_NEW_PREFIX}}-{{RUN_ID}}-twice-json -o json` | portal-write | creates `{{BRANCH_NEW_PREFIX}}-{{RUN_ID}}-twice-json` with `krci branch create {{BRANCH_PROJECT}} {{BRANCH_NEW_PREFIX}}-{{RUN_ID}}-twice-json` first (exit 0) | `exit=1; stdout_json.schemaVersion=1; stdout_json.error.reason=branch_exists; stdout_json.error.message~/Check: krci branch get {{BRANCH_PROJECT}} {{BRANCH_NEW_PREFIX}}-{{RUN_ID}}-twice-json/; stderr~/has a Branch with the Git branch {{BRANCH_NEW_PREFIX}}-{{RUN_ID}}-twice-json/` |
| BR-C-08 | `krci branch create {{BRANCH_PROJECT}} e2e-bad. -o json`        | portal | creates nothing | `exit=1; stdout_json.schemaVersion=1; stdout_json.error.reason=invalid_input; stderr~/The input is not valid\. .name. cannot end with a slash, a dot or a dash\./` |

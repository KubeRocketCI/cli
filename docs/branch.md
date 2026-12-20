# `krci branch` — branches of a project

List the branches of a project, read one branch by its Git branch name, find
the branches of every project that have a Git branch name, and create a branch.

## Subcommands

| Command                             | Purpose                                      |
|-------------------------------------|----------------------------------------------|
| `branch list <project>` (`ls`)      | List the branches of a project, one page     |
| `branch get <project> <branch>`     | Read a branch by its Git branch name         |
| `branch find <git-branch>`          | Find the branches of every project with a Git branch name, with the newest build run of each |
| `branch create <project> <name>`    | Create a branch; the platform creates the Git branch |

Each subcommand sends one call of the KubeRocketCI API, and its `-o json`
output is the answer of the API as is: the field names of the API, a `null`
stays `null`. `-o` takes `table` (default) or `json`. Schemas:
[`branch list`](json-schemas.md#krci-branch-list-project),
[`branch get`](json-schemas.md#krci-branch-get-project-branch),
[`branch find`](json-schemas.md#krci-branch-find-git-branch),
[`branch create`](json-schemas.md#krci-branch-create-project-name).

`list`, `get` and `create` need KubeRocketCI 3.17.1 or later; `find` needs API
contract 4.9.0. What KubeRocketCI 3.15 and 3.16 answer:
[Portal version](../README.md#portal-version). `branch create` needs API
contract 3.1.0; a Portal of API contract 3.0.0 has no route for it. A Portal
before API contract 4.9.0 has no route for `branch find` and answers
route-not-found.

API contract 2.6.0 adds the field `stale`. A Portal before 2.6.0 sends no
`stale`: the table shows `-` for it, and `available` there means only that the
status is `created`.

## Namespace

Each sends the namespace of the command as `namespace`: `--namespace` (`-n`),
else `KRCI_NAMESPACE`, else `namespace` in `config.yaml`. See
[Namespace](../README.md#namespace).

## Errors

An error answer of the API shows the message of the API as is on stderr, also
for a tag that this krci release does not know, and the exit code is `1`.
stdout is empty, except for `branch create -o json`: it prints the error
envelope ([`branch create`](#branch-create)):

| Tag | Status | Example message |
|---|---|---|
| `project_not_found` | 404 | `The namespace krci has no Project ghost.` |
| `branch_not_found` | 404 | `The Project my-app has no Branch nope.` |
| `branch_ambiguous` | 409 | `More than one Branch resource of the Project my-app has the Git branch release/1.0. A platform administrator removes the duplicate.` |
| `branch_exists` | 409 | `branch create` only; see [`branch create`](#branch-create) |
| `permission_denied` | 403 | `The Caller has no permission to get Projects in the namespace krci. ...` |
| `invalid_input` | 400 | ``The input is not valid. `limit` must be 100 or less.`` |

A 401 prints `authentication required: unauthorized: please run 'krci auth login'`.

## `branch list`

```bash
krci branch list my-app
```

```
NAME          DEFAULT   RELEASE   STATUS    READY   STALE
main          Yes       No        created   Yes     No
release/1.0   No        Yes       created   Yes     No
```

READY is the field `available`: the status is `created` and the branch is not
stale, so a build can start. STALE is `true` when the codebase operator did
not find the Git branch in the Git repository at its last check.

| Flag | Meaning |
|---|---|
| `--limit <n>` | Branches per page, 1 to 100; the API default is 50. The value is sent as given; the API refuses one out of range |
| `--cursor <c>` | The `nextCursor` of the last page, to read the next page |

The CLI reads one page. When more branches exist, the table output ends with
a note on stderr; the `nextCursor` of the JSON output reads the next page,
with the same `--limit` and `--namespace`. It is `null` on the last page.

```bash
krci branch list my-app --limit 10 -o json | jq -r .nextCursor
krci branch list my-app --limit 10 --cursor <nextCursor>
```

## `branch get`

`<branch>` is the Git branch name, such as `release/1.0`, not the name of the
CodebaseBranch resource. The CLI sends a slash in it as `%2F`.

```bash
krci branch get my-app release/1.0
```

```
Name:                  release/1.0
Project:               my-app
Default:               No
Release:               Yes
Status:                created
Message:               -
Ready:                 Yes
Stale:                 No
Version:               -
Last successful build: -
Build pipeline:        gitlab-go-gin-app-build-default
Review pipeline:       gitlab-go-gin-app-review
Security pipeline:     -
Portal URL:            https://portal.example.com/c/core/projects/krci/my-app?tab=branches
```

A stale branch exits `0`; its `available` is `false`. `<branch>` `.` or `..`
is refused before the call (`<branch> must not be "." or ".."`); the API
refuses a name over 253 characters. A `<project>` that is not lowercase
letters, digits and `-` is refused before the call: `<project> must be a
valid DNS-1123 name: …`.

## `branch find`

`<git-branch>` is an exact match on the Git branch name, such as
`feature/login`, not a pattern and not the name of the CodebaseBranch
resource. The command reads every Project of the namespace, so a Git branch
name that several Projects share gives one item for each Project, sorted by
project name.

```bash
krci branch find main
```

```
PROJECT   READY   STALE   BUILD RUN                 STATUS      COMMIT    GIT TAG
my-app    Yes     No      build-my-app-main-a1b2c   Succeeded   0123456   main-20260102-100000
my-lib    Yes     No      build-my-lib-main-d3e4f   Failed      89abcde   -
my-tool   Yes     No      -                         -           -         -
```

Each item has the fields of `branch get` and `lastBuildRun`: the newest build
run of the branch, live or from the run history, with its status, `commitSha`,
`gitTag` and, for a failed run, the failure cause. The table shows the first 7
characters of the commit; a dash stands for a value that is `null`. A branch
with no build run, or whose run could not be read, has `lastBuildRun` `null`.

```bash
krci branch find main -o json | jq -r '.items[] | select(.lastBuildRun.status == "Failed") | .project'
```

| Flag | Meaning |
|---|---|
| `--limit <n>` | Branches per page, 1 to 50; the API default is 20. The value is sent as given; the API refuses one out of range |
| `--cursor <c>` | The `nextCursor` of the last page, to read the next page |

The CLI reads one page. When more branches exist, the table output ends with
a note on stderr; the `nextCursor` of the JSON output reads the next page,
with the same `<git-branch>`, `--limit` and `--namespace`. It is `null` on the
last page. A `--cursor` that belongs to another name is refused by the API
with `invalid_input`.

When the run history is not configured or does not answer, the answer has
`archive` `notConfigured` or `unreachable`. When `items` is not empty, the table
output prints a note on stderr: a build run that the cluster no longer holds
can be missing, so `lastBuildRun` can be `null` or not the newest.

An unknown name gives an empty `items`, exit `0`. An empty `<git-branch>` is
refused before the call, exit `1`. The errors of the API are those of the
table of [Errors](#errors): `permission_denied` (403) and `invalid_input`
(400).

## `branch create`

`<name>` is the Git branch name of the new branch, such as `feature/login`.
The CLI sends it in the body field `name`, a slash included. The new branch is
never a release branch: `release` is `false`, also for a name such as
`release/1.0`.

```bash
krci branch create my-app feature/login
```

- The platform creates the Git branch in the Git repository of the project.
  It starts from `--from-commit`: a Git branch name, or a full commit hash of
  40 hexadecimal characters. A short hash ends with `status` `failed`. The
  default is the default branch of the project. A Git branch that the
  repository already has is kept as it is.
- The build, review and security pipelines and the version that the command
  does not set come from the default branch. The security pipeline has no
  flag.
- The command does not wait. The answer has `available` `false`: the branch
  is not ready at once. Read it until `available` is `true` (READY `Yes` in
  the table); a `status` `failed` and its `message` give the cause of a
  failure, e.g. a `--from-commit` that the Git repository does not have.
- Not idempotent: a second create of one name fails with `branch_exists`.

A script that creates a branch and waits for it: a krci failure ends it, and it
reads the branch at most 60 times, 5 seconds apart.

```bash
#!/usr/bin/env bash
set -euo pipefail

krci branch create my-app release/1.0 --from-commit 4f2a9c81e7d03b6a5c19f8e2d7b40a3c6e951d28 -o json
for try in $(seq 60); do
  branch=$(krci branch get my-app release/1.0 -o json)
  jq -e '.available or .status == "failed"' <<<"$branch" >/dev/null && break
  if [ "$try" -eq 60 ]; then
    echo "release/1.0 is not ready after 60 reads" >&2
    exit 1
  fi
  sleep 5
done
krci branch get my-app release/1.0
```

| Flag | Meaning |
|---|---|
| `--from-commit <ref>` | Git branch name or full commit hash (40 hexadecimal characters) to start from. Default: the default branch of the project. The API does not check it; a short hash or a missing ref ends with `status` `failed` |
| `--build-pipeline <name>` | Build pipeline of the branch. Default: that of the default branch, or the name that the Git server and the project give |
| `--review-pipeline <name>` | Review pipeline of the branch. Default: as for `--build-pipeline` |

The table and the JSON output are those of `branch get`, for the new branch.

Errors, besides the table of [Errors](#errors):

| Tag | Status | Message |
|---|---|---|
| `branch_exists` | 409 | `The Project my-app has a Branch with the Git branch feature/login. A create needs a Git branch name that no Branch of the Project has. Check: krci branch get my-app feature/login` |
| `project_not_found` | 404 | `The namespace krci has no Project my-app.` |
| `permission_denied` | 403 | `The Caller has no permission to create Branches in the namespace krci. ...` |
| `invalid_input` | 400 | ``The input is not valid. `name` cannot end with a slash, a dot or a dash.`` |

krci appends `Check: krci branch get <project> <name>` to the message of
`branch_exists`: `<message> Check: krci branch get my-app feature/login`. A
`<name>` or `<project>` with a character other than letters, digits and
`._/@%+=:,-` is in single quotes for a POSIX shell, a `'` in it as `'\''`:
`Check: krci branch get my-app 'fix(#12)'`. A Portal that sends only the HTTP
status phrase gives the krci text:

| Tag | Message |
|---|---|
| `branch_exists` | `branch 'feature/login' of project 'my-app' already exists` |
| `project_not_found` | `project 'my-app' not found` |

A 404 with no reason prints `project 'my-app' not found`. A tag that krci does
not know shows its message as is; with only the status phrase, a 409 or a 400
prints `platform rejected request: <status phrase>`. Only `201` is success:
another `2xx`, such as `200`, prints
`creating branch: unexpected portal response: HTTP 200, not 201`.

Under `-o json`, an error after the flags and arguments are validated prints
the error envelope on stdout, then `Error: <message>` on stderr, exit `1`.
`reason` is the tag of the Portal answer when the API contract of krci
documents it for the route, else omitted; `requestId` is the `x-request-id` of
the Portal answer, any status, when it is 1 to 128 visible ASCII characters,
else omitted. Key a script on `reason`, not on `message`.

```bash
krci branch create my-app feature/login -o json | jq -r '.error.reason // empty'
```

```json
{
  "schemaVersion": "1",
  "error": {
    "message": "The Project my-app has a Branch with the Git branch feature/login. A create needs a Git branch name that no Branch of the Project has. Check: krci branch get my-app feature/login",
    "reason": "branch_exists",
    "requestId": "0f8fad5b-d9cb-469f-a165-70867728950e"
  }
}
```

Table output prints nothing on stdout on error. See
[Error envelope](json-schemas.md#error-envelope).

Refused before the call, exit `1`: `<name>` empty, `.` or `..`; a
`<project>` that is not lowercase letters, digits and `-`; an empty
`--from-commit` (`--from-commit requires a non-empty value`); a
`--build-pipeline` or `--review-pipeline` that is not a DNS-1123 name
(lowercase letters, digits, `-` and `.`). The API checks the Git branch name
rules and refuses a name over 253 characters with `invalid_input`.

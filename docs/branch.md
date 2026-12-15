# `krci branch` — branches of a project

List the branches of a project and read one branch by its Git branch name.

## Subcommands

| Command                             | Purpose                                      |
|-------------------------------------|----------------------------------------------|
| `branch list <project>` (`ls`)      | List the branches of a project, one page     |
| `branch get <project> <branch>`     | Read a branch by its Git branch name         |

Each subcommand sends one call of the KubeRocketCI API, and its `-o json`
output is the answer of the API as is: the field names of the API, a `null`
stays `null`. `-o` takes `table` (default) or `json`. Schemas:
[`branch list`](json-schemas.md#krci-branch-list-project),
[`branch get`](json-schemas.md#krci-branch-get-project-branch).

Both need KubeRocketCI 3.17 or later. What KubeRocketCI 3.15 and 3.16 answer:
[Portal version](../README.md#portal-version).

API contract 2.6.0 adds the field `stale`. A Portal before 2.6.0 sends no
`stale`: the table shows `-` for it, and `available` there means only that the
status is `created`.

## Namespace

Both send the namespace of the command as `namespace`: `--namespace` (`-n`),
else `KRCI_NAMESPACE`, else `namespace` in `config.yaml`. See
[Namespace](../README.md#namespace).

## Errors

An error answer of the API shows the message of the API as is on stderr, also
for a tag that this krci release does not know; stdout is empty and the exit
code is `1`:

| Tag | Status | Example message |
|---|---|---|
| `project_not_found` | 404 | `The namespace krci has no Project ghost.` |
| `branch_not_found` | 404 | `The Project my-app has no Branch nope.` |
| `branch_ambiguous` | 409 | `More than one Branch resource of the Project my-app has the Git branch release/1.0. A platform administrator removes the duplicate.` |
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

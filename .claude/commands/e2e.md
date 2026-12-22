---
description: Run the e2e tables of a krci command group and report the result
argument-hint: [group|all] [offline|auth|portal|portal-write|ROW_ID]
allowed-tools: Read, Write, AskUserQuestion, Bash(make e2e:*), Bash(ls:*), Bash(jq:*), Bash(date:*), Bash(echo:*), Bash(./dist/krci:*)
---

# /e2e — run the e2e tables

`make e2e` builds `dist/krci`, runs the rows and checks them. Table format:
`e2e/runner.md`. Env classes: `e2e/README.md`.

- group: `$1`, a folder under `e2e/` or `all`
- filter (optional): `$2`

Fixture files:
!`ls e2e/*/fixtures.env 2>/dev/null || echo none`

## What to do

1. If the group is `pipelinerun` or `all`, the filter is not `offline`, and
   `e2e/pipelinerun/fixtures.env` does not exist, propose one with
   §"Fixture discovery". Print it with its path, then ask `Approve / Reject`
   with `AskUserQuestion`. Write it only after Approve. The other groups have
   no recipe: the user copies `fixtures.env.example`, or their rows SKIP.
2. Run `make e2e GROUP=<group> FILTER=<filter>` once. Leave out `FILTER` when
   there is none. Do not run a `portal-write` filter or row that the user did
   not name: it changes the cluster.
3. Report the summary as printed. For each FAIL, say in one line whether the
   CLI, the row or the fixture value is wrong, and why. Read the row at the
   printed `file:line` when needed.
4. If the summary lists created objects, print the cleanup command of
   `e2e/README.md` §"Cleanup of `portal-write` rows" with the names filled.
   Do not run it.

## Fixture discovery

These queries are **read-only** and propose candidate values. Each query is best-effort: `null` / missing
output means "leave this variable out of the proposal". Only use live
portal data — never fabricate.

### pipelinerun

```bash
# One call gives PROJECT + PR + AUTHOR + BRANCH from the first complete row,
# and SOURCE_BRANCH when that row has one (a Gerrit change has none).
./dist/krci pipelinerun list -o json \
  | jq -r '.items
      | map(select(.project != null and .changeNumber != null
                   and .branch != null and .author != null))
      | .[0]
      | "PROJECT=\(.project)\nPR=\(.changeNumber)\nAUTHOR=\(.author)\nBRANCH=\(.branch)"
        + (if .sourceBranch then "\nSOURCE_BRANCH=\(.sourceBranch)" else "" end)'

# Most recent successful and failed runs for get-by-name / failureCause rows.
./dist/krci pipelinerun list --status Succeeded -o json \
  | jq -r '.items[0].name // empty'
./dist/krci pipelinerun list --status Failed -o json \
  | jq -r '.items[0].name // empty'

# NONCE is for negative-path rows (nonexistent name); a fresh timestamp
# is sufficient — no portal call needed.
echo "test-$(date +%s)"
```

Emit the proposal in this shape before calling `AskUserQuestion`:

```text
Proposed e2e/pipelinerun/fixtures.env (from live portal):

    PROJECT=<discovered>
    PR=<discovered>
    AUTHOR=<discovered>
    BRANCH=<discovered>
    SOURCE_BRANCH=<discovered>
    RUN_NAME=<discovered>
    FAILED_RUN_NAME=<discovered>
    NONCE=test-<epoch>
```

If discovery yields nothing for a variable, omit that line entirely —
rows that reference it will SKIP with `fixture {{NAME}} not set`.

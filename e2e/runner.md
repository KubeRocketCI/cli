# Table format and runner

`go run ./e2e/run` executes the rows of `<group>/test-cases.md` and prints a
summary. `go test ./e2e/run` checks the format of every table.

```bash
make e2e GROUP=pipelinerun FILTER=offline   # builds dist/krci first
go run ./e2e/run -h                         # flags, filters and exit codes
```

## Columns

A table whose first column is `ID` holds test rows, with the columns `ID`,
`Command`, `Env`, `Setup`, `Expect`. Other tables are ignored. Write a pipe in
a cell as `\|`.

- **Command**: one code span. `bash -o pipefail` runs it; `krci` is the binary
  under test. `jq` and `kubectl` are allowed, after a pipe too. The limit is 5
  minutes.
- **Env**: a class of [README.md](./README.md#environment-classes).
- **Setup**: free text, `—` for none. The runner reads these phrases:

  | Phrase                                | Effect                                                  |
  |---------------------------------------|---------------------------------------------------------|
  | ``after <ROW-ID>``                    | runs right after that row, SKIP when that row did not pass |
  | `` `{{NAME}}` is `<path>` of <ROW-ID> `` | as `after`; fills the placeholder from the JSON stdout of that row |
  | ``with `<command>` first``            | runs the command before the row; it must exit 0         |
  | ``creates `<name>` ``, at the start   | the summary lists the name                              |
  | ``creates a PipelineRun``, at the start | the summary lists the generated name                  |

- **Expect**: one code span in the grammar below, then an optional `_(note)_`.

All other rows run in parallel.

## Placeholders

`{{NAME}}` in Command, Setup and Expect comes from `<group>/fixtures.env`. A row
with an unset placeholder is SKIP. `{{RUN_ID}}` is one value per run, the same
in every row. In a regex, the value matches literally.

## Expect grammar

A list of predicates, with `; ` between them. All must hold.

| Predicate                          | Meaning                                     |
|------------------------------------|---------------------------------------------|
| exit=<N>                           | exit code equals N                          |
| stdout~/<regex>/                   | a line of stdout matches                    |
| stdout!~/<regex>/                  | no line of stdout matches                   |
| stderr~/<regex>/                   | a line of stderr matches                    |
| stderr!~/<regex>/                  | no line of stderr matches                   |
| stdout_json.<path>=<literal>       | the field equals the literal                |
| stdout_json.<path>!=<literal>      | the field differs from the literal          |
| stdout_json.<path>:exists          | the field exists; its value can be null     |
| stdout_json.<path>:len=<N>         | the array has exactly N elements            |
| stdout_json.<path>~/<regex>/       | a line of the field, as text, matches       |
| stdout-json~/<assertion>/          | the assertion holds                         |
| stdout_empty                       | stdout is zero bytes                        |
| duration_lt=<duration>             | the command ends in less, for example `5s`  |

- A regex has [RE2 syntax](https://github.com/google/re2/wiki/Syntax) and
  matches inside one line. For two lines, write two predicates.
- `<path>` has dots between its parts: `items.0.status`. Quote a part that has
  dots: `labels."tekton.dev/pipeline"`.
- `=` and `!=` compare as numbers when both sides are numbers, else as text. A
  missing field equals `null`.

### stdout-json assertions

`<path>` is a jq-style path such as `.data.items` or `.items[0].name`; `\.` is
a literal dot. The type of a JSON literal counts.

- `<path> is array|number|boolean|string|object`
- `<path> == <JSON literal>`, `<path> in [<JSON literal>, …]`
- `<path> length == <N>`, `<path> contains "<text>"`
- `every item <field> == <JSON literal>` or `… in [ … ]`: holds for each
  element of `.data.items`

## Rules for rows

- A row does not change the user configuration: no `auth login`, no
  `auth logout`, no write to `~/.config/krci/`.
- A row that changes the cluster has env `portal-write`, and so does a row that
  runs after it. It starts, stops or creates an object.
- A row that creates an object starts its Setup with `creates`. When the
  command sets the name, the name holds `{{RUN_ID}}`.
- Match text that depends on time (`1h ago`) with a loose regex.
- Write a run name as a placeholder, never as a real name.

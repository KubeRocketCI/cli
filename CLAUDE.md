# krci CLI

Go CLI for KubeRocketCI (`github.com/KubeRocketCI/cli`).

## Agent skills

- Before filing, reading or closing an issue, or opening a PR: `docs/agents/issue-tracker.md` (Jira `EPMDEDP`, PRs on GitHub). A close always sets resolution Done.
- Before triage or labeling: `docs/agents/triage-labels.md` (default five labels).
- Before domain work: `docs/agents/domain.md` (glossary and ADRs, when they exist).

## Build & Test

```
make build        # → dist/krci
make test         # race detector + coverage
make lint         # golangci-lint v2
make lint-fix     # auto-fix formatting
make ci           # lint → test → build
make e2e          # e2e tables: GROUP=<group> FILTER=offline needs no portal (e2e/README.md)
make changelog    # CHANGELOG.md from git history (git-chglog, config in .chglog/)
```

Tools install into `bin/` as `<tool>-<version>`. CI caches `bin/` with `.github/actions/tools`; the key is `make tools-key TOOLS=...`. A new tool needs a `TOOL_VERSION_<tool>` in the `Makefile`.

## Release

- `make changelog NEXT_RELEASE_TAG=X.Y.Z`, commit `CHANGELOG.md`, tag `vX.Y.Z` on that commit. `release.yml` fails when `CHANGELOG.md` has no section for the tag.
- `CHANGELOG.md` is generated from commit titles; never hand-edit it. A commit appears under its type: `feat`, `fix`, `refactor`, `style`, `test`, `chore`, `docs`. Write the title as the changelog line.
- GitHub release notes: `changelog` groups of `.goreleaser.yaml`, the same as `krci-mcp-server`.
- A change of JSON output or flags that a script sees goes in the command doc under `docs/` and in `docs/upgrading.md` under the release that ships it, not in `CHANGELOG.md`.

## Architecture

Portal-only: CLI talks exclusively to the portal REST API (Bearer idToken). No direct K8s access.

- `internal/portal/` — portal services over the generated REST client (`restapi/`), portal config
- `internal/auth/` — OIDC token provider (login, refresh, env-var override)
- `internal/cmdutil/Factory` — lazy-init: IOStreams, Config, TokenProvider, RestClient, Services (`portal.Services` over RestClient)
- `internal/cmdutil/validate.go` — shared validators
- `internal/config/` — Viper-based config: flags > env vars > config file > defaults. `Config.CommandNamespace` is the one namespace resolution.
- `internal/termseq/` — the terminal sequence policy: which SGR parameters and OSC 8 targets pass. Both the streams and the output primitives call it.
- `internal/iostreams/` — process streams. `FromWriters` builds stdout and stderr as the terminal policy (`terminal.go`: what may reach a terminal) followed by one colour profile; `New` is the raw form for tests. Write styled text with `fmt`; `lipgloss.Fprint*` is banned.
- `internal/output/` — terminal primitives (`Cell`, tables, detail lines, headings, styles); each takes an `io.Writer` and the TTY state. No `-o` knowledge. A `Cell`'s styled form is built only here; cluster text enters through `Text`, `Hyperlink` and the color constructors.
- `pkg/cmd/internal/render/` — the CLI output contract: `-o` names, validation and dispatch, the `{schemaVersion, data}` and error envelopes, the auth-error prefix. Every `-o` decision goes through it; the JSON and YAML encoders stay in `output`.
- `pkg/cmd/<group>/<verb>/` — commands export `NewCmd<Verb>(f, runF)`. Follow existing as examples.

depguard and forbidigo (rules in `.golangci.yml`) enforce the module boundaries; each rule's `desc` or `msg` states its boundary. Commands get portal services, scoped to the configured target, from `Factory.Services`; they neither import `restapi` or `internal/config` nor read `Factory.RestClient` or `Factory.Config`. Exceptions: `root.go` imports config only to register its flags; `login.go` reads `Factory.Config` and calls the portal config endpoints. Tests and `cmdtest` are exempt from these rules.

### Factory validation gate

The Factory validates all required backend configuration before creating RestClient:
`PortalURL`, `ClusterName`, `Namespace`. Commands never see invalid state.

### Global flags

- `--portal-url` (`KRCI_PORTAL_URL`). Issuer, cluster and default namespace are auto-discovered on login.
- `--namespace`, `-n`: namespace of the command; never saved. Precedence: `--namespace` > `KRCI_NAMESPACE` > `namespace` in `config.yaml`. `Factory.Services` puts it in `portal.Target.Namespace`; every route that takes a namespace gets it. Sonar routes and the SCA routes take none; `sca get|components|findings` without `--branch` read the Project in the command namespace.

### Public OIDC issuer

Issuer URL comes from portal `GET /rest/v1/config/oidc` (unauthenticated) — public metadata per OIDC Discovery.

## Portal API client (OpenAPI)

`internal/portal/openapi/spec.json` is a byte copy of the portal contract document
at `PORTAL_API_VERSION` (Makefile); `internal/portal/restapi/api_gen.go` is generated
from it. **Never hand-edit them.** To move to a new contract: set `PORTAL_API_VERSION`
to the krci-portal commit SHA or release tag, run `make generate`, commit both files.
`make verify-spec` (CI) fails when the copy or the client differs from that ref.
`internal/portal/openapi/overlay.yaml` patches the spec in memory for a schema the
generator reads wrongly; `config.yaml` names it, and `strict` fails the generate
when an action matches nothing. Check each action on a new contract.

The binary embeds `spec.json`; `portal.ContractVersion` is its `info.version`.
On a new `info.version`, set it in `README.md`, `docs/pipelinerun.md` and
`cmd/krci/testdata/contract/fixtures/config.json`, then regenerate the `version`
goldens with `go test ./cmd/krci -run TestContract -update`; tests fail until
they match.

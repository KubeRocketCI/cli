# `krci deployment` — Deployments

Inspect Deployments (`CDPipeline` resources) and their environments. Each
command is one call of a Deployments route of the KubeRocketCI API.

**Alias:** `dp`

## Subcommands

| Command                     | Purpose                                                          |
|-----------------------------|------------------------------------------------------------------|
| `deployment list` (`ls`)    | List the deployments of a namespace, one page                    |
| `deployment get <name>`     | Show a deployment, its projects and its environments in order    |

Both accept `-o, --output` with `table` (default) or `json`; the value is
checked before the Portal call.

Both take the global flag `--namespace` (`-n`) and send its value as
`namespace`. With no `--namespace`, the CLI sends no `namespace`, and the
Portal default namespace applies; `KRCI_NAMESPACE` and `namespace` in
`config.yaml` do not apply. See [Namespace](../README.md#namespace).

Both need a Portal with the Deployments routes (API contract 2.6.0). Against
an older Portal they fail with
`portal has no endpoint for this command (...); upgrade the portal`.

## `deployment list`

```bash
krci deployment list
krci deployment list --limit 10
krci deployment list --cursor <nextCursor> -o json
```

| Flag       | Description                                                                 |
|------------|-----------------------------------------------------------------------------|
| `--limit`  | Maximum number of deployments on the page, 1 to 100; default 50 (the API default) |
| `--cursor` | The `nextCursor` of the last `-o json` answer, to read the next page        |

`--limit` is sent as given; the API checks the range. Out of range:
``Error: The input is not valid. `limit` must be 100 or less.``

```
NAME           PROJECTS                                         ENVIRONMENTS      STATUS    AVAILABLE
my-pipeline    payments-api, payments-ui, payments-db +1 more   dev → qa → prod   created   Yes
shared-infra   cert-manager, ingress-nginx, external-dns        dev               created   Yes
```

Columns:
- **NAME** — on a terminal, a link to the deployment page of the Portal
- **PROJECTS** — truncated after three items with a `+N more` suffix
- **ENVIRONMENTS** — environment names in promotion order, joined with ` → `
- **STATUS** — the status the platform reports; `-` when none
- **AVAILABLE** — `Yes` once the platform has set up the deployment

An empty list prints `No deployments found`. When more deployments exist, a
note on stderr says so; read the next page with the `nextCursor` of
`-o json` and `--cursor`.

## `deployment get`

```bash
krci deployment get my-pipeline
```

`<name>` uses lowercase letters, digits and `-`, starts and ends with a letter
or digit, and has at most 63 characters. Invalid input fails with exit `1`
before contacting the Portal: `<name> is not a valid deployment name: …`.
An unknown name shows the message of the API:
`The namespace <namespace> has no Deployment <name>.`

```
Name:         my-pipeline
Namespace:    edp-delivery
Projects:     payments-api, payments-ui, payments-db, payments-worker
Environments: dev → qa → prod
Description:  Payments delivery pipeline
Status:       created
Available:    true
Portal URL:   https://portal.example.com/c/core/cdpipelines/edp-delivery/my-pipeline
```

`Description`, `Message` (the detailed message of a failed status) and
`Portal URL` are shown when the deployment has them. The details of one
environment: [`krci env get`](env.md).

## JSON output

The answer of the API: the same JSON value, field order kept; field rules:
[json-schemas.md](json-schemas.md#krci-deployment-get-name).

```bash
krci deployment get my-pipeline -o json
```

```json
{
  "name": "my-pipeline",
  "namespace": "edp-delivery",
  "description": "Payments delivery pipeline",
  "projects": ["payments-api", "payments-ui", "payments-db", "payments-worker"],
  "environments": ["dev", "qa", "prod"],
  "status": "created",
  "message": null,
  "available": true,
  "portalUrl": "https://portal.example.com/c/core/cdpipelines/edp-delivery/my-pipeline"
}
```

Agent workflow — the environments of a deployment, then one environment:

```bash
krci deployment get my-pipeline -o json | jq -r '.environments[]'
krci env get my-pipeline dev
```

# Changelog

Changes of `krci` that a user or a script sees. Release notes of each tag
list the commits on GitHub.

## Unreleased

### Added

- Global flag `--namespace`, short `-n`: the namespace of the command. It is
  not saved. See [Namespace](README.md#namespace).
- `pipelinerun stop <name>...`: stops 1 to 100 pipeline runs with one call.
  `-o json` prints the answer of the API: `results` (`namespace`, `name`,
  `result`, `reason`) and `summary`. Exit `1` when a run failed to stop;
  `stopping` and `skipped` exit `0`. See
  [docs/pipelinerun.md](docs/pipelinerun.md#pipelinerun-stop).

### Changed

- krci pins KubeRocketCI API contract 2.6.0.
- `pipelinerun list`, `get`, `logs`, `start` and `project build` send no
  `namespace` with no `--namespace`, and the Portal default namespace applies.
  Before, they sent the configured namespace (`KRCI_NAMESPACE` or `namespace`
  in `config.yaml`). To keep a namespace that is not the Portal default, pass
  `--namespace`.
- An error answer of the API with a reason tag shows the message of the API as
  is, on stderr and in the `-o json` error output, also for a tag that krci
  does not know. Before, a 404 with an unknown tag showed as
  `project '<name>' not found` or `pipeline '<name>' not found`, and other
  statuses with an unknown tag showed a generic message.
- `namespace not configured` names `--namespace` as one way to set it. With
  `--namespace`, no configured namespace is needed.

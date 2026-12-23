<a name="unreleased"></a>
## [Unreleased]


<a name="v0.27.0"></a>
## [v0.27.0] - 2026-12-22
### Bug Fixes

- Exit 1 when a list names an unknown project or environment

### Testing

- Run the e2e tables with a script instead of agents

### Routine

- Use one agent for small diffs in the CI review

### Documentation

- Correct the API client and the config endpoints


<a name="v0.26.0"></a>
## [v0.26.0] - 2026-12-22
### Features

- Show the API contract versions in krci version
- Add env deploy to start a Deploy run
- Add branch find and show the Git tag of a build run
- Read env projects from the deployed state route with platform field names
- Show autoDeploy and the requested Versions in pipelinerun get
- Add pipelinerun rerun to run a PipelineRun again
- Show rerunOf and require the Portal API contract minor version

### Routine

- Generate CHANGELOG.md for v0.26.0
- Pin Portal API contract 4.0.0, bump oapi-codegen to v2.9.0

### BREAKING CHANGE:


env projects makes one call of the deployed state route. In -o json the fields
name, status, version, valuesOverride and imageTag are gone. The rows carry project, deployed,
deployedVersion, health, sync, customValues, versionSource, latestVersion and stableVersion.
Health and sync keep the Argo CD case. The table shows project, deployed version, health, sync,
latest and stable.


<a name="v0.25.0"></a>
## [v0.25.0] - 2026-12-16
### Features

- Print the error tag and request id of branch create
- Add branch create to create a Branch of a Project
- Pin Portal API contract 3.1.0

### Bug Fixes

- Quote the branch name of the branch_exists hint for the shell
- Accept only 201 as the success of branch create
- Show the Portal message of an error envelope, not the raw body

### Testing

- Run e2e branch create rows only on request, with per-run names
- Use the Portal invalid_input text for a name ending with a dot

### Routine

- Generate CHANGELOG.md for v0.25.0

### Documentation

- List branch create in the README commands and namespace tables
- Bound the branch create wait loop and stop it on a krci failure
- Name a full commit hash and no release branch in branch create


<a name="v0.24.0"></a>
## [v0.24.0] - 2026-12-16
### Features

- Name the needed Portal release for contract 3.0.0
- Call sca and sonar on the contract 3.0.0 routes
- Start, build and stop runs on the contract 3.0.0 routes
- Pin Portal API contract 3.0.0

### Bug Fixes

- Keep the Dependency-Track prefix off the Project read
- End pipelinerun stop on a missing route or no answer
- Cap the sca page size at the Portal limit of 100
- Refuse a dot Branch segment in the sca commands

### Code Refactoring

- Map SCA projects of list and get in one place
- Map the SCA project detail without the list type
- Read the default Branch in one place
- Build sca and sonar against the contract 3.0.0 client

### Routine

- Generate CHANGELOG.md for v0.24.0


<a name="v0.23.0"></a>
## [v0.23.0] - 2026-12-15
### Features

- Show the Portal message for build and start error tags

### Routine

- Generate CHANGELOG.md for v0.23.0
- Generate CHANGELOG.md with git-chglog


<a name="v0.22.0"></a>
## [v0.22.0] - 2026-12-15
### Features

- Read deployments over the Deployments routes
- Add branch list and branch get commands
- Read project list and get from the Projects routes
- Move env list and get to Environments routes
- Add pipelinerun stop command
- Pin contract 2.6.0, add --namespace, show API errors as is
- Move to Portal API contract 2; check its major version

### Bug Fixes

- Send the command namespace on every namespaced route
- Name the object of a 404 with no reason on every read verb
- One name rule per noun of the read routes
- Same paging flags and notes on the four list commands
- Refuse a deployment or env name over 63 characters
- Read the pipelineRun of the start answer, not row

### Code Refactoring

- One raw-answer type pattern and one resource helper file
- One page query for the four list routes

### Testing

- Print one line when a doc misses the contract version

### Routine

- Pin the Portal contract 1.3.0

### Documentation

- State what KubeRocketCI 3.15 and 3.16 answer
- One changelog block per command and e2e rows for new verbs
- Add agent docs for the issue tracker, labels and domain

### BREAKING CHANGE:


JSON fields of deployment list and get: applications is
projects; stages is environments, a list of environment names (no
environment objects); detailedMessage is message; new portalUrl;
description and message are null when empty. deployment list -o json is
an object with items and nextCursor, not an array. With no --namespace
the configured namespace is no longer sent.

env get, env pods, env events and deployment get with


<a name="v0.21.0"></a>
## [v0.21.0] - 2026-12-11
### Features

- Show source branch, deployment, environment and Task message
- Rename prNumber to changeNumber; use the new API calls

### Bug Fixes

- Reject an empty filter value of pipelinerun list and logs

### Testing

- Unset KRCI_TOKEN for the auth package tests

### Routine

- Propose SOURCE_BRANCH in the e2e fixture discovery
- Pin the Portal contract with the deprecated Tekton Results routes

### Documentation

- Add Linux and Windows install steps to README


<a name="v0.20.0"></a>
## [v0.20.0] - 2026-11-04
### Features

- keep cluster text on one row with its control characters visible
- sanitise and colour-profile every process stream
- cancel in-flight work on SIGINT and SIGTERM
- Add env pods and env events to inspect an environment namespace

### Bug Fixes

- report an unknown project first in project versions
- report the deployment and environment lookup errors first in deployment get and env get
- print an empty applications array in deployment list and get
- stop two tests failing under parallel load
- check the name and list only the deployment's own stages in deployment get
- keep environments of equal order in the portal's list order
- reject a portal response that is not JSON and cap response bodies
- print empty stage and quality gate arrays in deployment get
- time the session by the ID token and keep a failed refresh final
- always call the identity provider when refreshing the token
- resolve the stored token once per process under a lock
- never create an encryption key when reading the token
- keep the token file when the encryption key cannot be loaded
- accept the token only when the portal returns the cluster config
- print the error envelope when auth status cannot load the config
- run the make targets on the go.mod toolchain
- install the pinned tools into the repo bin under make -C and only when missing
- keep cluster text from passing as the CLI's own terminal styling
- widen the SGR allow list and share the sequence limits
- select archived runs with an unclassified end reason in --status failed
- require HTTPS or loopback for the portal URL and refuse unsafe redirects
- send a stored token only to its bound portal
- serialise token store access so a corrupt file warns once
- validate the OAuth callback state before honouring an error callback
- print the login hint once on 401 and wrap not-found rewrites
- map Portal gateway statuses to one upstream-unavailable error
- Reject positional arguments in commands that take none

### Code Refactoring

- remove unreachable nil checks of portal JSON responses
- build the pipeline-run and build services from the portal services
- build the project, deployment and env services from the portal services
- build the sonar and sca services from the portal services
- verify the session through the portal services
- add the portal service provider and Factory.Services
- move the sonar and sca colors out of output
- move the pipeline-run renderers to the pipelinerun command package
- remove the discovery pass-throughs to render
- give the json and table -o set one help text and one validator
- make render the only owner of -o formats and their error
- move the error envelope and auth prefix into render
- use one SchemaVersion for every JSON envelope
- replace output.RenderDetail with RenderBare and PrintDetailLines
- replace output.RenderList with render.RenderBare
- close the sonar and sca leftovers from the render reviews
- keep only the output contract in render
- print aligned detail pairs through output.PrintAligned
- give the section heading one home in output
- call output.PrintTable directly from the verbs
- make output.PrintTable take the TTY state
- migrate the sca verbs onto the shared render module
- extract the shared render helpers and migrate the sonar verbs
- truncate task logs on a copy of the pipeline-run result
- write auth diagnostics through an injected writer
- write token store diagnostics through an injected writer
- inject the clock used for running-run durations
- load configuration through an instance-owned Loader
- add a testable entry point for the CLI

### Testing

- pin the unknown -o error of project list, project get and deployment list
- pin the env not-found errors in the contract goldens
- pin the JSON contract of the project, deployment and env list verbs
- pin the JSON contract of the sonar and sca verbs
- pin the JSON contract of the end-to-end tested verbs
- Align e2e rows with current CLI messages

### Routine

- bump Go to 1.27.3
- bump Go to 1.26.9
- enforce the portal client, config and Factory field boundaries
- guard the render, output and cmdutil boundaries with depguard
- run the test suite once per CI job
- align the envelope message description in the vendored spec
- document the 502/503/504 gateway statuses in the vendored portal spec
- enforce package boundaries with depguard and forbidigo

### Documentation

- document the JSON contract of every -o verb and generate its inventory
- describe a never-scanned sca branch as not found


<a name="v0.19.0"></a>
## [v0.19.0] - 2026-10-06
### Bug Fixes

- Report an archived run with an unclassified end reason as Failed
- Report no_tasks for a finished run that scheduled no task
- Align pipelinerun and project build output with help and docs


<a name="v0.18.0"></a>
## [v0.18.0] - 2026-10-02
### Features

- Add --deployment and --env filters to pipelinerun list

### Bug Fixes

- Report a flag without a value before argument errors in every command
- Select live runs by stage labels and document Tekton Results limits


<a name="v0.17.0"></a>
## [v0.17.0] - 2026-09-29
### Features

- Add pipelinerun get --wait and pipeline results


<a name="v0.16.0"></a>
## [v0.16.0] - 2026-09-23
### Features

- Add auth status contract, Argo CD diagnostics, project versions


<a name="v0.15.0"></a>
## [v0.15.0] - 2026-09-18
### Features

- add krci project build command
- add the portal build service

### Code Refactoring

- map portal error reasons through a shared table
- share the pipelinerun helpers with other command groups
- unify Kubernetes-name validation behind one helper

### Testing

- read flag usage through a nil-safe helper in the sca tests

### Routine

- vendor the portal OpenAPI spec with the build operation


<a name="v0.14.0"></a>
## [v0.14.0] - 2026-05-07
### Features

- Add krci pipelinerun start command


<a name="v0.13.0"></a>
## [v0.13.0] - 2026-05-06
### Features

- Apply severity filtering server-side before results cap


<a name="v0.12.1"></a>
## [v0.12.1] - 2026-05-06
### Documentation

- Align terminology and clarify findings pagination
- Update documentation


<a name="v0.12.0"></a>
## [v0.12.0] - 2026-04-26
### Features

- Add krci env and project deployments commands


<a name="v0.11.0"></a>
## [v0.11.0] - 2026-04-24
### Features

- Move severity filtering to server-side with configurable timeout

### Code Refactoring

- Isolate Tekton Results types behind local projection


<a name="v0.10.0"></a>
## [v0.10.0] - 2026-04-23
### Features

- Add krci sca command group for Software Composition Analysis


<a name="v0.9.0"></a>
## [v0.9.0] - 2026-04-22
### Features

- Add e2e test harness for krci command groups
- Scope sonar queries to a named branch


<a name="v0.8.2"></a>
## [v0.8.2] - 2026-04-21
### Bug Fixes

- Show task tree and logs for most recent pipeline run


<a name="v0.8.1"></a>
## [v0.8.1] - 2026-04-21
### Bug Fixes

- Support git metadata from resultAnnotations JSON blob
- Restore empty columns in pipelinerun list for live runs

### Documentation

- Update documentation for CLI+AI
- Restructure README and add per-command documentation guides


<a name="v0.8.0"></a>
## [v0.8.0] - 2026-04-21
### Features

- Add krci sonar command group


<a name="v0.7.0"></a>
## [v0.7.0] - 2026-04-20
### Features

- Enriched pipelinerun list with live ones

### Code Refactoring

- Harden the enriched pipeline run listing

### Routine

- Update commit message pattern validation


<a name="v0.6.3"></a>
## [v0.6.3] - 2026-04-09
### Bug Fixes

- Validate string flags to prevent silent mis-parsing


<a name="v0.6.2"></a>
## [v0.6.2] - 2026-04-08
### Bug Fixes

- Attach task logs to failed tasks in --reason output


<a name="v0.6.1"></a>
## [v0.6.1] - 2026-04-08
### Testing

- Add comprehensive unit tests for login cluster config

### Documentation

- Clarify local development workflow with step-by-step instructions


<a name="v0.6.0"></a>
## [v0.6.0] - 2026-04-08
### Features

- Truncate failed task logs to last 25 lines in --reason output


<a name="v0.5.2"></a>
## [v0.5.2] - 2026-04-07
### Bug Fixes

- Normalize portal-url by trimming trailing slashes


<a name="v0.5.1"></a>
## [v0.5.1] - 2026-04-07
### Routine

- Regenerate REST client after optional apiVersion/kind fix


<a name="v0.5.0"></a>
## [v0.5.0] - 2026-04-07
### Features

- Migrate from tRPC client to OpenAPI/REST client


<a name="v0.4.0"></a>
## [v0.4.0] - 2026-04-05
### Features

- Add pipeline run list and get commands


<a name="v0.3.0"></a>
## [v0.3.0] - 2026-04-04
### Code Refactoring

- replace direct K8s access with portal tRPC API

### Routine

- Disable debug for review pipeline


<a name="v0.2.0"></a>
## [v0.2.0] - 2026-03-26
### Features

- Add claudecode reviewer pipeline

### Bug Fixes

- Remove inline comments for review pipeline
- Tune claudecode to work with subagents result
- Allow claudecode to run find
- Tune claudecode review pipeline
- Tune claudecode review pipeline

### Code Refactoring

- restructure CLI into pkg/cmd with factory pattern

### Documentation

- add installation instructions to README


<a name="v0.1.1"></a>
## [v0.1.1] - 2026-03-16
### Routine

- update golangci-lint to v2 and extend gitignore


<a name="v0.1.0"></a>
## v0.1.0 - 2026-03-16
### Features

- initial implementation of KubeRocketCI CLI

### Bug Fixes

- secure token storage and validate refresh issuer URL


[Unreleased]: https://github.com/KubeRocketCI/cli/compare/v0.27.0...HEAD
[v0.27.0]: https://github.com/KubeRocketCI/cli/compare/v0.26.0...v0.27.0
[v0.26.0]: https://github.com/KubeRocketCI/cli/compare/v0.25.0...v0.26.0
[v0.25.0]: https://github.com/KubeRocketCI/cli/compare/v0.24.0...v0.25.0
[v0.24.0]: https://github.com/KubeRocketCI/cli/compare/v0.23.0...v0.24.0
[v0.23.0]: https://github.com/KubeRocketCI/cli/compare/v0.22.0...v0.23.0
[v0.22.0]: https://github.com/KubeRocketCI/cli/compare/v0.21.0...v0.22.0
[v0.21.0]: https://github.com/KubeRocketCI/cli/compare/v0.20.0...v0.21.0
[v0.20.0]: https://github.com/KubeRocketCI/cli/compare/v0.19.0...v0.20.0
[v0.19.0]: https://github.com/KubeRocketCI/cli/compare/v0.18.0...v0.19.0
[v0.18.0]: https://github.com/KubeRocketCI/cli/compare/v0.17.0...v0.18.0
[v0.17.0]: https://github.com/KubeRocketCI/cli/compare/v0.16.0...v0.17.0
[v0.16.0]: https://github.com/KubeRocketCI/cli/compare/v0.15.0...v0.16.0
[v0.15.0]: https://github.com/KubeRocketCI/cli/compare/v0.14.0...v0.15.0
[v0.14.0]: https://github.com/KubeRocketCI/cli/compare/v0.13.0...v0.14.0
[v0.13.0]: https://github.com/KubeRocketCI/cli/compare/v0.12.1...v0.13.0
[v0.12.1]: https://github.com/KubeRocketCI/cli/compare/v0.12.0...v0.12.1
[v0.12.0]: https://github.com/KubeRocketCI/cli/compare/v0.11.0...v0.12.0
[v0.11.0]: https://github.com/KubeRocketCI/cli/compare/v0.10.0...v0.11.0
[v0.10.0]: https://github.com/KubeRocketCI/cli/compare/v0.9.0...v0.10.0
[v0.9.0]: https://github.com/KubeRocketCI/cli/compare/v0.8.2...v0.9.0
[v0.8.2]: https://github.com/KubeRocketCI/cli/compare/v0.8.1...v0.8.2
[v0.8.1]: https://github.com/KubeRocketCI/cli/compare/v0.8.0...v0.8.1
[v0.8.0]: https://github.com/KubeRocketCI/cli/compare/v0.7.0...v0.8.0
[v0.7.0]: https://github.com/KubeRocketCI/cli/compare/v0.6.3...v0.7.0
[v0.6.3]: https://github.com/KubeRocketCI/cli/compare/v0.6.2...v0.6.3
[v0.6.2]: https://github.com/KubeRocketCI/cli/compare/v0.6.1...v0.6.2
[v0.6.1]: https://github.com/KubeRocketCI/cli/compare/v0.6.0...v0.6.1
[v0.6.0]: https://github.com/KubeRocketCI/cli/compare/v0.5.2...v0.6.0
[v0.5.2]: https://github.com/KubeRocketCI/cli/compare/v0.5.1...v0.5.2
[v0.5.1]: https://github.com/KubeRocketCI/cli/compare/v0.5.0...v0.5.1
[v0.5.0]: https://github.com/KubeRocketCI/cli/compare/v0.4.0...v0.5.0
[v0.4.0]: https://github.com/KubeRocketCI/cli/compare/v0.3.0...v0.4.0
[v0.3.0]: https://github.com/KubeRocketCI/cli/compare/v0.2.0...v0.3.0
[v0.2.0]: https://github.com/KubeRocketCI/cli/compare/v0.1.1...v0.2.0
[v0.1.1]: https://github.com/KubeRocketCI/cli/compare/v0.1.0...v0.1.1

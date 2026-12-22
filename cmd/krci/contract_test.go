package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/pkg/cmd/root"
)

var update = flag.Bool("update", false, "rewrite contract goldens")

// fixedNow is the Factory clock of every row.
var fixedNow = time.Date(2026, 1, 2, 10, 2, 3, 0, time.UTC)

const (
	contractDir = "testdata/contract"
	fixturesDir = contractDir + "/fixtures"

	formatJSON    = "json"
	formatUnknown = "xml"

	cmdPipelineRunList  = "pipelinerun list"
	cmdPipelineRunGet   = "pipelinerun get"
	cmdPipelineRunLogs  = "pipelinerun logs"
	cmdPipelineRunStart = "pipelinerun start"
	cmdPipelineRunRerun = "pipelinerun rerun"
	cmdProjectBuild     = "project build"
	cmdEnvGet           = "env get"
	cmdEnvProjects      = "env projects"
	cmdEnvDeploy        = "env deploy"
	cmdEnvPods          = "env pods"
	cmdEnvEvents        = "env events"
	cmdAuthStatus       = "auth status"
	cmdVersion          = "version"
	cmdSonarList        = "sonar list"
	cmdSonarGet         = "sonar get"
	cmdSonarGate        = "sonar gate"
	cmdSonarIssues      = "sonar issues"
	cmdSCAList          = "sca list"
	cmdSCAGet           = "sca get"
	cmdSCAComponents    = "sca components"
	cmdSCAFindings      = "sca findings"

	cmdProjectList        = "project list"
	cmdProjectGet         = "project get"
	cmdProjectVersions    = "project versions"
	cmdProjectDeployments = "project deployments"
	cmdDeploymentList     = "deployment list"
	cmdDeploymentGet      = "deployment get"
	cmdEnvList            = "env list"

	cmdPipelineRunStop = "pipelinerun stop"
	stopRunA           = "build-my-app-main-r1n2g"
	stopRunB           = "review-my-app-main-r3n4g"
	stopRunDotted      = "my.run"

	nameUnauthorized        = "unauthorized"
	nameUnknownFormat       = "unknown-format"
	nameNotFound            = "not-found"
	nameInsecurePortalURL   = "insecure-portal-url"
	nameNamespaceFlag       = "namespace-flag"
	nameUnknownReason       = "unknown-reason"
	nameNotFoundNoReason    = "not-found-no-reason"
	nameCursorSwallowsAFlag = "cursor-swallows-a-flag"

	nameDeploymentNotFound = "deployment-not-found"
	nameEnvNotFound        = "env-not-found"

	runSucceeded    = "review-my-app-main-s1a2b"
	runFailed       = "build-my-app-main-f9x8y"
	runFailedNoStep = "deploy-demo-dev-n0p0d"
	runRerun        = "build-my-app-main-r9e5t"
	runDeploy       = "deploy-demo-dev-k4m2p"
	runDeployAuto   = "deploy-demo-dev-p3q4r"

	sourceBranch = "feature-x"

	startPipeline = "my-app-release"
	buildProject  = "my-app"
	scanProject   = "my-app"
	projectName   = "my-app"

	baseCluster       = "in-cluster"
	baseNamespace     = "ns"
	selectedNamespace = "team-b"

	kindCDPipeline = "CDPipeline"

	envDeployment = "my-pipeline"
	envName       = "dev"
	missingEnv    = "prod"
	envNamespace  = "my-pipeline-dev"

	pathDeployments   = "/rest/v1/deployments"
	deploymentsCursor = "eyJvIjoxfQ"

	pathResources = "/rest/v1/resources/"
	pathList      = pathResources + "list"
	pathGet       = pathResources + "get"
	pathRuns      = "/rest/v1/pipelineruns"
	pathConfig    = "/rest/v1/config"

	pathSonarList   = "/rest/v1/sonar/projects"
	pathSonarGet    = pathSonarList + "/" + scanProject
	pathSonarGate   = pathSonarGet + "/quality-gate"
	pathSonarIssues = pathSonarGet + "/issues"
	pathSCAList     = "/rest/v1/sca/projects"
	pathSCAGet      = "/rest/v1/projects/" + scanProject + "/branches/main/sca"
	pathSCARelease  = "/rest/v1/projects/" + scanProject + "/branches/release/1.0/sca"
	// pathSCAReleaseSent is pathSCARelease as sent: the slash of the branch is %2F.
	pathSCAReleaseSent = "/rest/v1/projects/" + scanProject + "/branches/release%2F1.0/sca"
	pathSCAComponents  = pathSCAGet + "/components"
	pathSCAFindings    = pathSCAGet + "/findings"

	pathEnvironments = "/rest/v1/deployments/" + envDeployment + "/environments"
	pathDeploy       = pathEnvironments + "/" + envName + "/deploys"
	deployAppVersion = "my-app=main-20260102-100000"
	deployWebVersion = "my-web=2.0.1"
	envCursor        = "eyJrIjpbMCwiZGV2Il19"
	envQA            = "qa"
	envFailed        = "perf"

	pathProjects       = "/rest/v1/projects"
	projectsCursor     = "eyJhZnRlciI6Im15LWFwcCJ9"
	invalidProjectName = "My_App"

	cmdBranchList     = "branch list"
	cmdBranchGet      = "branch get"
	pathBranches      = "/rest/v1/projects/" + projectName + "/branches"
	branchCursor      = "eyJ2IjoxLCJrIjpbIm1haW4iXX0"
	branchRelease     = "release/1.0"
	branchTwoSlashes  = "feature/team/x"
	branchStale       = "feature/gone"
	nameBranchSlash   = "slash-in-name"
	nameBranch403     = "permission-denied"
	nameBranchMissing = "project-not-found"

	cmdBranchFind   = "branch find"
	pathBranchFind  = "/rest/v1/branches"
	featureBranch   = "feature/login"
	findCursor      = "eyJ2IjoxLCJxIjoieGdUVkxaa3Y3aWkxQ3lZbFU0bVR2VSIsImsiOlsibXktYXBwIl0sIm4iOiJteS1hcHAtbWFpbiJ9"
	nameBranchFound = "three-projects"

	cmdBranchCreate   = "branch create"
	branchNew         = "feature/login"
	branchNewRelease  = "release/0.4.3"
	fromCommit        = "4f2a9c81e7d03b6a5c19f8e2d7b40a3c6e951d28"
	buildPipelineName = "my-build"
	reviewPipeline    = "my-review"

	requestID = "0f8fad5b-d9cb-469f-a165-70867728950e"
)

// longBranch is one character over the 253 of a Git branch name of the API.
var longBranch = strings.Repeat("b", 254)

// longName is one character over the 63 a label value may hold: a label
// selector with it answers 400, a get by it 404.
var longName = strings.Repeat("l", 64)

// dottedName is a DNS-1123 subdomain that is not a DNS-1123 label.
const dottedName = "my.app"

// envToken is the default KRCI_TOKEN: an unsigned JWT that expires in 2100.
var envToken = base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`)) + "." +
	base64.RawURLEncoding.EncodeToString([]byte(
		`{"email":"dev@example.com","name":"Dev User","groups":["developers"],"exp":4102444800}`)) + "."

// contractRow is one run of the CLI. format is the -o value, required; table is
// not golden-tested. env overrides the base environment; an empty value blanks
// the variable. config is the content of config.yaml in the isolated config
// directory; empty writes no file.
type contractRow struct {
	cmd      string
	args     []string
	format   string
	fixture  string
	env      map[string]string
	config   string
	wantExit int
	name     string
}

func (r contractRow) argv() []string {
	return slices.Concat(strings.Fields(r.cmd), r.args, []string{"-o", r.format})
}

// id is the subtest name and the golden path relative to contractDir, without
// the stream extension.
func (r contractRow) id() string {
	return strings.ReplaceAll(r.cmd, " ", "_") + "/" + r.name
}

// goldenPath returns the path of the golden file of one stream: stdout or
// stderr.
func (r contractRow) goldenPath(stream string) string {
	return filepath.Join(contractDir, filepath.FromSlash(r.id())+"."+stream)
}

type reasonRow struct {
	cmd    string
	reason string
	status int
}

func (r reasonRow) fixture() string {
	verb := strings.Fields(r.cmd)[1]

	return verb + "-" + strings.ReplaceAll(r.reason, "_", "-")
}

const statusPhraseSuffix = "-status-phrase"

var reasonRows = []reasonRow{
	{cmdProjectBuild, "project_not_found", http.StatusNotFound},
	{cmdProjectBuild, "branch_not_found", http.StatusNotFound},
	{cmdProjectBuild, "branch_ambiguous", http.StatusConflict},
	{cmdProjectBuild, "branch_not_ready", http.StatusConflict},
	{cmdProjectBuild, "build_pipeline_not_configured", http.StatusBadRequest},
	{cmdProjectBuild, "git_server_not_found", http.StatusNotFound},
	{cmdProjectBuild, "gitlab_ci_not_supported", http.StatusBadRequest},
	{cmdProjectBuild, "managed_param_override", http.StatusBadRequest},
	{cmdProjectBuild, "trigger_template_not_found", http.StatusNotFound},
	{cmdProjectBuild, "build_template_misconfigured", http.StatusBadRequest},
	{cmdProjectBuild, "build_in_progress", http.StatusConflict},
	{cmdProjectBuild, "list_truncated", http.StatusInternalServerError},
	{cmdPipelineRunStart, "pipeline_not_found", http.StatusNotFound},
	{cmdPipelineRunStart, "trigger_template_not_found", http.StatusNotFound},
	{cmdPipelineRunStart, "malformed_trigger_template_label", http.StatusBadRequest},
	{cmdPipelineRunRerun, "managed_param_override", http.StatusBadRequest},
	{cmdPipelineRunRerun, "param_not_declared", http.StatusBadRequest},
	{cmdPipelineRunRerun, "pipelinerun_not_found", http.StatusNotFound},
	{cmdPipelineRunRerun, "pipeline_not_found", http.StatusNotFound},
	{cmdPipelineRunRerun, "branch_not_found", http.StatusNotFound},
	{cmdPipelineRunRerun, "project_not_found", http.StatusNotFound},
	{cmdPipelineRunRerun, "build_in_progress", http.StatusConflict},
	{cmdPipelineRunRerun, "deploy_in_progress", http.StatusConflict},
	{cmdPipelineRunRerun, "rerun_superseded", http.StatusConflict},
	{cmdPipelineRunRerun, "branch_not_ready", http.StatusConflict},
	{cmdPipelineRunRerun, "branch_stale", http.StatusConflict},
	{cmdPipelineRunRerun, "permission_denied", http.StatusForbidden},
	{cmdEnvDeploy, "permission_denied", http.StatusForbidden},
	{cmdEnvDeploy, "deployment_not_found", http.StatusNotFound},
	{cmdEnvDeploy, "environment_not_found", http.StatusNotFound},
	{cmdEnvDeploy, "version_not_found", http.StatusBadRequest},
	{cmdEnvDeploy, "deploy_in_progress", http.StatusConflict},
	{cmdEnvDeploy, "deploy_template_not_found", http.StatusConflict},
	{cmdEnvDeploy, "deploy_template_misconfigured", http.StatusConflict},
	{cmdEnvDeploy, "project_version_missing", http.StatusBadRequest},
	{cmdEnvDeploy, "project_not_in_deployment", http.StatusBadRequest},
	{cmdEnvDeploy, "invalid_input", http.StatusBadRequest},
}

var deployArgs = []string{envDeployment, envName, "--version", deployAppVersion, "--version", deployWebVersion}

func reasonContractRows(rows []reasonRow) []contractRow {
	out := make([]contractRow, 0, 2*len(rows))

	for _, r := range rows {
		args := []string{buildProject, "--branch", "main"}

		switch r.cmd {
		case cmdPipelineRunStart:
			args = []string{startPipeline}
		case cmdPipelineRunRerun:
			args = []string{runFailed}
		case cmdEnvDeploy:
			args = deployArgs
		}

		name := strings.ReplaceAll(r.reason, "_", "-")
		out = append(out,
			contractRow{cmd: r.cmd, args: args, format: formatJSON, fixture: r.fixture(), wantExit: 1, name: name},
			contractRow{cmd: r.cmd, args: args, format: formatJSON, fixture: r.fixture() + statusPhraseSuffix,
				wantExit: 1, name: name + statusPhraseSuffix})
	}

	return out
}

var contractRows = slices.Concat(verbRows, reasonContractRows(reasonRows))

var verbRows = []contractRow{
	{cmd: cmdPipelineRunList, format: formatJSON, fixture: "runs", name: "page"},
	{cmd: cmdPipelineRunList, args: []string{"--project", projectName, "--pr", "42", "--type", "review", "--status", "failed"},
		format: formatJSON, fixture: "runs-review", name: "review-of-change"},
	{cmd: cmdPipelineRunList, args: []string{"--project", projectName, "--source-branch", sourceBranch},
		format: formatJSON, fixture: "runs-source-branch", name: "source-branch"},
	{cmd: cmdPipelineRunList, args: []string{"--source-branch", sourceBranch}, format: formatJSON, fixture: "none",
		wantExit: 1, name: "source-branch-without-project"},
	{cmd: cmdPipelineRunList, args: []string{"--project", projectName, "--type", "build"}, format: formatJSON,
		fixture: "runs-rerun", name: "rerun-of"},
	{cmd: cmdPipelineRunList, args: []string{"--type", "deploy", "--deployment", "demo"}, format: formatJSON,
		fixture: "runs-deploy", name: "deploy-runs"},
	{cmd: cmdPipelineRunList, args: []string{"--deployment", "ghost"}, format: formatJSON,
		fixture: "runs-empty-deployment-404", wantExit: 1, name: nameDeploymentNotFound},
	{cmd: cmdPipelineRunList, args: []string{"--deployment", envDeployment, "--env", missingEnv}, format: formatJSON,
		fixture: "runs-empty-env-404", wantExit: 1, name: nameEnvNotFound},
	{cmd: cmdPipelineRunList, args: []string{"--deployment", envDeployment, "--env", envQA}, format: formatJSON,
		fixture: "runs-empty-env", name: "env-without-runs"},
	{cmd: cmdPipelineRunList, args: []string{"--project", projectName, "--type", "deploy"}, format: formatJSON,
		fixture: "none", wantExit: 1, name: "project-with-type-deploy"},
	{cmd: cmdPipelineRunList, format: formatJSON, fixture: "runs-live-only", name: "live-only-new-values"},
	{cmd: cmdPipelineRunList, format: formatJSON, fixture: "runs-401", wantExit: 1, name: nameUnauthorized},
	{cmd: cmdPipelineRunList, format: formatUnknown, fixture: "none", wantExit: 1, name: nameUnknownFormat},
	{cmd: cmdPipelineRunList, args: []string{"--namespace", selectedNamespace}, format: formatJSON,
		fixture: "runs-namespace", name: nameNamespaceFlag},
	{cmd: cmdPipelineRunList, args: []string{"--namespace", selectedNamespace}, format: formatJSON,
		env: map[string]string{"KRCI_NAMESPACE": ""}, fixture: "runs-namespace", name: "namespace-flag-no-config"},
	{cmd: cmdPipelineRunList, format: formatJSON, env: map[string]string{"KRCI_NAMESPACE": ""}, fixture: "none",
		wantExit: 1, name: "no-namespace"},
	{cmd: cmdPipelineRunList, args: []string{"-n", "Team_B"}, format: formatJSON, fixture: "none", wantExit: 1,
		name: "invalid-namespace"},
	{cmd: cmdPipelineRunList, format: formatJSON, env: map[string]string{"KRCI_NAMESPACE": "Team_B"}, fixture: "none",
		wantExit: 1, name: "invalid-configured-namespace"},
	{cmd: cmdPipelineRunList, args: []string{"--namespace="}, format: formatJSON, fixture: "none", wantExit: 1,
		name: "empty-namespace"},

	{cmd: cmdPipelineRunGet, args: []string{runSucceeded}, format: formatJSON, fixture: "run-succeeded", name: "succeeded"},
	{cmd: cmdPipelineRunGet, args: []string{runRerun}, format: formatJSON, fixture: "run-rerun", name: "rerun-of"},
	{cmd: cmdPipelineRunGet, args: []string{runDeploy}, format: formatJSON, fixture: "run-deploy", name: "deploy-manual"},
	{cmd: cmdPipelineRunGet, args: []string{runDeployAuto}, format: formatJSON, fixture: "run-deploy-auto",
		name: "deploy-auto"},
	{cmd: cmdPipelineRunGet, args: []string{runSucceeded, "-n", selectedNamespace}, format: formatJSON,
		fixture: "run-namespace", name: nameNamespaceFlag},
	{cmd: cmdPipelineRunGet, args: []string{runFailed}, format: formatJSON, fixture: "run-failed", name: "failure-cause"},
	{cmd: cmdPipelineRunGet, args: []string{runFailedNoStep}, format: formatJSON, fixture: "run-failed-no-step",
		name: "task-failed-no-step"},
	{cmd: cmdPipelineRunGet, args: []string{runFailed, "--wait"}, format: formatJSON, fixture: "run-failed",
		wantExit: 1, name: "wait-failed"},
	{cmd: cmdPipelineRunGet, args: []string{"ghost"}, format: formatJSON, fixture: "run-404", wantExit: 1,
		name: nameNotFound},
	{cmd: cmdPipelineRunGet, args: []string{runFailed}, format: formatJSON, fixture: "run-403", wantExit: 1,
		name: "permission-denied"},
	{cmd: cmdPipelineRunGet, args: []string{runSucceeded}, format: formatJSON, fixture: "run-succeeded",
		env: map[string]string{"KRCI_TOKEN": ""}, wantExit: 1, name: "no-token"},

	{cmd: cmdPipelineRunLogs, args: []string{runFailed, "--task", "compile", "--step", "build", "--lines", "50",
		"--contains", "build"}, format: formatJSON, fixture: "logs", name: "available"},
	{cmd: cmdPipelineRunLogs, args: []string{runFailed, "--task", "compile"}, format: formatJSON,
		fixture: "logs-not-ready", name: "not-archived-yet"},
	{cmd: cmdPipelineRunLogs, args: []string{runFailed, "--task", "compile", "-n", selectedNamespace}, format: formatJSON,
		fixture: "logs-namespace", name: nameNamespaceFlag},
	{cmd: cmdPipelineRunLogs, args: []string{runFailed, "--task", "compile", "--contains", "panic"}, format: formatJSON,
		fixture: "logs-no-match", name: "no-match"},
	{cmd: cmdPipelineRunLogs, args: []string{runFailed, "--task", "lint"}, format: formatJSON, fixture: "logs-404",
		wantExit: 1, name: "task-not-found"},
	{cmd: cmdPipelineRunLogs, args: []string{runFailed, "--task", "compile"}, format: formatJSON, fixture: "logs-401",
		wantExit: 1, name: nameUnauthorized},
	{cmd: cmdPipelineRunLogs, args: []string{runFailed, "--task", "compile"}, format: formatUnknown, fixture: "none",
		wantExit: 1, name: nameUnknownFormat},

	{cmd: cmdPipelineRunStart, args: []string{startPipeline, "--param", "git-revision=main"}, format: formatJSON,
		fixture: "start", name: "created"},
	{cmd: cmdPipelineRunStart, args: []string{startPipeline, "--param", "git-revision=main", "-n", selectedNamespace},
		format: formatJSON, fixture: "start-namespace", name: nameNamespaceFlag},
	{cmd: cmdPipelineRunStart, args: []string{startPipeline}, format: formatJSON, fixture: "start-401",
		wantExit: 1, name: nameUnauthorized},
	{cmd: cmdPipelineRunStart, args: []string{startPipeline}, format: formatUnknown, fixture: "none",
		wantExit: 1, name: nameUnknownFormat},

	{cmd: cmdPipelineRunRerun, args: []string{runFailed}, format: formatJSON, fixture: "rerun", name: "created"},
	{cmd: cmdPipelineRunRerun,
		args:   []string{runFailed, "--param", "git-revision=main", "--param", "extra-args=-DskipTests"},
		format: formatJSON, fixture: "rerun-params", name: "two-params"},
	{cmd: cmdPipelineRunRerun, args: []string{runFailed, "--dry-run", "--param", "git-revision=main"},
		format: formatJSON, fixture: "rerun-dry-run", name: "dry-run"},
	{cmd: cmdPipelineRunRerun, args: []string{runFailed, "-n", selectedNamespace}, format: formatJSON,
		fixture: "rerun-namespace", name: nameNamespaceFlag},
	{cmd: cmdPipelineRunRerun, args: []string{runFailed}, format: formatJSON, fixture: "rerun-401", wantExit: 1,
		name: nameUnauthorized},
	{cmd: cmdPipelineRunRerun, args: []string{runFailed}, format: formatJSON, fixture: "rerun-404-no-reason",
		wantExit: 1, name: nameNotFoundNoReason},
	{cmd: cmdPipelineRunRerun, args: []string{runFailed}, format: formatJSON, fixture: "rerun-404-unknown-reason",
		wantExit: 1, name: nameUnknownReason},
	{cmd: cmdPipelineRunRerun, args: []string{runFailed}, format: formatJSON, fixture: "rerun-route-missing",
		wantExit: 1, name: "route-missing"},
	{cmd: cmdPipelineRunRerun, args: []string{runFailed}, format: formatJSON, fixture: "rerun-html", wantExit: 1,
		name: "html-answer"},
	{cmd: cmdPipelineRunRerun, args: []string{runFailedNoStep}, format: formatJSON,
		fixture: "rerun-superseded-deploy", wantExit: 1, name: "superseded-deploy-run"},
	{cmd: cmdPipelineRunRerun, args: []string{runFailed}, format: formatJSON,
		fixture: "rerun-superseded-unreadable-source", wantExit: 1, name: "superseded-source-unreadable"},
	{cmd: cmdPipelineRunRerun, args: []string{runFailed, "--param", "git-revision"}, format: formatJSON,
		fixture: "none", wantExit: 1, name: "param-without-equals"},
	{cmd: cmdPipelineRunRerun, args: []string{runFailed, "--param", "=main"}, format: formatJSON, fixture: "none",
		wantExit: 1, name: "param-empty-name"},
	{cmd: cmdPipelineRunRerun, args: []string{runFailed, "--param", "a=1", "--param", "a=2"}, format: formatJSON,
		fixture: "none", wantExit: 1, name: "param-twice"},
	{cmd: cmdPipelineRunRerun, args: []string{"Build_Run"}, format: formatJSON, fixture: "none", wantExit: 1,
		name: "invalid-name"},
	{cmd: cmdPipelineRunRerun, format: formatJSON, fixture: "none", wantExit: 1, name: "no-name"},
	{cmd: cmdPipelineRunRerun, args: []string{runFailed}, format: formatUnknown, fixture: "none", wantExit: 1,
		name: nameUnknownFormat},

	{cmd: cmdProjectBuild, args: []string{buildProject, "--branch", "main"}, format: formatJSON, fixture: "build",
		name: "created"},
	{cmd: cmdProjectBuild, args: []string{buildProject, "--branch", "main", "--namespace", selectedNamespace},
		format: formatJSON, fixture: "build-namespace", name: nameNamespaceFlag},
	{cmd: cmdProjectBuild, args: []string{buildProject, "--branch", "main"}, format: formatJSON, fixture: "build-401",
		wantExit: 1, name: nameUnauthorized},
	{cmd: cmdProjectBuild, args: []string{buildProject, "--branch", "main"}, format: formatJSON,
		fixture: "build-404-unknown-reason", wantExit: 1, name: nameUnknownReason},
	{cmd: cmdProjectBuild, args: []string{buildProject}, format: formatJSON, fixture: "build-default-branch",
		name: "default-branch"},
	{cmd: cmdProjectBuild, args: []string{buildProject}, format: formatJSON, fixture: "project-no-default-branch",
		wantExit: 1, name: "no-default-branch"},
	{cmd: cmdProjectBuild, args: []string{buildProject}, format: formatJSON, fixture: "project-404",
		wantExit: 1, name: "default-branch-project-not-found"},
	{cmd: cmdProjectBuild, args: []string{buildProject, "--branch", branchRelease}, format: formatJSON,
		fixture: "build-release", name: nameBranchSlash},
	{cmd: cmdProjectBuild, args: []string{buildProject, "--branch", ".."}, format: formatJSON, fixture: "none",
		wantExit: 1, name: "dot-segment-branch"},

	{cmd: cmdEnvProjects, args: []string{envDeployment, envName}, format: formatJSON, fixture: "env-projects",
		name: "detail"},
	{cmd: cmdEnvProjects, args: []string{envDeployment, envQA}, format: formatJSON, fixture: "env-projects-promoted",
		name: "promoted"},
	{cmd: cmdEnvProjects, args: []string{envDeployment, envName}, format: formatJSON,
		fixture: "env-projects-new-field", name: "new-field"},
	{cmd: cmdEnvProjects, args: []string{envDeployment, envName}, format: formatJSON,
		fixture: "env-projects-401", wantExit: 1, name: nameUnauthorized},
	{cmd: cmdEnvProjects, args: []string{envDeployment, envName}, format: formatJSON,
		fixture: "env-projects-403", wantExit: 1, name: "permission-denied"},
	{cmd: cmdEnvProjects, args: []string{envDeployment, envName}, format: formatUnknown, fixture: "none",
		wantExit: 1, name: nameUnknownFormat},

	{cmd: cmdEnvDeploy, args: deployArgs, format: formatJSON, fixture: "deploy", name: "created"},
	{cmd: cmdEnvDeploy,
		args:   slices.Concat(deployArgs, []string{"--custom-values", "my-app=true", "--custom-values", "my-web=false"}),
		format: formatJSON, fixture: "deploy-custom-values", name: "custom-values"},
	{cmd: cmdEnvDeploy, args: slices.Concat(deployArgs, []string{"--dry-run"}), format: formatJSON,
		fixture: "deploy-dry-run", name: "dry-run"},
	{cmd: cmdEnvDeploy, args: slices.Concat(deployArgs, []string{"-n", selectedNamespace}), format: formatJSON,
		fixture: "deploy-namespace", name: nameNamespaceFlag},
	{cmd: cmdEnvDeploy, args: deployArgs, format: formatJSON, fixture: "deploy-401", wantExit: 1,
		name: nameUnauthorized},
	{cmd: cmdEnvDeploy, args: deployArgs, format: formatJSON, fixture: "deploy-404-no-reason", wantExit: 1,
		name: nameNotFoundNoReason},
	{cmd: cmdEnvDeploy, args: deployArgs, format: formatJSON, fixture: "deploy-404-unknown-reason", wantExit: 1,
		name: nameUnknownReason},
	{cmd: cmdEnvDeploy, args: deployArgs, format: formatJSON, fixture: "deploy-route-missing", wantExit: 1,
		name: "route-missing"},
	{cmd: cmdEnvDeploy, args: deployArgs, format: formatJSON, fixture: "deploy-html", wantExit: 1,
		name: "html-answer"},
	{cmd: cmdEnvDeploy, args: []string{envDeployment, envName}, format: formatJSON, fixture: "none", wantExit: 1,
		name: "no-version"},
	{cmd: cmdEnvDeploy, args: []string{envDeployment, envName, "--version", "my-app"}, format: formatJSON,
		fixture: "none", wantExit: 1, name: "version-without-equals"},
	{cmd: cmdEnvDeploy, args: []string{envDeployment, envName, "--version", "my-app=1", "--version", "my-app=2"},
		format: formatJSON, fixture: "none", wantExit: 1, name: "project-twice"},
	{cmd: cmdEnvDeploy, args: []string{envDeployment, envName, "--version", "my-app=feature/x"}, format: formatJSON,
		fixture: "none", wantExit: 1, name: "invalid-version"},
	{cmd: cmdEnvDeploy, args: slices.Concat(deployArgs, []string{"--custom-values", "my-app=yes"}), format: formatJSON,
		fixture: "none", wantExit: 1, name: "custom-values-not-boolean"},
	{cmd: cmdEnvDeploy, args: slices.Concat(deployArgs, []string{"--custom-values", "my-app"}), format: formatJSON,
		fixture: "none", wantExit: 1, name: "custom-values-without-equals"},
	{cmd: cmdEnvDeploy, args: slices.Concat(deployArgs, []string{"--custom-values", "my-lib=true"}), format: formatJSON,
		fixture: "none", wantExit: 1, name: "custom-values-without-version"},
	{cmd: cmdEnvDeploy, args: []string{"My_Pipeline", envName, "--version", deployAppVersion}, format: formatJSON,
		fixture: "none", wantExit: 1, name: "invalid-deployment"},
	{cmd: cmdEnvDeploy, args: []string{envDeployment}, format: formatJSON, fixture: "none", wantExit: 1,
		name: "no-environment"},
	{cmd: cmdEnvDeploy, args: deployArgs, format: formatUnknown, fixture: "none", wantExit: 1,
		name: nameUnknownFormat},
	{cmd: cmdEnvProjects, args: []string{envDeployment, envName, "-n", selectedNamespace}, format: formatJSON,
		fixture: "env-projects-namespace", name: nameNamespaceFlag},
	{cmd: cmdEnvPods, args: []string{envDeployment, envName}, format: formatJSON, fixture: "env", name: "pods"},
	{cmd: cmdEnvPods, args: []string{envDeployment, envName}, format: formatJSON, fixture: "env-pods-401",
		wantExit: 1, name: nameUnauthorized},
	{cmd: cmdEnvEvents, args: []string{envDeployment, envName}, format: formatJSON, fixture: "env", name: "events"},
	{cmd: cmdEnvEvents, args: []string{envDeployment, envName}, format: formatJSON, fixture: "env-events-401",
		wantExit: 1, name: nameUnauthorized},
	{cmd: cmdEnvProjects, args: []string{envDeployment, envName}, format: formatJSON,
		fixture: "env-projects-404-deployment", wantExit: 1, name: nameDeploymentNotFound},
	{cmd: cmdEnvProjects, args: []string{envDeployment, missingEnv}, format: formatJSON,
		fixture: "env-projects-404-environment", wantExit: 1, name: nameEnvNotFound},
	{cmd: cmdEnvProjects, args: []string{envDeployment, envName}, format: formatJSON,
		fixture: "env-projects-404-no-reason", wantExit: 1, name: nameNotFoundNoReason},
	{cmd: cmdEnvProjects, args: []string{longName, envName}, format: formatJSON, fixture: "none",
		wantExit: 1, name: "long-deployment-name"},
	{cmd: cmdEnvProjects, args: []string{envDeployment, longName}, format: formatJSON, fixture: "none",
		wantExit: 1, name: "long-env-name"},
	{cmd: cmdEnvPods, args: []string{envDeployment, envName}, format: formatJSON, fixture: "cdpipeline-404",
		wantExit: 1, name: nameDeploymentNotFound},
	{cmd: cmdEnvPods, args: []string{envDeployment, missingEnv}, format: formatJSON, fixture: "env",
		wantExit: 1, name: nameEnvNotFound},
	{cmd: cmdEnvEvents, args: []string{envDeployment, envName}, format: formatJSON, fixture: "cdpipeline-404",
		wantExit: 1, name: nameDeploymentNotFound},
	{cmd: cmdEnvEvents, args: []string{envDeployment, missingEnv}, format: formatJSON, fixture: "env",
		wantExit: 1, name: nameEnvNotFound},

	{cmd: cmdVersion, format: formatJSON, fixture: "config", name: "env-token"},
	{cmd: cmdVersion, format: formatJSON, fixture: "config-401", name: nameUnauthorized},
	{cmd: cmdVersion, format: formatJSON, fixture: "none", env: map[string]string{"KRCI_PORTAL_URL": ""},
		name: "no-portal-url"},
	{cmd: cmdVersion, format: formatUnknown, fixture: "none", wantExit: 1, name: nameUnknownFormat},

	{cmd: cmdAuthStatus, format: formatJSON, fixture: "config", name: "env-token"},
	{cmd: cmdAuthStatus, format: formatJSON, fixture: "config-401", wantExit: 1, name: nameUnauthorized},
	{cmd: cmdAuthStatus, format: formatUnknown, fixture: "none", wantExit: 1, name: nameUnknownFormat},
	// Valid YAML that fails the config decode; a YAML syntax error is only a warning.
	{cmd: cmdAuthStatus, format: formatJSON, config: "scopes:\n  a: b\n", fixture: "none", wantExit: 1,
		name: "bad-config"},
	{cmd: cmdAuthStatus, format: formatJSON, fixture: "none", env: map[string]string{"KRCI_PORTAL_URL": ""},
		wantExit: 1, name: "portal-url-unset"},
	{cmd: cmdAuthStatus, format: formatJSON, fixture: "none",
		env: map[string]string{"KRCI_PORTAL_URL": "http://portal.example.com"}, wantExit: 1, name: nameInsecurePortalURL},

	{cmd: cmdSonarList, format: formatJSON, fixture: "sonar", name: "projects"},
	{cmd: cmdSonarList, format: formatJSON, fixture: "sonar-401", wantExit: 1, name: nameUnauthorized},
	{cmd: cmdSonarList, format: formatUnknown, fixture: "none", wantExit: 1, name: nameUnknownFormat},
	{cmd: cmdSonarGet, args: []string{scanProject}, format: formatJSON, fixture: "sonar", name: "detail"},
	{cmd: cmdSonarGet, args: []string{scanProject}, format: formatJSON, fixture: "sonar-401", wantExit: 1,
		name: nameUnauthorized},
	{cmd: cmdSonarGet, args: []string{scanProject}, format: formatUnknown, fixture: "none", wantExit: 1,
		name: nameUnknownFormat},
	{cmd: cmdSonarGate, args: []string{scanProject, "--branch", "main"}, format: formatJSON, fixture: "sonar",
		name: "failed-gate"},
	{cmd: cmdSonarGate, args: []string{scanProject, "--branch", "main"}, format: formatJSON,
		fixture: "sonar-401", wantExit: 1, name: nameUnauthorized},
	{cmd: cmdSonarIssues, args: []string{scanProject, "--pr", "42"}, format: formatJSON, fixture: "sonar",
		name: "issues"},
	{cmd: cmdSonarIssues, args: []string{scanProject, "--pr", "42"}, format: formatJSON, fixture: "sonar-401",
		wantExit: 1, name: nameUnauthorized},
	{cmd: cmdSonarIssues, args: []string{scanProject}, format: formatJSON, fixture: "sonar-no-issues",
		name: "no-issues"},
	{cmd: cmdSonarIssues, args: []string{scanProject}, format: formatJSON, fixture: "sonar-no-project",
		wantExit: 1, name: nameNotFound},

	{cmd: cmdSCAList, format: formatJSON, fixture: "sca", name: "projects"},
	{cmd: cmdSCAList, format: formatJSON, fixture: "sca-401", wantExit: 1, name: nameUnauthorized},
	{cmd: cmdSCAList, format: formatJSON, fixture: "sca-502", wantExit: 1, name: "upstream-error"},
	{cmd: cmdSCAList, format: formatJSON, fixture: "sca-503", wantExit: 1, name: "upstream-unavailable"},
	{cmd: cmdSCAList, format: formatJSON, fixture: "sca-504", wantExit: 1, name: "upstream-timeout"},
	{cmd: cmdSCAList, format: formatUnknown, fixture: "none", wantExit: 1, name: nameUnknownFormat},
	{cmd: cmdSCAGet, args: []string{scanProject}, format: formatJSON, fixture: "sca", name: "detail"},
	{cmd: cmdSCAGet, args: []string{scanProject}, format: formatJSON, fixture: "sca-401", wantExit: 1,
		name: nameUnauthorized},
	{cmd: cmdSCAGet, args: []string{scanProject}, format: formatUnknown, fixture: "none", wantExit: 1,
		name: nameUnknownFormat},
	{cmd: cmdSCAGet, args: []string{scanProject}, format: formatJSON, fixture: "project-404", wantExit: 1,
		name: "default-branch-project-not-found"},
	{cmd: cmdSCAGet, args: []string{scanProject}, format: formatJSON, fixture: "project-no-default-branch",
		wantExit: 1, name: "no-default-branch"},
	{cmd: cmdSCAGet, args: []string{scanProject}, format: formatJSON, fixture: "project-503", wantExit: 1,
		name: "default-branch-project-unavailable"},
	{cmd: cmdSCAGet, args: []string{scanProject}, format: formatJSON, fixture: "sca-get-503", wantExit: 1,
		name: "upstream-unavailable"},
	{cmd: cmdSCAGet, args: []string{scanProject, "--branch", branchRelease}, format: formatJSON,
		fixture: "sca-release", name: nameBranchSlash},
	{cmd: cmdSCAGet, args: []string{scanProject, "--branch", ".."}, format: formatJSON, fixture: "none",
		wantExit: 1, name: "dot-segment-branch"},
	{cmd: cmdSCAComponents, args: []string{scanProject, "--severity", "high"}, format: formatJSON, fixture: "sca",
		name: "components"},
	{cmd: cmdSCAComponents, args: []string{scanProject, "--severity", "high"}, format: formatJSON,
		fixture: "sca-401", wantExit: 1, name: nameUnauthorized},
	{cmd: cmdSCAFindings, args: []string{scanProject}, format: formatJSON, fixture: "sca", name: "findings"},
	{cmd: cmdSCAFindings, args: []string{scanProject}, format: formatJSON, fixture: "sca-401", wantExit: 1,
		name: nameUnauthorized},

	{cmd: cmdProjectList, format: formatJSON, fixture: "projects", name: "page"},
	{cmd: cmdProjectList, format: formatJSON, fixture: "projects-empty", name: "empty"},
	{cmd: cmdProjectList, args: []string{"--limit", "1"}, format: formatJSON, fixture: "projects-next",
		name: "next-cursor"},
	{cmd: cmdProjectList, args: []string{"--limit", "1", "--cursor", projectsCursor}, format: formatJSON,
		fixture: "projects-cursor", name: "cursor"},
	{cmd: cmdProjectList, args: []string{"--type", "library"}, format: formatJSON, fixture: "projects-type",
		name: "type"},
	{cmd: cmdProjectList, args: []string{"--search", "LIB"}, format: formatJSON, fixture: "projects-search",
		name: "search"},
	{cmd: cmdProjectList, args: []string{"-n", selectedNamespace}, format: formatJSON, fixture: "projects-namespace",
		name: nameNamespaceFlag},
	{cmd: cmdProjectList, args: []string{"--limit", "101"}, format: formatJSON, fixture: "projects-limit-over",
		wantExit: 1, name: "limit-out-of-range"},
	{cmd: cmdProjectList, args: []string{"--limit", "0"}, format: formatJSON, fixture: "projects-limit-zero",
		wantExit: 1, name: "limit-zero"},
	{cmd: cmdProjectList, args: []string{"--cursor="}, format: formatJSON, fixture: "none", wantExit: 1,
		name: "empty-cursor"},
	{cmd: cmdProjectList, args: []string{"--cursor", "--limit", "5"}, format: formatJSON,
		fixture: "none", wantExit: 1, name: nameCursorSwallowsAFlag},
	{cmd: cmdProjectList, format: formatJSON, fixture: "projects-403", wantExit: 1, name: "permission-denied"},
	{cmd: cmdProjectList, format: formatJSON, fixture: "projects-401", wantExit: 1, name: nameUnauthorized},
	{cmd: cmdProjectList, format: formatUnknown, fixture: "none", wantExit: 1, name: nameUnknownFormat},
	{cmd: cmdProjectList, format: formatJSON, fixture: "none",
		env: map[string]string{"KRCI_PORTAL_URL": "http://portal.example.com"}, wantExit: 1, name: nameInsecurePortalURL},
	{cmd: cmdProjectGet, args: []string{projectName}, format: formatJSON, fixture: "project-read", name: "detail"},
	{cmd: cmdProjectGet, args: []string{projectName, "-n", selectedNamespace}, format: formatJSON,
		fixture: "project-read-namespace", name: nameNamespaceFlag},
	{cmd: cmdProjectGet, args: []string{projectName}, format: formatJSON, fixture: "project-read-new-field",
		name: "new-field"},
	{cmd: cmdProjectGet, args: []string{projectName}, format: formatJSON, fixture: "project-404", wantExit: 1,
		name: nameNotFound},
	{cmd: cmdProjectGet, args: []string{projectName}, format: formatJSON, fixture: "project-404-unknown-reason",
		wantExit: 1, name: nameUnknownReason},
	{cmd: cmdProjectGet, args: []string{projectName}, format: formatJSON, fixture: "project-404-status-phrase",
		wantExit: 1, name: "reason-with-status-phrase"},
	{cmd: cmdProjectGet, args: []string{invalidProjectName}, format: formatJSON, fixture: "none",
		wantExit: 1, name: "invalid-name"},
	{cmd: cmdProjectGet, args: []string{dottedName}, format: formatJSON, fixture: "none",
		wantExit: 1, name: "dotted-name"},
	{cmd: cmdProjectGet, args: []string{".."}, format: formatJSON, fixture: "none", wantExit: 1, name: "dot-name"},
	{cmd: cmdProjectGet, args: []string{projectName}, format: formatJSON, fixture: "project-403", wantExit: 1,
		name: "permission-denied"},
	{cmd: cmdProjectGet, args: []string{projectName}, format: formatJSON, fixture: "project-401", wantExit: 1,
		name: nameUnauthorized},
	{cmd: cmdProjectGet, args: []string{projectName}, format: formatUnknown, fixture: "none", wantExit: 1,
		name: nameUnknownFormat},
	{cmd: cmdProjectVersions, args: []string{projectName}, format: formatJSON, fixture: "project", name: "versions"},
	{cmd: cmdProjectVersions, args: []string{projectName}, format: formatJSON, fixture: "codebase-404",
		wantExit: 1, name: nameNotFound},
	{cmd: cmdProjectVersions, args: []string{projectName}, format: formatJSON, fixture: "image-streams-401",
		wantExit: 1, name: nameUnauthorized},
	{cmd: cmdProjectVersions, args: []string{longName}, format: formatJSON, fixture: "long-project",
		wantExit: 1, name: "long-name"},
	{cmd: cmdProjectDeployments, args: []string{projectName}, format: formatJSON, fixture: "project",
		name: "deployments"},
	{cmd: cmdProjectDeployments, args: []string{projectName}, format: formatJSON, fixture: "cdpipelines-401",
		wantExit: 1, name: nameUnauthorized},
	{cmd: cmdProjectDeployments, args: []string{projectName}, format: formatJSON, fixture: "project-not-deployed",
		name: "not-deployed"},
	{cmd: cmdProjectDeployments, args: []string{projectName}, format: formatJSON,
		fixture: "project-not-deployed-404", wantExit: 1, name: nameNotFound},

	{cmd: cmdDeploymentList, format: formatJSON, fixture: "deployments", name: "page"},
	{cmd: cmdDeploymentList, format: formatJSON, fixture: "deployments-empty", name: "empty"},
	{cmd: cmdDeploymentList, args: []string{"--limit", "1"}, format: formatJSON, fixture: "deployments-first",
		name: "next-cursor"},
	{cmd: cmdDeploymentList, args: []string{"--limit", "1", "--cursor", deploymentsCursor}, format: formatJSON,
		fixture: "deployments-last", name: "cursor"},
	{cmd: cmdDeploymentList, args: []string{"--cursor="}, format: formatJSON, fixture: "none", wantExit: 1,
		name: "empty-cursor"},
	{cmd: cmdDeploymentList, args: []string{"--cursor", "--limit", "5"}, format: formatJSON,
		fixture: "none", wantExit: 1, name: nameCursorSwallowsAFlag},
	{cmd: cmdDeploymentList, args: []string{"--limit", "101"}, format: formatJSON, fixture: "deployments-400",
		wantExit: 1, name: "limit-out-of-range"},
	{cmd: cmdDeploymentList, args: []string{"-n", selectedNamespace}, format: formatJSON,
		fixture: "deployments-namespace", name: nameNamespaceFlag},
	{cmd: cmdDeploymentList, format: formatJSON, fixture: "deployments-403", wantExit: 1, name: "permission-denied"},
	{cmd: cmdDeploymentList, format: formatJSON, fixture: "deployments-401", wantExit: 1, name: nameUnauthorized},
	{cmd: cmdDeploymentList, format: formatJSON, fixture: "deployments-401-tagged", wantExit: 1,
		name: "unauthenticated"},
	{cmd: cmdDeploymentList, format: formatJSON, fixture: "deployments-401-plain", wantExit: 1,
		name: "unauthorized-plain-body"},
	{cmd: cmdDeploymentList, format: formatJSON, fixture: "deployments-html", wantExit: 1, name: "page-not-json"},
	{cmd: cmdDeploymentList, format: formatUnknown, fixture: "none", wantExit: 1, name: nameUnknownFormat},
	{cmd: cmdDeploymentGet, args: []string{envDeployment}, format: formatJSON, fixture: "deployment", name: "detail"},
	{cmd: cmdDeploymentGet, args: []string{envDeployment, "-n", selectedNamespace}, format: formatJSON,
		fixture: "deployment-namespace", name: nameNamespaceFlag},
	{cmd: cmdDeploymentGet, args: []string{"ghost"}, format: formatJSON, fixture: "deployment-404", wantExit: 1,
		name: nameNotFound},
	{cmd: cmdDeploymentGet, args: []string{"ghost"}, format: formatJSON, fixture: "deployment-404-no-reason",
		wantExit: 1, name: nameNotFoundNoReason},
	{cmd: cmdDeploymentGet, args: []string{"ghost"}, format: formatJSON, fixture: "deployment-404-unknown-reason",
		wantExit: 1, name: nameUnknownReason},
	{cmd: cmdDeploymentGet, args: []string{envDeployment}, format: formatJSON, fixture: "deployment-403",
		wantExit: 1, name: "permission-denied"},
	{cmd: cmdDeploymentGet, args: []string{envDeployment}, format: formatJSON, fixture: "deployment-401",
		wantExit: 1, name: nameUnauthorized},
	{cmd: cmdDeploymentGet, args: []string{envDeployment}, format: formatJSON, fixture: "deployment-html",
		wantExit: 1, name: "page-not-json"},
	{cmd: cmdDeploymentGet, args: []string{longName}, format: formatJSON, fixture: "none",
		wantExit: 1, name: "long-name"},
	{cmd: cmdDeploymentGet, args: []string{envDeployment}, format: formatUnknown, fixture: "none", wantExit: 1,
		name: nameUnknownFormat},

	{cmd: cmdEnvList, args: []string{envDeployment}, format: formatJSON, fixture: "environments", name: "page"},
	{cmd: cmdEnvList, args: []string{envDeployment}, format: formatJSON, fixture: "environments-new-field",
		name: "new-field"},
	{cmd: cmdEnvList, args: []string{envDeployment}, format: formatJSON, fixture: "environments-empty",
		name: "empty"},
	{cmd: cmdEnvList, args: []string{envDeployment, "--limit", "1"}, format: formatJSON,
		fixture: "environments-first-page", name: "next-cursor"},
	{cmd: cmdEnvList, args: []string{envDeployment, "--limit", "1", "--cursor", envCursor}, format: formatJSON,
		fixture: "environments-last-page", name: "cursor"},
	{cmd: cmdEnvList, args: []string{envDeployment, "-n", selectedNamespace}, format: formatJSON,
		fixture: "environments-namespace", name: nameNamespaceFlag},
	{cmd: cmdEnvList, args: []string{envDeployment, "--limit", "101"}, format: formatJSON,
		fixture: "environments-400", wantExit: 1, name: "limit-out-of-range"},
	{cmd: cmdEnvList, args: []string{envDeployment}, format: formatJSON, fixture: "environments-404",
		wantExit: 1, name: nameDeploymentNotFound},
	{cmd: cmdEnvList, args: []string{envDeployment}, format: formatJSON, fixture: "environments-404-no-reason",
		wantExit: 1, name: nameNotFoundNoReason},
	{cmd: cmdEnvList, args: []string{envDeployment}, format: formatJSON, fixture: "environments-403",
		wantExit: 1, name: "permission-denied"},
	{cmd: cmdEnvList, args: []string{envDeployment}, format: formatJSON, fixture: "environments-401",
		wantExit: 1, name: nameUnauthorized},
	{cmd: cmdEnvList, format: formatJSON, fixture: "none", wantExit: 1, name: "no-deployment"},
	{cmd: cmdEnvList, args: []string{envDeployment, "--cursor="}, format: formatJSON, fixture: "none", wantExit: 1,
		name: "empty-cursor"},
	{cmd: cmdEnvList, args: []string{envDeployment, "--cursor", "--limit", "5"}, format: formatJSON,
		fixture: "none", wantExit: 1, name: nameCursorSwallowsAFlag},
	{cmd: cmdEnvList, args: []string{longName}, format: formatJSON, fixture: "none", wantExit: 1,
		name: "long-deployment-name"},
	{cmd: cmdEnvList, args: []string{envDeployment}, format: formatUnknown, fixture: "none", wantExit: 1,
		name: nameUnknownFormat},
	{cmd: cmdEnvList, args: []string{envDeployment}, format: formatJSON, fixture: "none",
		env: map[string]string{"KRCI_PORTAL_URL": "http://portal.example.com"}, wantExit: 1, name: nameInsecurePortalURL},

	{cmd: cmdPipelineRunStop, args: []string{stopRunA, stopRunB}, format: formatJSON, fixture: "stop", name: "stopping"},
	{cmd: cmdPipelineRunStop, args: []string{stopRunA, runSucceeded}, format: formatJSON, fixture: "stop-skipped",
		name: "skipped"},
	{cmd: cmdPipelineRunStop, args: []string{stopRunA, stopRunB}, format: formatJSON, fixture: "stop-failed",
		wantExit: 1, name: "failed"},
	{cmd: cmdPipelineRunStop, args: stopTooMany, format: formatJSON, fixture: "none", wantExit: 1,
		name: "too-many-runs"},
	{cmd: cmdPipelineRunStop, args: []string{stopRunA, stopRunB, stopRunA}, format: formatJSON, fixture: "stop",
		name: "repeated-name"},
	{cmd: cmdPipelineRunStop, args: []string{stopRunDotted}, format: formatJSON, fixture: "stop-dotted",
		name: "dotted-name"},
	{cmd: cmdPipelineRunStop, args: []string{stopRunA, "-n", selectedNamespace}, format: formatJSON,
		fixture: "stop-namespace", name: nameNamespaceFlag},
	{cmd: cmdPipelineRunStop, args: []string{stopRunA, stopRunB}, format: formatJSON, fixture: "stop-403",
		wantExit: 1, name: "permission-denied"},
	{cmd: cmdPipelineRunStop, args: []string{stopRunA, stopRunB}, format: formatJSON, fixture: "stop-401",
		wantExit: 1, name: nameUnauthorized},
	{cmd: cmdPipelineRunStop, args: []string{stopRunA, stopRunB}, format: formatJSON, fixture: "stop-404",
		wantExit: 1, name: "route-missing"},
	{cmd: cmdPipelineRunStop, format: formatJSON, fixture: "none", wantExit: 1, name: "no-names"},
	{cmd: cmdPipelineRunStop, args: []string{stopRunA, "My_Run"}, format: formatJSON, fixture: "none", wantExit: 1,
		name: "invalid-name"},
	{cmd: cmdPipelineRunStop, args: []string{stopRunA}, format: formatUnknown, fixture: "none", wantExit: 1,
		name: nameUnknownFormat},

	{cmd: cmdEnvGet, args: []string{envDeployment, envQA}, format: formatJSON, fixture: "environment", name: "detail"},
	{cmd: cmdEnvGet, args: []string{envDeployment, envFailed}, format: formatJSON, fixture: "environment-failed",
		name: "null-fields"},
	{cmd: cmdEnvGet, args: []string{envDeployment, envQA}, format: formatJSON, fixture: "environment-new-field",
		name: "new-field"},
	{cmd: cmdEnvGet, args: []string{envDeployment, envQA, "-n", selectedNamespace}, format: formatJSON,
		fixture: "environment-namespace", name: nameNamespaceFlag},
	{cmd: cmdEnvGet, args: []string{envDeployment, envQA}, format: formatJSON, fixture: "environment-404-deployment",
		wantExit: 1, name: nameDeploymentNotFound},
	{cmd: cmdEnvGet, args: []string{envDeployment, missingEnv}, format: formatJSON,
		fixture: "environment-404-environment", wantExit: 1, name: nameEnvNotFound},
	{cmd: cmdEnvGet, args: []string{envDeployment, envQA}, format: formatJSON, fixture: "environment-404-no-reason",
		wantExit: 1, name: nameNotFoundNoReason},
	{cmd: cmdEnvGet, args: []string{envDeployment, envQA}, format: formatJSON, fixture: "environment-404-unknown-reason",
		wantExit: 1, name: nameUnknownReason},
	{cmd: cmdEnvGet, args: []string{envDeployment, envQA}, format: formatJSON, fixture: "environment-400",
		wantExit: 1, name: "invalid-input"},
	{cmd: cmdEnvGet, args: []string{envDeployment, envQA}, format: formatJSON, fixture: "environment-403",
		wantExit: 1, name: "permission-denied"},
	{cmd: cmdEnvGet, args: []string{envDeployment, envQA}, format: formatJSON, fixture: "environment-401",
		wantExit: 1, name: nameUnauthorized},
	{cmd: cmdEnvGet, args: []string{envDeployment, longName}, format: formatJSON, fixture: "none",
		wantExit: 1, name: "long-env-name"},
	{cmd: cmdEnvGet, args: []string{envDeployment, envQA}, format: formatUnknown, fixture: "none",
		wantExit: 1, name: nameUnknownFormat},

	{cmd: cmdBranchList, args: []string{projectName}, format: formatJSON, fixture: "branches", name: "page"},
	{cmd: cmdBranchList, args: []string{projectName}, format: formatJSON, fixture: "branches-empty", name: "empty"},
	{cmd: cmdBranchList, args: []string{projectName, "--limit", "1"}, format: formatJSON, fixture: "branches-next",
		name: "next-cursor"},
	{cmd: cmdBranchList, args: []string{projectName, "--limit", "1", "--cursor", branchCursor}, format: formatJSON,
		fixture: "branches-cursor", name: "cursor"},
	{cmd: cmdBranchList, args: []string{projectName, "--limit", "101"}, format: formatJSON,
		fixture: "branches-invalid-limit", wantExit: 1, name: "limit-out-of-range"},
	{cmd: cmdBranchList, args: []string{projectName, "-n", selectedNamespace}, format: formatJSON,
		fixture: "branches-namespace", name: nameNamespaceFlag},
	{cmd: cmdBranchList, args: []string{projectName}, format: formatJSON, fixture: "branches-404", wantExit: 1,
		name: nameBranchMissing},
	{cmd: cmdBranchList, args: []string{projectName}, format: formatJSON, fixture: "branches-404-no-reason",
		wantExit: 1, name: nameNotFoundNoReason},
	{cmd: cmdBranchList, args: []string{projectName}, format: formatJSON, fixture: "branches-403", wantExit: 1,
		name: nameBranch403},
	{cmd: cmdBranchList, args: []string{projectName}, format: formatJSON, fixture: "branches-401", wantExit: 1,
		name: nameUnauthorized},
	{cmd: cmdBranchList, args: []string{projectName}, format: formatJSON, fixture: "branches-404-unknown-reason",
		wantExit: 1, name: nameUnknownReason},
	{cmd: cmdBranchList, args: []string{"My_App"}, format: formatJSON, fixture: "none", wantExit: 1,
		name: "invalid-project"},
	{cmd: cmdBranchList, args: []string{dottedName}, format: formatJSON, fixture: "none", wantExit: 1,
		name: "dotted-project"},
	{cmd: cmdBranchList, args: []string{projectName}, format: formatUnknown, fixture: "none", wantExit: 1,
		name: nameUnknownFormat},
	{cmd: cmdBranchList, args: []string{projectName, "--cursor="}, format: formatJSON, fixture: "none", wantExit: 1,
		name: "empty-cursor"},
	{cmd: cmdBranchList, args: []string{projectName, "--cursor", "--limit", "5"}, format: formatJSON,
		fixture: "none", wantExit: 1, name: nameCursorSwallowsAFlag},
	{cmd: cmdBranchFind, args: []string{"main"}, format: formatJSON, fixture: "branches-find", name: nameBranchFound},
	{cmd: cmdBranchFind, args: []string{featureBranch}, format: formatJSON, fixture: "branches-find-feature",
		name: "feature-no-run-in-one-project"},
	{cmd: cmdBranchFind, args: []string{featureBranch}, format: formatJSON, fixture: "branches-find-failed",
		name: "feature-failed"},
	{cmd: cmdBranchFind, args: []string{featureBranch}, format: formatJSON, fixture: "branches-find-running",
		name: "feature-running"},
	{cmd: cmdBranchFind, args: []string{featureBranch}, format: formatJSON, fixture: "branches-find-cancelled",
		name: "feature-cancelled"},
	{cmd: cmdBranchFind, args: []string{"ghost"}, format: formatJSON, fixture: "branches-find-empty", name: "empty"},
	{cmd: cmdBranchFind, args: []string{"main", "--limit", "1"}, format: formatJSON, fixture: "branches-find-next",
		name: "next-cursor"},
	{cmd: cmdBranchFind, args: []string{"main", "--limit", "1", "--cursor", findCursor}, format: formatJSON,
		fixture: "branches-find-cursor", name: "cursor"},
	{cmd: cmdBranchFind, args: []string{"main", "-n", selectedNamespace}, format: formatJSON,
		fixture: "branches-find-namespace", name: nameNamespaceFlag},
	{cmd: cmdBranchFind, args: []string{"main", "--cursor", "forged-cursor", "--limit", "1"}, format: formatJSON,
		fixture: "branches-find-400", wantExit: 1, name: "invalid-cursor"},
	{cmd: cmdBranchFind, args: []string{"main"}, format: formatJSON, fixture: "branches-find-403", wantExit: 1,
		name: nameBranch403},
	{cmd: cmdBranchFind, args: []string{"main"}, format: formatJSON, fixture: "branches-find-401", wantExit: 1,
		name: nameUnauthorized},
	{cmd: cmdBranchFind, args: []string{"main"}, format: formatJSON, fixture: "branches-find-route-missing",
		wantExit: 1, name: "route-missing"},
	{cmd: cmdBranchFind, args: []string{"main"}, format: formatJSON, fixture: "branches-find-404-no-reason",
		wantExit: 1, name: nameNotFoundNoReason},
	{cmd: cmdBranchFind, args: []string{"main"}, format: formatJSON, fixture: "branches-find-404-unknown-reason",
		wantExit: 1, name: nameUnknownReason},
	{cmd: cmdBranchFind, args: []string{"main"}, format: formatJSON, fixture: "branches-find-html", wantExit: 1,
		name: "page-not-json"},
	{cmd: cmdBranchFind, args: []string{""}, format: formatJSON, fixture: "none", wantExit: 1, name: "empty-name"},
	{cmd: cmdBranchFind, wantExit: 1, format: formatJSON, fixture: "none", name: "no-name"},
	{cmd: cmdBranchFind, args: []string{"main", "--cursor="}, format: formatJSON, fixture: "none", wantExit: 1,
		name: "empty-cursor"},
	{cmd: cmdBranchFind, args: []string{"main", "--cursor", "--limit", "5"}, format: formatJSON, fixture: "none",
		wantExit: 1, name: nameCursorSwallowsAFlag},
	{cmd: cmdBranchFind, args: []string{"main"}, format: formatUnknown, fixture: "none", wantExit: 1,
		name: nameUnknownFormat},
	{cmd: cmdBranchGet, args: []string{projectName, "main"}, format: formatJSON, fixture: "branch", name: "detail"},
	{cmd: cmdBranchGet, args: []string{projectName, branchRelease}, format: formatJSON, fixture: "branch-release",
		name: nameBranchSlash},
	{cmd: cmdBranchGet, args: []string{projectName, branchTwoSlashes}, format: formatJSON,
		fixture: "branch-two-slashes", name: "two-slashes-in-name"},
	{cmd: cmdBranchGet, args: []string{projectName, branchStale}, format: formatJSON, fixture: "branch-stale",
		name: "stale"},
	{cmd: cmdBranchGet, args: []string{projectName, "main"}, format: formatJSON, fixture: "branch-newer-field",
		name: "field-of-a-newer-contract"},
	{cmd: cmdBranchGet, args: []string{projectName, "main", "-n", selectedNamespace}, format: formatJSON,
		fixture: "branch-namespace", name: nameNamespaceFlag},
	{cmd: cmdBranchGet, args: []string{projectName, branchRelease}, format: formatJSON, fixture: "branch-409",
		wantExit: 1, name: "branch-ambiguous"},
	{cmd: cmdBranchGet, args: []string{projectName, "main"}, format: formatJSON, fixture: "branch-project-404",
		wantExit: 1, name: nameBranchMissing},
	{cmd: cmdBranchGet, args: []string{projectName, "ghost"}, format: formatJSON, fixture: "branch-404",
		wantExit: 1, name: "branch-not-found"},
	{cmd: cmdBranchGet, args: []string{projectName, "main"}, format: formatJSON, fixture: "branch-404-no-reason",
		wantExit: 1, name: nameNotFoundNoReason},
	{cmd: cmdBranchGet, args: []string{projectName, "main"}, format: formatJSON, fixture: "branch-404-unknown-reason",
		wantExit: 1, name: nameUnknownReason},
	{cmd: cmdBranchGet, args: []string{projectName, "main"}, format: formatJSON, fixture: "branch-403",
		wantExit: 1, name: nameBranch403},
	{cmd: cmdBranchGet, args: []string{projectName, "main"}, format: formatJSON, fixture: "branch-401",
		wantExit: 1, name: nameUnauthorized},
	{cmd: cmdBranchGet, args: []string{projectName, ".."}, format: formatJSON, fixture: "none", wantExit: 1,
		name: "dot-segment"},
	{cmd: cmdBranchGet, args: []string{projectName, longBranch}, format: formatJSON, fixture: "branch-400",
		wantExit: 1, name: "long-branch-name"},
	{cmd: cmdBranchGet, args: []string{projectName, "main"}, format: formatUnknown, fixture: "none", wantExit: 1,
		name: nameUnknownFormat},

	{cmd: cmdBranchCreate, args: []string{projectName, branchNew}, format: formatJSON, fixture: "branch-create",
		name: "created"},
	{cmd: cmdBranchCreate, args: []string{
		projectName, branchNew, "--from-commit", fromCommit, "--build-pipeline", buildPipelineName,
		"--review-pipeline", reviewPipeline,
	}, format: formatJSON, fixture: "branch-create-every-flag", name: "every-flag"},
	{cmd: cmdBranchCreate, args: []string{projectName, branchNewRelease}, format: formatJSON,
		fixture: "branch-create-release", name: nameBranchSlash},
	{cmd: cmdBranchCreate, args: []string{projectName, branchTwoSlashes}, format: formatJSON,
		fixture: "branch-create-two-slashes", name: "two-slashes-in-name"},
	{cmd: cmdBranchCreate, args: []string{projectName, branchNew, "-n", selectedNamespace}, format: formatJSON,
		fixture: "branch-create-namespace", name: nameNamespaceFlag},
	{cmd: cmdBranchCreate, args: []string{projectName, branchNew}, format: formatJSON, fixture: "branch-create-409",
		wantExit: 1, name: "branch-exists"},
	{cmd: cmdBranchCreate, args: []string{projectName, branchNew}, format: formatJSON,
		fixture: "branch-create-409-status-phrase", wantExit: 1, name: "branch-exists" + statusPhraseSuffix},
	{cmd: cmdBranchCreate, args: []string{projectName, branchNew}, format: formatJSON,
		fixture: "branch-create-409-no-request-id", wantExit: 1, name: "no-request-id"},
	{cmd: cmdBranchCreate, args: []string{projectName, branchNew}, format: formatJSON,
		fixture: "branch-create-409-request-id-with-space", wantExit: 1, name: "request-id-with-space"},
	{cmd: cmdBranchCreate, args: []string{projectName, branchNew}, format: formatJSON,
		fixture: "branch-create-409-request-id-too-long", wantExit: 1, name: "request-id-too-long"},
	{cmd: cmdBranchCreate, args: []string{projectName, branchNew}, format: formatJSON,
		fixture: "branch-create-500-status-phrase", wantExit: 1, name: "server-error" + statusPhraseSuffix},
	{cmd: cmdBranchCreate, args: []string{projectName, branchNew}, format: formatJSON,
		fixture: "branch-create-project-404", wantExit: 1, name: nameBranchMissing},
	{cmd: cmdBranchCreate, args: []string{projectName, branchNew}, format: formatJSON,
		fixture: "branch-create-404-no-reason", wantExit: 1, name: nameNotFoundNoReason},
	{cmd: cmdBranchCreate, args: []string{projectName, branchNew}, format: formatJSON, fixture: "branch-create-403",
		wantExit: 1, name: nameBranch403},
	{cmd: cmdBranchCreate, args: []string{projectName, branchNew + "."}, format: formatJSON,
		fixture: "branch-create-400", wantExit: 1, name: "invalid-input"},
	{cmd: cmdBranchCreate, args: []string{projectName, branchNew}, format: formatJSON,
		fixture: "branch-create-unknown-reason", wantExit: 1, name: nameUnknownReason},
	{cmd: cmdBranchCreate, args: []string{projectName, branchNew}, format: formatJSON,
		fixture: "branch-create-unknown-reason-status-phrase", wantExit: 1,
		name: nameUnknownReason + statusPhraseSuffix},
	{cmd: cmdBranchCreate, args: []string{projectName, branchNew}, format: formatJSON, fixture: "branch-create-401",
		wantExit: 1, name: nameUnauthorized},
	{cmd: cmdBranchCreate, args: []string{projectName, branchNew}, format: formatJSON,
		fixture: "branch-create-route-missing", wantExit: 1, name: "route-missing"},
	{cmd: cmdBranchCreate, args: []string{projectName, branchNew}, format: formatJSON,
		fixture: "branch-create-html", wantExit: 1, name: "page-not-json"},
	{cmd: cmdBranchCreate, args: []string{projectName, branchNew}, format: formatJSON,
		fixture: "branch-create-200", wantExit: 1, name: "ok-not-created"},
	{cmd: cmdBranchCreate, args: []string{projectName}, format: formatJSON, fixture: "none", wantExit: 1,
		name: "no-name"},
	{cmd: cmdBranchCreate, args: []string{invalidProjectName, branchNew}, format: formatJSON, fixture: "none",
		wantExit: 1, name: "invalid-project"},
	{cmd: cmdBranchCreate, args: []string{projectName, ".."}, format: formatJSON, fixture: "none", wantExit: 1,
		name: "dot-segment"},
	{cmd: cmdBranchCreate, args: []string{projectName, branchNew, "--from-commit="}, format: formatJSON,
		fixture: "none", wantExit: 1, name: "empty-from-commit"},
	{cmd: cmdBranchCreate, args: []string{projectName, branchNew, "--build-pipeline", "My_Build"},
		format: formatJSON, fixture: "none", wantExit: 1, name: "invalid-build-pipeline"},
	{cmd: cmdBranchCreate, args: []string{projectName, branchNew, "--from-commit", "--review-pipeline", "r"},
		format: formatJSON, fixture: "none", wantExit: 1, name: "from-commit-swallows-a-flag"},
	{cmd: cmdBranchCreate, args: []string{projectName, branchNew}, format: formatUnknown, fixture: "none",
		wantExit: 1, name: nameUnknownFormat},

	{cmd: cmdPipelineRunList, format: formatJSON, env: inSelectedEnv, fixture: "runs-namespace",
		name: nameEnvNamespace},
	{cmd: cmdPipelineRunGet, args: []string{runSucceeded}, format: formatJSON, env: inSelectedEnv,
		fixture: "run-namespace", name: nameEnvNamespace},
	{cmd: cmdPipelineRunLogs, args: []string{runFailed, "--task", "compile"}, format: formatJSON, env: inSelectedEnv,
		fixture: "logs-namespace", name: nameEnvNamespace},
	{cmd: cmdPipelineRunStart, args: []string{startPipeline, "--param", "git-revision=main"}, format: formatJSON,
		env: inSelectedEnv, fixture: "start-namespace", name: nameEnvNamespace},
	{cmd: cmdPipelineRunRerun, args: []string{runFailed}, format: formatJSON, env: inSelectedEnv,
		fixture: "rerun-namespace", name: nameEnvNamespace},
	{cmd: cmdPipelineRunStop, args: []string{stopRunA}, format: formatJSON, env: inSelectedEnv,
		fixture: "stop-namespace", name: nameEnvNamespace},
	{cmd: cmdProjectBuild, args: []string{buildProject, "--branch", "main"}, format: formatJSON, env: inSelectedEnv,
		fixture: "build-namespace", name: nameEnvNamespace},
	{cmd: cmdProjectList, format: formatJSON, env: inSelectedEnv, fixture: "projects-namespace",
		name: nameEnvNamespace},
	{cmd: cmdProjectGet, args: []string{projectName}, format: formatJSON, env: inSelectedEnv,
		fixture: "project-read-namespace", name: nameEnvNamespace},
	{cmd: cmdBranchList, args: []string{projectName}, format: formatJSON, env: inSelectedEnv,
		fixture: "branches-namespace", name: nameEnvNamespace},
	{cmd: cmdBranchGet, args: []string{projectName, "main"}, format: formatJSON, env: inSelectedEnv,
		fixture: "branch-namespace", name: nameEnvNamespace},
	{cmd: cmdBranchCreate, args: []string{projectName, branchNew}, format: formatJSON, env: inSelectedEnv,
		fixture: "branch-create-namespace", name: nameEnvNamespace},
	{cmd: cmdBranchFind, args: []string{"main"}, format: formatJSON, env: inSelectedEnv,
		fixture: "branches-find-namespace", name: nameEnvNamespace},
	{cmd: cmdDeploymentList, format: formatJSON, env: inSelectedEnv, fixture: "deployments-namespace",
		name: nameEnvNamespace},
	{cmd: cmdDeploymentGet, args: []string{envDeployment}, format: formatJSON, env: inSelectedEnv,
		fixture: "deployment-namespace", name: nameEnvNamespace},
	{cmd: cmdEnvList, args: []string{envDeployment}, format: formatJSON, env: inSelectedEnv,
		fixture: "environments-namespace", name: nameEnvNamespace},
	{cmd: cmdEnvGet, args: []string{envDeployment, envQA}, format: formatJSON, env: inSelectedEnv,
		fixture: "environment-namespace", name: nameEnvNamespace},
	{cmd: cmdEnvProjects, args: []string{envDeployment, envName}, format: formatJSON, env: inSelectedEnv,
		fixture: "env-projects-namespace", name: nameEnvNamespace},
	{cmd: cmdEnvDeploy, args: deployArgs, format: formatJSON, env: inSelectedEnv, fixture: "deploy-namespace",
		name: nameEnvNamespace},
	{cmd: cmdEnvPods, args: []string{envDeployment, envName}, format: formatJSON, env: inSelectedEnv,
		fixture: "env-namespace", name: nameEnvNamespace},
	{cmd: cmdEnvEvents, args: []string{envDeployment, envName}, format: formatJSON, env: inSelectedEnv,
		fixture: "env-namespace", name: nameEnvNamespace},
	{cmd: cmdProjectVersions, args: []string{projectName}, format: formatJSON, env: inSelectedEnv,
		fixture: "project-namespace", name: nameEnvNamespace},
	{cmd: cmdProjectDeployments, args: []string{projectName}, format: formatJSON, env: inSelectedEnv,
		fixture: "project-namespace", name: nameEnvNamespace},

	{cmd: cmdPipelineRunList, format: formatJSON, env: noEnvNamespace, config: inSelectedConfig,
		fixture: "runs-namespace", name: nameConfigFileNamespace},
	{cmd: cmdPipelineRunStart, args: []string{startPipeline, "--param", "git-revision=main"}, format: formatJSON,
		env: noEnvNamespace, config: inSelectedConfig, fixture: "start-namespace", name: nameConfigFileNamespace},
	{cmd: cmdPipelineRunRerun, args: []string{runFailed}, format: formatJSON, env: noEnvNamespace,
		config: inSelectedConfig, fixture: "rerun-namespace", name: nameConfigFileNamespace},
	{cmd: cmdPipelineRunStop, args: []string{stopRunA}, format: formatJSON, env: noEnvNamespace,
		config: inSelectedConfig, fixture: "stop-namespace", name: nameConfigFileNamespace},
	{cmd: cmdProjectList, format: formatJSON, env: noEnvNamespace, config: inSelectedConfig,
		fixture: "projects-namespace", name: nameConfigFileNamespace},
	{cmd: cmdBranchList, args: []string{projectName}, format: formatJSON, env: noEnvNamespace,
		config: inSelectedConfig, fixture: "branches-namespace", name: nameConfigFileNamespace},
	{cmd: cmdBranchCreate, args: []string{projectName, branchNew}, format: formatJSON, env: noEnvNamespace,
		config: inSelectedConfig, fixture: "branch-create-namespace", name: nameConfigFileNamespace},
	{cmd: cmdBranchFind, args: []string{"main"}, format: formatJSON, env: noEnvNamespace,
		config: inSelectedConfig, fixture: "branches-find-namespace", name: nameConfigFileNamespace},
	{cmd: cmdDeploymentList, format: formatJSON, env: noEnvNamespace, config: inSelectedConfig,
		fixture: "deployments-namespace", name: nameConfigFileNamespace},
	{cmd: cmdEnvList, args: []string{envDeployment}, format: formatJSON, env: noEnvNamespace,
		config: inSelectedConfig, fixture: "environments-namespace", name: nameConfigFileNamespace},
	{cmd: cmdEnvProjects, args: []string{envDeployment, envName}, format: formatJSON, env: noEnvNamespace,
		config: inSelectedConfig, fixture: "env-projects-namespace", name: nameConfigFileNamespace},
	{cmd: cmdEnvDeploy, args: deployArgs, format: formatJSON, env: noEnvNamespace, config: inSelectedConfig,
		fixture: "deploy-namespace", name: nameConfigFileNamespace},

	{cmd: cmdProjectList, format: formatJSON, env: map[string]string{"KRCI_NAMESPACE": baseNamespace},
		config: inSelectedConfig, fixture: "projects", name: "env-namespace-over-config-file"},
	{cmd: cmdProjectList, args: []string{"-n", selectedNamespace}, format: formatJSON,
		env: map[string]string{"KRCI_NAMESPACE": baseNamespace}, fixture: "projects-namespace",
		name: "namespace-flag-over-env"},
	{cmd: cmdProjectList, args: []string{"-n", selectedNamespace}, format: formatJSON, env: noEnvNamespace,
		config: "namespace: " + baseNamespace + "\n", fixture: "projects-namespace",
		name: "namespace-flag-over-config-file"},
}

const (
	nameEnvNamespace        = "env-namespace"
	nameConfigFileNamespace = "config-file-namespace"
)

var (
	inSelectedEnv = map[string]string{"KRCI_NAMESPACE": selectedNamespace}

	// noEnvNamespace leaves the namespace to config.yaml.
	noEnvNamespace = map[string]string{"KRCI_NAMESPACE": ""}

	inSelectedConfig = "namespace: " + selectedNamespace + "\n"
)

// stopTooMany is one name over the 100 that one stop takes.
var stopTooMany = func() []string {
	names := make([]string, 101)
	for i := range names {
		names[i] = "run-" + strconv.Itoa(i+1)
	}

	return names
}()

// route answers one request. kind and name match resourceConfig.kind and name
// of the POST body, empty matching anything. namespace matches the namespace
// of the POST body or the namespace query; empty matches only a request that
// sends no namespace field or parameter. query is a substring of the raw
// query. params, when set, is the exact set of query parameters. bodyContains
// are substrings of the raw request body. status 0 is 200. body is the
// response, served as contentType, empty for JSON.
type route struct {
	method, path, kind, name, namespace, query string
	params                                     url.Values
	bodyContains                               []string
	status                                     int
	body, contentType                          string
	header                                     http.Header

	// escapedPath, when set, is the path as sent, percent-encoding included.
	escapedPath string
}

// request is what a route matches besides the method, path and raw query.
// namespaceSent: the body has a namespace field or the query a namespace
// parameter, also with an empty value.
type request struct {
	kind, name, namespace, body string
	namespaceSent               bool
}

func (rt route) matches(r *http.Request, req request) bool {
	return rt.method == r.Method && rt.path == r.URL.Path &&
		(rt.kind == "" || rt.kind == req.kind) &&
		(rt.name == "" || rt.name == req.name) &&
		rt.namespace == req.namespace && (rt.namespace != "" || !req.namespaceSent) &&
		strings.Contains(r.URL.RawQuery, rt.query) &&
		(rt.params == nil || maps.EqualFunc(rt.params, r.URL.Query(), slices.Equal[[]string])) &&
		!slices.ContainsFunc(rt.bodyContains, func(s string) bool { return !strings.Contains(req.body, s) }) &&
		(rt.escapedPath == "" || rt.escapedPath == r.URL.EscapedPath())
}

func (rt route) in(ns string) route {
	rt.namespace = ns

	return rt
}

// fixtures returns the route tables by name and the set of fixture file paths
// they read. Bodies are files under fixturesDir. Routes are in baseNamespace
// unless set otherwise. The first matching route answers. "none" serves no
// route: its rows must fail before any request.
func fixtures(t *testing.T) (map[string][]route, map[string]bool) {
	t.Helper()

	files := map[string]bool{}
	file := func(name string) string {
		path := filepath.Join(fixturesDir, name+".json")
		files[path] = true

		b, err := os.ReadFile(path)
		require.NoError(t, err)

		return string(b)
	}

	unauthorized := file("unauthorized")
	unauthorizedPlain := file("unauthorized-plain")
	notFound := file("not-found")
	fail := func(rt route, status int, body string) route {
		rt.status, rt.body = status, body

		return rt
	}
	deny := func(rt route) route { return fail(rt, http.StatusUnauthorized, unauthorized) }
	// A proxy or SPA fallback answering with a web page.
	page := func(rt route) route {
		rt.body, rt.contentType = "<!doctype html><html></html>", "text/html; charset=utf-8"

		return rt
	}
	missing := func(rt route) route { return fail(rt, http.StatusNotFound, notFound) }
	unknownReason := file("unknown-reason")
	badRequest := file("bad-request")
	reject := func(rt route) route { return fail(rt, http.StatusBadRequest, badRequest) }
	denyAll := func(rts []route) []route {
		out := make([]route, 0, len(rts))
		for _, rt := range rts {
			out = append(out, deny(rt))
		}

		return out
	}

	at := func(method, path, body string) route {
		return route{method: method, path: path, namespace: baseNamespace, body: file(body)}
	}

	list := func(kind, body string) route {
		rt := at(http.MethodPost, pathList, body)
		rt.kind = kind

		return rt
	}

	// getQuery is a GET route with exactly params; a namespace parameter in
	// params is the route namespace. The sonar and sca routes take none.
	getQuery := func(path string, params url.Values, body string) route {
		rt := at(http.MethodGet, path, body).in(params.Get("namespace"))
		rt.params = params

		return rt
	}

	// typed is a GET route that takes a namespace: baseNamespace.
	typed := func(path string, params url.Values, body string) route {
		params = maps.Clone(params)
		params.Set("namespace", baseNamespace)

		return getQuery(path, params, body)
	}

	inSelectedNamespace := func(rt route) route {
		rt = rt.in(selectedNamespace)
		if rt.params != nil {
			rt.params = maps.Clone(rt.params)
			rt.params.Set("namespace", selectedNamespace)
		}

		return rt
	}

	runs := typed(pathRuns, url.Values{}, "runs-page")
	reviewRuns := typed(pathRuns, url.Values{
		"project": {projectName}, "changeNumber": {"42"}, "type": {"review"}, "status": {"Failed"},
	}, "runs-review")
	sourceBranchRuns := typed(pathRuns, url.Values{
		"project": {projectName}, "sourceBranch": {sourceBranch},
	}, "runs-source-branch")
	rerunRuns := typed(pathRuns, url.Values{"project": {projectName}, "type": {"build"}}, "runs-rerun")
	deployRuns := typed(pathRuns, url.Values{"type": {"deploy"}, "deployment": {"demo"}}, "runs-deploy")
	runsEmptyOf := func(params url.Values) route { return typed(pathRuns, params, "runs-empty") }
	liveOnly := runs
	liveOnly.body = file("runs-live-only")
	runRead := func(name, body string) route { return typed(pathRuns+"/"+name, url.Values{}, body) }
	logsQuery := func(extra url.Values) url.Values {
		q := url.Values{"task": {"compile"}}
		maps.Copy(q, extra)

		return q
	}
	logs := typed(pathRuns+"/"+runFailed+"/logs",
		logsQuery(url.Values{"step": {"build"}, "lines": {"50"}, "contains": {"build"}}), "logs-available")
	logsNotReady := typed(pathRuns+"/"+runFailed+"/logs", logsQuery(nil), "logs-not-ready")
	logsNoMatch := typed(pathRuns+"/"+runFailed+"/logs", logsQuery(url.Values{"contains": {"panic"}}),
		"logs-no-match")
	logsLint := typed(pathRuns+"/"+runFailed+"/logs", logsQuery(url.Values{"task": {"lint"}}), "logs-not-ready")
	start := at(http.MethodPost, pathRuns, "start-created")
	start.status = http.StatusCreated
	start.bodyContains = []string{`"pipeline":"` + startPipeline + `"`}
	buildOf := func(branch, escaped string) route {
		rt := at(http.MethodPost, pathProjects+"/"+buildProject+"/branches/"+branch+"/builds", "build-created")
		rt.escapedPath = pathProjects + "/" + buildProject + "/branches/" + escaped + "/builds"
		rt.status = http.StatusCreated

		return rt
	}
	build := buildOf("main", "main")
	rerunOf := func(name, body string) route {
		rt := at(http.MethodPost, pathRuns+"/"+name+"/reruns", body)
		rt.status = http.StatusCreated

		return rt
	}
	rerun := rerunOf(runFailed, "rerun-created")
	rerunParams := rerun
	rerunParams.bodyContains = []string{`"git-revision":"main"`, `"extra-args":"-DskipTests"`}
	rerunDryRun := rerunOf(runFailed, "rerun-dry-run")
	rerunDryRun.bodyContains = []string{`"dryRun":true`, `"git-revision":"main"`}
	cfgRoute := at(http.MethodGet, pathConfig, "config").in("")
	deployItems := []string{
		`{"project":"my-app","version":"main-20260102-100000"}`, `{"project":"my-web","version":"2.0.1"}`,
	}
	deploy := at(http.MethodPost, pathDeploy, "deploy-created")
	deploy.status = http.StatusCreated
	deploy.bodyContains = deployItems
	deployCustomValues := at(http.MethodPost, pathDeploy, "deploy-custom-values")
	deployCustomValues.status = http.StatusCreated
	deployCustomValues.bodyContains = []string{
		`{"customValues":true,"project":"my-app","version":"main-20260102-100000"}`,
		`{"customValues":false,"project":"my-web","version":"2.0.1"}`,
	}
	deployDryRun := at(http.MethodPost, pathDeploy, "deploy-dry-run")
	deployDryRun.status = http.StatusCreated
	deployDryRun.bodyContains = append([]string{`"dryRun":true`}, deployItems...)

	pipeline := at(http.MethodPost, pathGet, "env-cdpipeline")
	pipeline.kind, pipeline.name = kindCDPipeline, envDeployment

	stages := list("Stage", "env-stages")
	pods := list("Pod", "env-pods").in(envNamespace)
	events := list("Event", "env-events").in(envNamespace)
	env := []route{stages, pipeline, pods, events}

	labelled := func(rt route, key, value string) route {
		rt.bodyContains = []string{`"` + key + `":"` + value + `"`}

		return rt
	}
	codebase := at(http.MethodPost, pathGet, "project-codebase")
	codebase.kind, codebase.name = "Codebase", projectName
	byProject := []string{`"labels":{"app.edp.epam.com/codebase":"` + projectName + `"}`}
	streams := list("CodebaseImageStream", "project-image-streams")
	streams.bodyContains = byProject
	branches := list("CodebaseBranch", "project-branches")
	branches.bodyContains = byProject
	cdpipelines := list(kindCDPipeline, "deployment-cdpipelines")
	projectApps := list("Application", "project-applications")
	projectApps.bodyContains = []string{`"labels":{"app.edp.epam.com/app-name":"` + projectName + `"}`}
	project := []route{
		codebase, streams, branches, cdpipelines, stages, projectApps,
	}
	longCodebase := codebase
	longCodebase.name = longName
	longProject := []route{
		missing(longCodebase),
		reject(labelled(streams, "app.edp.epam.com/codebase", longName)),
		reject(labelled(branches, "app.edp.epam.com/codebase", longName)),
	}

	sonar := []route{
		getQuery(pathSonarList, url.Values{"page": {"1"}, "pageSize": {"50"}}, "sonar-projects"),
		getQuery(pathSonarGet, url.Values{}, "sonar-project"),
		getQuery(pathSonarGate, url.Values{"branch": {"main"}}, "sonar-gate"),
		getQuery(pathSonarIssues,
			url.Values{"pullRequest": {"42"}, "p": {"1"}, "ps": {"25"}},
			"sonar-issues"),
	}

	startParam := start
	startParam.bodyContains = slices.Concat(start.bodyContains, []string{`"git-revision":"main"`})
	buildBranch := build

	// stop is the PATCH of one run that answers body.
	stop := func(name, body string) route {
		rt := at(http.MethodPatch, pathRuns+"/"+name, body)
		rt.bodyContains = []string{`"state":"stopped"`}

		return rt
	}
	stopA := stop(stopRunA, "stop-a-stopping")
	stopB := stop(stopRunB, "stop-b-stopping")

	environments := typed(pathEnvironments, url.Values{}, "environments-page")
	environmentsEmpty := typed(pathEnvironments, url.Values{}, "environments-empty")
	environmentsFirst := typed(pathEnvironments, url.Values{"limit": {"1"}}, "environments-first-page")
	environmentsLast := typed(pathEnvironments, url.Values{"limit": {"1"}, "cursor": {envCursor}},
		"environments-last-page")
	environmentsLimit := fail(typed(pathEnvironments, url.Values{"limit": {"101"}}, "environments-page"),
		http.StatusBadRequest, file("environments-invalid-input"))
	deploymentNotFound := file("environments-deployment-not-found")
	environmentsDenied := file("environments-permission-denied")
	environmentsUnauthenticated := file("environments-unauthenticated")
	environment := typed(pathEnvironments+"/"+envQA, url.Values{}, "environment-qa")
	environmentFailed := typed(pathEnvironments+"/"+envFailed, url.Values{}, "environment-failed")
	environmentMissing := fail(typed(pathEnvironments+"/"+missingEnv, url.Values{}, "environment-qa"),
		http.StatusNotFound, file("environments-environment-not-found"))
	envProjectsOf := func(environment, body string) route {
		return typed(pathEnvironments+"/"+environment+"/projects", url.Values{}, body)
	}
	envProjects := envProjectsOf(envName, "env-projects-page")

	projects := typed(pathProjects, url.Values{}, "projects-page")
	resourcesEmpty := at(http.MethodPost, pathList, "resources-empty")
	noIssues := getQuery(pathSonarIssues, url.Values{"p": {"1"}, "ps": {"25"}}, "sonar-issues-empty")
	projectsWith := func(params url.Values, body string) route { return typed(pathProjects, params, body) }
	projectRead := typed(pathProjects+"/"+projectName, url.Values{}, "project-read")

	scaList := getQuery(pathSCAList, url.Values{
		"excludeInactive": {"true"}, "onlyRoot": {"true"}, "pageNumber": {"1"}, "pageSize": {"25"},
	}, "sca-projects")
	scaGet := getQuery(pathSCAGet, url.Values{}, "sca-project")
	scaComponents := getQuery(pathSCAComponents, url.Values{
		"pageNumber": {"1"}, "pageSize": {"50"}, "severity": {"CRITICAL,HIGH"},
	}, "sca-components")
	scaFindings := getQuery(pathSCAFindings, url.Values{"suppressed": {"false"}}, "sca-findings")
	sca := []route{scaList, projectRead, scaGet, scaComponents, scaFindings}
	scaRelease := getQuery(pathSCARelease, url.Values{}, "sca-project")
	scaRelease.escapedPath = pathSCAReleaseSent
	branchPage := func(params url.Values, body string) route { return typed(pathBranches, params, body) }
	branchList := branchPage(url.Values{}, "branches-page")
	// branchRead matches the branch segment as sent: escaped.
	branchRead := func(name, escaped, body string) route {
		rt := typed(pathBranches+"/"+name, url.Values{}, body)
		rt.escapedPath = pathBranches + "/" + escaped

		return rt
	}
	branchMain := branchRead("main", "main", "branch-main")
	branchReleaseRead := branchRead(branchRelease, "release%2F1.0", "branch-release")
	branchCreateOf := func(name, body string, fields ...string) route {
		rt := at(http.MethodPost, pathBranches, body)
		rt.status = http.StatusCreated
		rt.bodyContains = append([]string{`"name":` + strconv.Quote(name)}, fields...)

		return rt
	}
	branchCreate := branchCreateOf(branchNew, "branch-created")
	branchExists := file("branch-exists")
	branchCreateUnknown := file("branch-create-unknown-reason")
	failTraced := func(rt route, status int, body, id string) route {
		rt = fail(rt, status, body)
		rt.header = http.Header{"X-Request-Id": {id}}

		return rt
	}
	branchCreateFail := func(status int, body string) route {
		return failTraced(branchCreate, status, body, requestID)
	}

	findOf := func(params url.Values, body string) route { return typed(pathBranchFind, params, body) }
	findMain := url.Values{"name": {"main"}}
	findPage := func(extra url.Values, body string) route {
		params := maps.Clone(findMain)
		maps.Copy(params, extra)

		return findOf(params, body)
	}
	branchFind := findOf(findMain, "branches-find")
	findFeature := func(body string) route { return findOf(url.Values{"name": {featureBranch}}, body) }

	deployments := typed(pathDeployments, url.Values{}, "deployments-page")
	deploymentsEmpty := typed(pathDeployments, url.Values{}, "deployments-empty")
	deploymentsFirst := typed(pathDeployments, url.Values{"limit": {"1"}}, "deployments-first")
	deploymentsLast := typed(pathDeployments, url.Values{"limit": {"1"}, "cursor": {deploymentsCursor}},
		"deployments-last")
	deploymentsBadLimit := typed(pathDeployments, url.Values{"limit": {"101"}}, "deployments-page")
	deployment := func(name string) route {
		return typed(pathDeployments+"/"+name, url.Values{}, "deployment-read")
	}

	tables := map[string][]route{
		"runs":               {runs},
		"runs-namespace":     {inSelectedNamespace(runs)},
		"run-namespace":      {inSelectedNamespace(runRead(runSucceeded, "run-succeeded"))},
		"logs-namespace":     {inSelectedNamespace(logsNotReady)},
		"start-namespace":    {inSelectedNamespace(startParam)},
		"build-namespace":    {inSelectedNamespace(buildBranch)},
		"runs-review":        {reviewRuns},
		"runs-source-branch": {sourceBranchRuns},
		"runs-rerun":         {rerunRuns},
		"runs-deploy":        {deployRuns},
		"runs-empty-deployment-404": {
			runsEmptyOf(url.Values{"deployment": {"ghost"}}),
			fail(typed(pathDeployments+"/ghost", url.Values{}, "deployment-read"), http.StatusNotFound,
				file("deployment-not-found")),
		},
		"runs-empty-env-404": {
			runsEmptyOf(url.Values{"deployment": {envDeployment}, "environment": {missingEnv}}), environmentMissing,
		},
		"runs-empty-env": {
			runsEmptyOf(url.Values{"deployment": {envDeployment}, "environment": {envQA}}), environment,
		},
		"runs-live-only":            {liveOnly},
		"runs-401":                  {deny(runs)},
		"run-succeeded":             {runRead(runSucceeded, "run-succeeded")},
		"run-rerun":                 {runRead(runRerun, "run-rerun")},
		"run-deploy":                {runRead(runDeploy, "run-deploy")},
		"run-deploy-auto":           {runRead(runDeployAuto, "run-deploy-auto")},
		"run-failed":                {runRead(runFailed, "run-failed")},
		"run-failed-no-step":        {runRead(runFailedNoStep, "run-failed-no-step")},
		"run-404":                   {fail(runRead("ghost", "run-succeeded"), http.StatusNotFound, file("run-not-found"))},
		"run-403":                   {fail(runRead(runFailed, "run-failed"), http.StatusForbidden, file("permission-denied"))},
		"logs":                      {logs},
		"logs-not-ready":            {logsNotReady},
		"logs-no-match":             {logsNoMatch},
		"logs-404":                  {fail(logsLint, http.StatusNotFound, file("task-not-found"))},
		"logs-401":                  {deny(logsNotReady)},
		"start":                     {startParam},
		"start-401":                 {deny(start)},
		"build":                     {buildBranch},
		"build-401":                 {deny(build)},
		"build-404-unknown-reason":  {fail(build, http.StatusNotFound, unknownReason)},
		"build-default-branch":      {projectRead, build},
		"project-no-default-branch": {typed(pathProjects+"/"+projectName, url.Values{}, "project-no-default-branch")},
		"build-release":             {buildOf(branchRelease, "release%2F1.0")},
		"env":                       env,
		"env-pods-401":              append([]route{deny(pods)}, env...),
		"env-events-401":            append([]route{deny(events)}, env...),
		"cdpipeline-404":            append([]route{missing(pipeline)}, env...),
		"project":                   project,
		"project-not-deployed":      {resourcesEmpty, projectRead},
		"project-not-deployed-404": {
			resourcesEmpty, fail(projectRead, http.StatusNotFound, file("project-not-found")),
		},
		"codebase-404":      append([]route{missing(codebase)}, project...),
		"long-project":      longProject,
		"image-streams-401": append([]route{deny(streams)}, project...),
		"cdpipelines-401":   append([]route{deny(cdpipelines)}, project...),
		"deployments-401-plain": {
			fail(deployments, http.StatusUnauthorized, unauthorizedPlain)},
		"deployments-html": {page(deployments)},
		"config":           {cfgRoute},
		"none":             {},
		"config-401":       {deny(cfgRoute)},
		"sonar":            sonar,
		"sonar-401":        denyAll(sonar),
		"sonar-no-issues":  append([]route{noIssues}, sonar...),
		"sonar-no-project": {noIssues, missing(getQuery(pathSonarGet, url.Values{}, "sonar-project"))},
		"sca":              sca,
		"sca-401":          denyAll(sca),
		"sca-release":      {scaRelease},
		"sca-502":          {fail(scaList, http.StatusBadGateway, file("sca-bad-gateway"))},
		"sca-503":          {fail(scaList, http.StatusServiceUnavailable, file("sca-unavailable"))},
		"sca-504":          {fail(scaList, http.StatusGatewayTimeout, file("sca-gateway-timeout"))},
		"sca-get-503":      {projectRead, fail(scaGet, http.StatusServiceUnavailable, file("sca-unavailable"))},
		"project-503": {
			fail(typed(pathProjects+"/"+projectName, url.Values{}, "project-read"), http.StatusServiceUnavailable,
				file("project-unavailable"))},

		"stop":           {stopA, stopB},
		"stop-skipped":   {stopA, stop(runSucceeded, "stop-succeeded-skipped")},
		"stop-failed":    {stopA, stop(stopRunB, "stop-b-failed")},
		"stop-namespace": {inSelectedNamespace(stop(stopRunA, "stop-a-namespace"))},
		"stop-dotted":    {stop(stopRunDotted, "stop-dotted-skipped")},
		"stop-403":       {stopA, fail(stopB, http.StatusForbidden, file("stop-permission-denied"))},
		"stop-401":       {deny(stopA), deny(stopB)},
		"stop-404":       {stopA, fail(stopB, http.StatusNotFound, file("stop-route-missing"))},

		"env-projects":           {envProjects},
		"env-projects-promoted":  {envProjectsOf(envQA, "env-projects-promoted")},
		"env-projects-new-field": {envProjectsOf(envName, "env-projects-new-field")},
		"env-projects-namespace": {inSelectedNamespace(envProjects)},
		"env-projects-401":       {deny(envProjects)},
		"env-projects-403":       {fail(envProjects, http.StatusForbidden, environmentsDenied)},
		"env-projects-404-deployment": {
			fail(envProjects, http.StatusNotFound, deploymentNotFound)},
		"env-projects-404-environment": {
			fail(envProjectsOf(missingEnv, "env-projects-page"), http.StatusNotFound,
				file("environments-environment-not-found"))},
		"env-projects-404-no-reason": {missing(envProjects)},
		// pods and events stay in the target namespace of the environment.
		"env-namespace": {
			inSelectedNamespace(stages), inSelectedNamespace(pipeline), pods, events,
		},
		"project-namespace": {
			inSelectedNamespace(codebase), inSelectedNamespace(streams), inSelectedNamespace(branches),
			inSelectedNamespace(cdpipelines), inSelectedNamespace(stages), inSelectedNamespace(projectApps),
		},
		"environments":            {environments},
		"environments-empty":      {environmentsEmpty},
		"environments-new-field":  {typed(pathEnvironments, url.Values{}, "environments-new-field")},
		"environments-first-page": {environmentsFirst},
		"environments-last-page":  {environmentsLast},
		"environments-namespace":  {inSelectedNamespace(environments)},
		"environments-400":        {environmentsLimit},
		"environments-404":        {fail(environments, http.StatusNotFound, deploymentNotFound)},
		"environments-403":        {fail(environments, http.StatusForbidden, environmentsDenied)},
		"environments-401":        {fail(environments, http.StatusUnauthorized, environmentsUnauthenticated)},
		"environment":             {environment},
		"environment-failed":      {environmentFailed},
		"environment-new-field":   {typed(pathEnvironments+"/"+envQA, url.Values{}, "environment-new-field")},
		"environment-namespace":   {inSelectedNamespace(environment)},
		"environment-404-deployment": {
			fail(environment, http.StatusNotFound, deploymentNotFound)},
		"environment-404-environment": {environmentMissing},
		"environment-404-unknown-reason": {
			fail(environment, http.StatusNotFound, unknownReason)},
		"environment-400": {fail(environment, http.StatusBadRequest, file("environment-invalid-input"))},
		"environment-403": {fail(environment, http.StatusForbidden, environmentsDenied)},
		"environment-401": {fail(environment, http.StatusUnauthorized, environmentsUnauthenticated)},

		"projects":       {projects},
		"projects-empty": {projectsWith(url.Values{}, "projects-empty")},
		"projects-next":  {projectsWith(url.Values{"limit": {"1"}}, "projects-page-next")},
		"projects-cursor": {projectsWith(url.Values{"limit": {"1"}, "cursor": {projectsCursor}},
			"projects-my-lib")},
		"projects-type":      {projectsWith(url.Values{"type": {"library"}}, "projects-my-lib")},
		"projects-search":    {projectsWith(url.Values{"search": {"LIB"}}, "projects-my-lib")},
		"projects-namespace": {inSelectedNamespace(projects)},
		"projects-limit-over": {fail(projectsWith(url.Values{"limit": {"101"}}, "projects-page"),
			http.StatusBadRequest, file("projects-limit-over"))},
		"projects-limit-zero": {fail(projectsWith(url.Values{"limit": {"0"}}, "projects-page"),
			http.StatusBadRequest, file("projects-limit-zero"))},
		"projects-403":               {fail(projects, http.StatusForbidden, file("projects-permission-denied"))},
		"projects-401":               {fail(projects, http.StatusUnauthorized, file("unauthenticated"))},
		"project-read":               {projectRead},
		"project-read-namespace":     {inSelectedNamespace(projectRead)},
		"project-read-new-field":     {typed(pathProjects+"/"+projectName, url.Values{}, "project-read-new-field")},
		"project-404":                {fail(projectRead, http.StatusNotFound, file("project-not-found"))},
		"project-404-unknown-reason": {fail(projectRead, http.StatusNotFound, unknownReason)},
		"project-404-status-phrase": {
			fail(projectRead, http.StatusNotFound, file("status-phrase-reason"))},
		"project-403": {fail(projectRead, http.StatusForbidden, file("project-permission-denied"))},
		"project-401": {fail(projectRead, http.StatusUnauthorized, file("unauthenticated"))},

		"branches":       {branchList},
		"branches-empty": {branchPage(url.Values{}, "branches-empty")},
		"branches-next":  {branchPage(url.Values{"limit": {"1"}}, "branches-next")},
		"branches-cursor": {branchPage(url.Values{"limit": {"1"}, "cursor": {branchCursor}},
			"branches-cursor")},
		"branches-invalid-limit": {fail(branchPage(url.Values{"limit": {"101"}}, "branches-page"),
			http.StatusBadRequest, file("branch-invalid-limit"))},
		"branches-namespace": {inSelectedNamespace(branchList)},
		"branches-404":       {fail(branchList, http.StatusNotFound, file("branch-project-not-found"))},
		"branches-403":       {fail(branchList, http.StatusForbidden, file("branch-permission-denied"))},
		"branches-401":       {fail(branchList, http.StatusUnauthorized, file("unauthenticated"))},
		"branch":             {branchMain},
		"branch-release":     {branchReleaseRead},
		"branch-two-slashes": {branchRead(branchTwoSlashes, "feature%2Fteam%2Fx", "branch-two-slashes")},
		"branch-stale":       {branchRead(branchStale, "feature%2Fgone", "branch-stale")},
		"branch-newer-field": {branchRead("main", "main", "branch-newer-field")},
		"branch-namespace":   {inSelectedNamespace(branchMain)},
		"branch-409":         {fail(branchReleaseRead, http.StatusConflict, file("branch-ambiguous"))},
		"branch-project-404": {fail(branchMain, http.StatusNotFound, file("branch-project-not-found"))},
		"branch-404": {fail(branchRead("ghost", "ghost", "branch-main"), http.StatusNotFound,
			file("branch-not-found"))},
		"branch-404-unknown-reason": {fail(branchMain, http.StatusNotFound, unknownReason)},
		"branch-403":                {fail(branchMain, http.StatusForbidden, file("branch-permission-denied"))},
		"branch-401":                {fail(branchMain, http.StatusUnauthorized, file("unauthenticated"))},
		"branch-400": {fail(branchRead(longBranch, longBranch, "branch-main"), http.StatusBadRequest,
			file("branch-invalid-name"))},
		"branches-404-unknown-reason": {fail(branchList, http.StatusNotFound, unknownReason)},

		"branches-find":           {branchFind},
		"branches-find-feature":   {findFeature("branches-find-feature")},
		"branches-find-failed":    {findFeature("branches-find-failed")},
		"branches-find-running":   {findFeature("branches-find-running")},
		"branches-find-cancelled": {findFeature("branches-find-cancelled")},
		"branches-find-empty":     {findOf(url.Values{"name": {"ghost"}}, "branches-find-empty")},
		"branches-find-next":      {findPage(url.Values{"limit": {"1"}}, "branches-find-next")},
		"branches-find-cursor": {findPage(url.Values{"limit": {"1"}, "cursor": {findCursor}},
			"branches-find-cursor")},
		"branches-find-namespace": {inSelectedNamespace(branchFind)},
		"branches-find-400": {fail(findPage(url.Values{"limit": {"1"}, "cursor": {"forged-cursor"}},
			"branches-find-next"), http.StatusBadRequest, file("branches-find-invalid-cursor"))},
		"branches-find-403": {fail(branchFind, http.StatusForbidden, file("branches-find-permission-denied"))},
		"branches-find-401": {fail(branchFind, http.StatusUnauthorized, file("unauthenticated"))},
		"branches-find-route-missing": {fail(branchFind, http.StatusNotFound,
			file("branches-find-route-missing"))},
		"branches-find-404-no-reason":      {missing(branchFind)},
		"branches-find-404-unknown-reason": {fail(branchFind, http.StatusNotFound, unknownReason)},
		"branches-find-html":               {page(branchFind)},

		"branch-create": {branchCreate},
		"branch-create-every-flag": {branchCreateOf(branchNew, "branch-created-every-flag",
			`"fromCommit":"`+fromCommit+`"`, `"buildPipeline":"`+buildPipelineName+`"`,
			`"reviewPipeline":"`+reviewPipeline+`"`)},
		"branch-create-release":     {branchCreateOf(branchNewRelease, "branch-created-release")},
		"branch-create-two-slashes": {branchCreateOf(branchTwoSlashes, "branch-created-two-slashes")},
		"branch-create-namespace":   {inSelectedNamespace(branchCreate)},
		"branch-create-409":         {branchCreateFail(http.StatusConflict, branchExists)},
		"branch-create-409-status-phrase": {branchCreateFail(http.StatusConflict,
			withStatusPhrase(t, branchExists, http.StatusConflict))},
		"branch-create-409-no-request-id": {fail(branchCreate, http.StatusConflict, branchExists)},
		"branch-create-409-request-id-with-space": {failTraced(branchCreate, http.StatusConflict, branchExists,
			"req 7f3a9c")},
		"branch-create-409-request-id-too-long": {failTraced(branchCreate, http.StatusConflict, branchExists,
			strings.Repeat("r", 129))},
		"branch-create-project-404":   {branchCreateFail(http.StatusNotFound, file("branch-project-not-found"))},
		"branch-create-404-no-reason": {missing(branchCreate)},
		"branch-create-403": {branchCreateFail(http.StatusForbidden,
			file("branch-create-permission-denied"))},
		"branch-create-400": {failTraced(branchCreateOf(branchNew+".", "branch-created"), http.StatusBadRequest,
			file("branch-create-invalid-input"), requestID)},
		"branch-create-unknown-reason": {branchCreateFail(http.StatusConflict, branchCreateUnknown)},
		"branch-create-unknown-reason-status-phrase": {branchCreateFail(http.StatusConflict,
			withStatusPhrase(t, branchCreateUnknown, http.StatusConflict))},
		"branch-create-401": {branchCreateFail(http.StatusUnauthorized, file("unauthenticated"))},
		"branch-create-500-status-phrase": {branchCreateFail(http.StatusInternalServerError,
			`{"error":{"code":"INTERNAL_SERVER_ERROR","message":"Internal Server Error"}}`)},
		"branch-create-route-missing": {branchCreateFail(http.StatusNotFound,
			file("branch-create-route-missing"))},
		"branch-create-html": {page(branchCreate)},
		"branch-create-200":  {fail(branchCreate, http.StatusOK, `{}`)},

		"deployments":                   {deployments},
		"deployments-empty":             {deploymentsEmpty},
		"deployments-first":             {deploymentsFirst},
		"deployments-last":              {deploymentsLast},
		"deployments-400":               {fail(deploymentsBadLimit, http.StatusBadRequest, file("deployments-invalid-limit"))},
		"deployments-namespace":         {inSelectedNamespace(deployments)},
		"deployments-403":               {fail(deployments, http.StatusForbidden, file("deployments-permission-denied"))},
		"deployments-401":               {deny(deployments)},
		"deployments-401-tagged":        {fail(deployments, http.StatusUnauthorized, file("unauthenticated"))},
		"deployment":                    {deployment(envDeployment)},
		"deployment-namespace":          {inSelectedNamespace(deployment(envDeployment))},
		"deployment-404":                {fail(deployment("ghost"), http.StatusNotFound, file("deployment-not-found"))},
		"deployment-404-no-reason":      {missing(deployment("ghost"))},
		"environments-404-no-reason":    {missing(environments)},
		"environment-404-no-reason":     {missing(environment)},
		"branches-404-no-reason":        {missing(branchList)},
		"branch-404-no-reason":          {missing(branchMain)},
		"deployment-404-unknown-reason": {fail(deployment("ghost"), http.StatusNotFound, unknownReason)},
		"deployment-403": {
			fail(deployment(envDeployment), http.StatusForbidden, file("deployment-permission-denied"))},
		"deployment-401":  {deny(deployment(envDeployment))},
		"deployment-html": {page(deployment(envDeployment))},

		"rerun":                    {rerun},
		"rerun-params":             {rerunParams},
		"rerun-dry-run":            {rerunDryRun},
		"rerun-namespace":          {inSelectedNamespace(rerun)},
		"rerun-401":                {deny(rerun)},
		"rerun-404-no-reason":      {missing(rerun)},
		"rerun-404-unknown-reason": {fail(rerun, http.StatusNotFound, unknownReason)},
		"rerun-route-missing":      {fail(rerun, http.StatusNotFound, file("rerun-route-missing"))},
		"rerun-html":               {page(rerun)},

		"deploy":                    {deploy},
		"deploy-custom-values":      {deployCustomValues},
		"deploy-dry-run":            {deployDryRun},
		"deploy-namespace":          {inSelectedNamespace(deploy)},
		"deploy-401":                {deny(deploy)},
		"deploy-404-no-reason":      {missing(deploy)},
		"deploy-404-unknown-reason": {fail(deploy, http.StatusNotFound, unknownReason)},
		"deploy-route-missing":      {fail(deploy, http.StatusNotFound, file("deploy-route-missing"))},
		"deploy-html":               {page(deploy)},
		"rerun-superseded-deploy": {
			fail(rerunOf(runFailedNoStep, "rerun-created"), http.StatusConflict, file("rerun-superseded-deploy")),
			runRead(runFailedNoStep, "run-failed-no-step"),
		},
		"rerun-superseded-unreadable-source": {
			fail(rerun, http.StatusConflict, file("rerun-rerun-superseded")),
			fail(runRead(runFailed, "run-failed"), http.StatusNotFound, file("run-not-found")),
		},
	}

	for _, r := range reasonRows {
		rt := start

		switch r.cmd {
		case cmdProjectBuild:
			rt = build
		case cmdPipelineRunRerun:
			rt = rerun
		case cmdEnvDeploy:
			rt = deploy
		}

		var followUp []route
		if r.cmd == cmdPipelineRunRerun && r.reason == "rerun_superseded" {
			followUp = []route{runRead(runFailed, "run-failed")}
		}

		body := file(r.fixture())
		tables[r.fixture()] = append([]route{fail(rt, r.status, body)}, followUp...)
		tables[r.fixture()+statusPhraseSuffix] = append(
			[]route{fail(rt, r.status, withStatusPhrase(t, body, r.status))}, followUp...)
	}

	return tables, files
}

func withStatusPhrase(t *testing.T, body string, status int) string {
	t.Helper()

	var envelope struct {
		Error map[string]any `json:"error"`
	}

	require.NoError(t, json.Unmarshal([]byte(body), &envelope))
	envelope.Error["message"] = http.StatusText(status)

	b, err := json.Marshal(envelope)
	require.NoError(t, err)

	return string(b)
}

type served struct {
	mu     sync.Mutex
	bodies []string
}

func (s *served) add(body string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.bodies = append(s.bodies, body)
}

func (s *served) list() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.bodies)
}

// portalStub serves routes and records each answer in log. A request whose
// Authorization is not "Bearer " + token, or a request to /rest/v1/resources/*
// whose body clusterName is not cluster, fails the test. An unmatched request
// fails the test and gets 500.
func portalStub(t *testing.T, routes []route, cluster, token string, log *served) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer "+token {
			t.Errorf("%s %s: Authorization = %q, want bearer of the row token", r.Method, r.URL.Path, got)
		}

		var body struct {
			ClusterName    string `json:"clusterName"`
			Namespace      string `json:"namespace"`
			Name           string `json:"name"`
			ResourceConfig struct {
				Kind string `json:"kind"`
			} `json:"resourceConfig"`
		}

		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)

		var fields map[string]json.RawMessage

		_ = json.Unmarshal(raw, &fields)
		_, namespaceInBody := fields["namespace"]

		if strings.HasPrefix(r.URL.Path, pathResources) && body.ClusterName != cluster {
			t.Errorf("%s %s: clusterName = %q, want %q", r.Method, r.URL.Path, body.ClusterName, cluster)
		}

		req := request{
			kind:          body.ResourceConfig.Kind,
			name:          body.Name,
			namespace:     cmp.Or(body.Namespace, r.URL.Query().Get("namespace")),
			body:          string(raw),
			namespaceSent: namespaceInBody || r.URL.Query().Has("namespace"),
		}

		for _, rt := range routes {
			if rt.matches(r, req) {
				maps.Copy(w.Header(), rt.header)
				w.Header().Set("Content-Type", cmp.Or(rt.contentType, "application/json"))
				w.WriteHeader(cmp.Or(rt.status, http.StatusOK))
				_, _ = io.WriteString(w, rt.body)
				log.add(rt.body)

				return
			}
		}

		t.Errorf("unmatched request %s %s %+v query=%q", r.Method, r.URL.EscapedPath(), req, r.URL.RawQuery)
		w.WriteHeader(http.StatusInternalServerError)
		log.add("")
	})
}

// golden compares got with the file at path, or writes it under -update.
func golden(t *testing.T, path string, got []byte) {
	t.Helper()

	if *update {
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, got, 0o644))

		return
	}

	want, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		t.Errorf("golden %s is missing; run: %s", path, regenerate)

		return
	}

	require.NoError(t, err)
	assert.Equal(t, string(want), string(got), path)
}

func TestContract(t *testing.T) {
	for _, row := range contractRows {
		t.Run(row.id(), func(t *testing.T) {
			runContractRow(t, row)
		})
	}
}

func runContractRow(t *testing.T, row contractRow) {
	tables, _ := fixtures(t)
	routes, ok := tables[row.fixture]
	require.True(t, ok, "unknown fixture %q", row.fixture)

	res := runStub(t, routes, row.env, row.config, row.argv())

	norm := strings.NewReplacer(
		res.portalURL, "{{PORTAL}}",
	)

	assert.Equal(t, row.wantExit, res.code, "exit code; stderr = %q", res.stderr)
	golden(t, row.goldenPath("stdout"), []byte(norm.Replace(res.stdout)))
	golden(t, row.goldenPath("stderr"), []byte(norm.Replace(res.stderr)))

	if oneCallVerbs[row.cmd] {
		want := 1
		if strings.HasPrefix(row.fixture, "runs-empty-") {
			want = 2
		}

		assert.LessOrEqual(t, len(res.served), want, "%s sends %d API calls at most", row.cmd, want)

		if row.wantExit == 0 || res.stdout != "" {
			assert.Len(t, res.served, want, "%s sends %d API calls", row.cmd, want)
		}
	}

	if row.cmd == cmdPipelineRunRerun {
		assertRerunCalls(t, row, res)
	}

	message, isErrorEnvelope := errorEnvelopeMessage(res.stdout)
	if isErrorEnvelope {
		assert.Equal(t, "Error: "+message+"\n", res.stderr, "the error envelope has the message of stderr")
	}

	if rawAnswerVerbs[row.cmd] && res.stdout != "" && !isErrorEnvelope && assert.Len(t, res.served, 1) {
		assert.JSONEq(t, res.served[0], res.stdout, "the %s JSON output is the API answer", row.cmd)
	}

	if branchScopedVerbs[row.cmd] && slices.Contains(row.args, "--branch") {
		assert.LessOrEqual(t, len(res.served), 1, "%s with --branch sends one API call", row.cmd)
	}

	if row.cmd == cmdPipelineRunStop && res.stdout != "" {
		assertStopResultsAreTheAnswers(t, res)
	}
}

func assertRerunCalls(t *testing.T, row contractRow, res stubResult) {
	t.Helper()

	want := 1
	if strings.Contains(row.fixture, "superseded") {
		want = 2
	}

	assert.LessOrEqual(t, len(res.served), want, "%s sends %d API calls at most", row.cmd, want)

	if row.wantExit == 0 || res.stdout != "" {
		assert.Len(t, res.served, want, "%s sends %d API calls", row.cmd, want)
	}
}

func errorEnvelopeMessage(stdout string) (string, bool) {
	var env struct {
		SchemaVersion *string `json:"schemaVersion"`
		Error         *struct {
			Message string `json:"message"`
		} `json:"error"`
	}

	if json.Unmarshal([]byte(stdout), &env) != nil || env.SchemaVersion == nil || env.Error == nil {
		return "", false
	}

	return env.Error.Message, true
}

// assertStopResultsAreTheAnswers: stop sends one call per run in name order.
// Each result is the API answer of its call, unknown fields included; a call
// with an error answer has the result failed with reason error.
func assertStopResultsAreTheAnswers(t *testing.T, res stubResult) {
	t.Helper()

	var out struct {
		Results []json.RawMessage `json:"results"`
	}

	require.NoError(t, json.Unmarshal([]byte(res.stdout), &out))
	require.Len(t, res.served, len(out.Results), "stop sends one call per run")

	compact := func(raw string) string {
		var b bytes.Buffer

		require.NoError(t, json.Compact(&b, []byte(raw)))

		return b.String()
	}

	for i, r := range out.Results {
		var served struct {
			Error json.RawMessage `json:"error"`
		}

		if json.Unmarshal([]byte(res.served[i]), &served) == nil && served.Error != nil {
			var got struct{ Result, Reason string }

			require.NoError(t, json.Unmarshal(r, &got))
			assert.Equal(t, struct{ Result, Reason string }{"failed", "error"}, got,
				"result %d: an error answer is a failed result with reason error", i)

			continue
		}

		assert.Equal(t, compact(res.served[i]), compact(string(r)), "result %d is the API answer of call %d", i, i)
	}
}

// oneCallVerbs send one call of the KubeRocketCI API for each run; a --wait
// row on an ended run is one call too. pipelinerun list sends a second call
// for an empty first page with --deployment.
var oneCallVerbs = map[string]bool{
	cmdPipelineRunList: true,
	cmdPipelineRunGet:  true,
	cmdPipelineRunLogs: true,
	cmdEnvList:         true,
	cmdEnvGet:          true,
	cmdEnvProjects:     true,
	cmdEnvDeploy:       true,
	cmdProjectList:     true,
	cmdProjectGet:      true,
	cmdBranchList:      true,
	cmdBranchGet:       true,
	cmdBranchFind:      true,
	cmdBranchCreate:    true,
	cmdDeploymentList:  true,
	cmdDeploymentGet:   true,
}

// branchScopedVerbs read the default branch of the project first when no
// --branch is given.
var branchScopedVerbs = map[string]bool{
	cmdProjectBuild:  true,
	cmdSCAGet:        true,
	cmdSCAComponents: true,
	cmdSCAFindings:   true,
}

// rawAnswerVerbs print the API answer unchanged, unknown fields included,
// whenever they print one.
var rawAnswerVerbs = map[string]bool{
	cmdPipelineRunLogs: true,
	cmdEnvList:         true,
	cmdEnvGet:          true,
	cmdProjectList:     true,
	cmdProjectGet:      true,
	cmdBranchList:      true,
	cmdBranchGet:       true,
	cmdBranchFind:      true,
	cmdBranchCreate:    true,
	cmdDeploymentList:  true,
	cmdDeploymentGet:   true,
}

// stubResult is one CLI run against the stub portal.
type stubResult struct {
	code           int
	stdout, stderr string
	portalURL      string
	served         []string
}

// runStub serves routes from a stub portal and runs argv against it in an
// isolated configuration: the base environment, then extra, with the Factory
// clock at fixedNow. KRCI_PORTAL_URL in extra replaces the stub's URL. A
// non-empty configFile is written as config.yaml.
func runStub(t *testing.T, routes []route, extra map[string]string, configFile string, argv []string) stubResult {
	t.Helper()

	dir := isolatedConfigDir(t)
	if configFile != "" {
		writeConfigFile(t, dir, configFile)
	}

	env := map[string]string{
		"KRCI_CLUSTER_NAME":    baseCluster,
		"KRCI_NAMESPACE":       baseNamespace,
		"KRCI_KEYRING_BACKEND": "file",
		"KRCI_TOKEN":           envToken,
	}
	maps.Copy(env, extra)

	log := &served{}
	srv := httptest.NewServer(portalStub(t, routes, env["KRCI_CLUSTER_NAME"], env["KRCI_TOKEN"], log))
	t.Cleanup(srv.Close)

	if _, ok := extra["KRCI_PORTAL_URL"]; !ok {
		env["KRCI_PORTAL_URL"] = srv.URL
	}

	for k, v := range env {
		t.Setenv(k, v)
	}

	var out, errb bytes.Buffer

	f := newFactory(&out, &errb)
	f.Now = func() time.Time { return fixedNow }

	code := runWith(context.Background(), argv, f)

	return stubResult{code: code, stdout: out.String(), stderr: errb.String(), portalURL: srv.URL, served: log.list()}
}

// Row goldens are unique. Every file under contractDir outside fixturesDir is
// the golden of a row. Every route table is used by a row. Every file under
// fixturesDir is read while building the route tables.
func TestContract_InventoryMatchesRows(t *testing.T) {
	goldens := map[string]bool{}
	used := map[string]bool{}

	for _, row := range contractRows {
		path := row.goldenPath("stdout")
		assert.False(t, goldens[path], "duplicate golden name %q for %q", row.name, row.cmd)
		goldens[path] = true
		goldens[row.goldenPath("stderr")] = true
		used[row.fixture] = true
	}

	tables, files := fixtures(t)
	fixturesRoot := filepath.Clean(fixturesDir) + string(filepath.Separator)

	err := filepath.WalkDir(contractDir, func(path string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir():
		case strings.HasPrefix(path, fixturesRoot):
			assert.True(t, files[path], "%s is read by no route table", path)
		default:
			assert.True(t, goldens[path], "%s is not the golden of any row", path)
		}

		return nil
	})
	require.NoError(t, err)

	for name := range tables {
		assert.True(t, used[name], "fixture %q is used by no row", name)
	}
}

func TestContract_ConfigFixtureHasTheContractVersion(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(fixturesDir, "config.json"))
	require.NoError(t, err)

	var cfg struct {
		ContractVersion string `json:"contractVersion"`
	}

	require.NoError(t, json.Unmarshal(raw, &cfg))
	assert.Equal(t, portal.ContractVersion(), cfg.ContractVersion,
		"contractVersion of %s/config.json is not info.version of the contract copy", fixturesDir)
}

// verbPath is the command path of c without the root name.
func verbPath(c *cobra.Command) string {
	return strings.TrimPrefix(c.CommandPath(), c.Root().Name()+" ")
}

// outputVerbs returns the commands that register -o, keyed by command path
// without the root name.
func outputVerbs(rootCmd *cobra.Command) map[string]bool {
	verbs := map[string]bool{}

	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		if c.Flags().Lookup("output") != nil {
			verbs[verbPath(c)] = true
		}

		for _, sub := range c.Commands() {
			walk(sub)
		}
	}

	walk(rootCmd)

	return verbs
}

func TestContract_EveryOutputVerbHasRows(t *testing.T) {
	rootCmd := root.NewCmdRoot(newFactory(&bytes.Buffer{}, &bytes.Buffer{}), "test", "none", "unknown")
	verbs := outputVerbs(rootCmd)

	success, failure := map[string]int{}, map[string]int{}

	for _, row := range contractRows {
		assert.NotEmpty(t, row.format, "%s sets no format", row.id())
		assert.NotEqual(t, "table", row.format, "%s: table output is not golden-tested", row.id())

		c, rest, err := rootCmd.Find(strings.Fields(row.cmd))
		if assert.NoError(t, err, row.cmd) && assert.Empty(t, rest, row.cmd) {
			assert.Equal(t, verbPath(c), row.cmd, "row cmd is not the command path")
			assert.NotNil(t, c.Flags().Lookup("output"), "%q has no -o flag", row.cmd)
		}

		if row.wantExit == 0 {
			success[row.cmd]++
		} else {
			failure[row.cmd]++
		}
	}

	for verb := range verbs {
		assert.Positive(t, success[verb], "%q has no success row", verb)
		assert.Positive(t, failure[verb], "%q has no error row", verb)
	}
}

const (
	inventoryPath = "../../docs/json-contract-inventory.md"
	schemasPath   = "../../docs/json-schemas.md"

	regenerate = "go test ./cmd/krci -run TestContract -update"

	shapeEnvelope      = "envelope"
	shapeErrorEnvelope = "error envelope"
	shapeBare          = "bare"
	shapeEmpty         = "empty"
)

// inventoryIntro is the header of the inventory rendered by test.
func inventoryIntro(test string) string {
	return strings.Join([]string{
		"# JSON contract inventory",
		"",
		"Generated by `" + test + "` from the contract rows in",
		"`cmd/krci/contract_test.go` and their goldens. Do not edit; regenerate with",
		"`" + regenerate + "`.",
		"",
		"Each row is one run of the CLI against a stub portal serving synthetic data.",
		"stdout: `" + shapeEnvelope + "` has `schemaVersion` and no `error`, `" + shapeErrorEnvelope + "` has",
		"`schemaVersion` and `error`, `" + shapeBare + "` is any other JSON, `" + shapeEmpty + "` is no output.",
		"A row with a config file writes it under a temporary `HOME` in a subshell.",
		"stderr is verbatim, newlines shown as `\\n`. Field rules are in",
		"[json-schemas.md](json-schemas.md).",
		"",
	}, "\n")
}

// TestContract_InventoryDoc compares docs/json-contract-inventory.md with the
// rendering of the rows and their goldens, or rewrites it under -update. Every
// verb with rows has a "## `krci <verb>" section in docs/json-schemas.md.
func TestContract_InventoryDoc(t *testing.T) {
	schemas, err := os.ReadFile(schemasPath)
	require.NoError(t, err)

	var b strings.Builder

	b.WriteString(inventoryIntro(t.Name()))

	for _, verb := range rowVerbs() {
		anchor, ok := schemaAnchor(string(schemas), verb)
		assert.True(t, ok, "%q has no section in %s", verb, schemasPath)

		b.WriteString("\n## `krci " + verb + "`\n\n")
		b.WriteString("Schema: [json-schemas.md](json-schemas.md#" + anchor + ")\n\n")
		b.WriteString("| Case | Command | Exit | stdout | stderr |\n")
		b.WriteString("|---|---|---|---|---|\n")

		for _, row := range contractRows {
			if row.cmd != verb {
				continue
			}

			b.WriteString("| " + strings.Join([]string{
				row.name,
				codeCell(t, row.commandLine()),
				strconv.Itoa(row.wantExit),
				stdoutShape(t, row),
				stderrCell(t, row),
			}, " | ") + " |\n")
		}
	}

	golden(t, inventoryPath, []byte(b.String()))
}

// commandLine is the row as a shell command: env overrides, then the command.
// A row with a config file runs in a subshell that writes it under a temporary
// HOME, leaving the reader's own config untouched.
func (r contractRow) commandLine() string {
	words := make([]string, 0, len(r.env)+1)
	for _, k := range slices.Sorted(maps.Keys(r.env)) {
		words = append(words, k+"="+r.env[k])
	}

	line := strings.Join(append(words, "krci"), " ") + " " + strings.Join(r.argv(), " ")
	if r.config == "" {
		return line
	}

	return "(HOME=$(mktemp -d) && mkdir -p ~/.config/krci && printf '" + printfQuoter.Replace(r.config) +
		"' >~/.config/krci/config.yaml && " + line + ")"
}

// printfQuoter escapes text as a single-quoted printf format.
var printfQuoter = strings.NewReplacer(`\`, `\\`, "%", "%%", "\n", `\n`, "'", `'\''`)

// rowVerbs returns the row commands in order of first appearance.
func rowVerbs() []string {
	var verbs []string

	for _, row := range contractRows {
		if !slices.Contains(verbs, row.cmd) {
			verbs = append(verbs, row.cmd)
		}
	}

	return verbs
}

// schemaAnchor returns the GitHub anchor of the "## `krci <verb>" heading of
// doc: lower case, punctuation other than "-" and "_" dropped, spaces as "-".
func schemaAnchor(doc, verb string) (string, bool) {
	prefix := "## `krci " + verb

	for line := range strings.Lines(doc) {
		line = strings.TrimRight(line, "\n")

		rest, ok := strings.CutPrefix(line, prefix)
		if !ok || (rest != "`" && !strings.HasPrefix(rest, " ")) {
			continue
		}

		slug := strings.Map(func(r rune) rune {
			switch {
			case r == ' ':
				return '-'
			case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
				return unicode.ToLower(r)
			default:
				return -1
			}
		}, strings.TrimPrefix(line, "## "))

		return slug, true
	}

	return "", false
}

// stdoutShape classifies the stdout golden of row.
func stdoutShape(t *testing.T, row contractRow) string {
	t.Helper()

	raw := readGolden(t, row, "stdout")
	if raw == "" {
		return shapeEmpty
	}

	var doc any
	if !assert.NoError(t, json.Unmarshal([]byte(raw), &doc), "%s stdout is not JSON", row.id()) {
		return "text"
	}

	m, _ := doc.(map[string]any)
	if _, versioned := m["schemaVersion"]; !versioned {
		return shapeBare
	}

	if _, isErr := m["error"]; isErr {
		return shapeErrorEnvelope
	}

	return shapeEnvelope
}

// stderrCell renders the stderr golden of row as one table cell.
func stderrCell(t *testing.T, row contractRow) string {
	t.Helper()

	raw := readGolden(t, row, "stderr")
	if raw == "" {
		return shapeEmpty
	}

	return codeCell(t, strings.ReplaceAll(strings.TrimSuffix(raw, "\n"), "\n", `\n`))
}

// codeCell renders s as a code span inside a table cell. A span that holds a
// backtick takes a fence one backtick longer than the longest backtick run of
// s, padded by one space on each side (CommonMark strips the pads).
func codeCell(t *testing.T, s string) string {
	t.Helper()

	longest, run := 0, 0

	for _, r := range s {
		if r != '`' {
			run = 0

			continue
		}

		run++
		longest = max(longest, run)
	}

	fence, pad := "`", ""
	if longest > 0 {
		fence, pad = strings.Repeat("`", longest+1), " "
	}

	return fence + pad + strings.ReplaceAll(s, "|", `\|`) + pad + fence
}

// readGolden returns the golden of one stream of row: stdout or stderr.
func readGolden(t *testing.T, row contractRow, stream string) string {
	t.Helper()

	b, err := os.ReadFile(row.goldenPath(stream))
	require.NoError(t, err)

	return string(b)
}

func TestCodeCell_FenceIsLongerThanEachBacktickRun(t *testing.T) {
	for s, want := range map[string]string{
		"a | b":         "`a \\| b`",
		"`runs` is bad": "`` `runs` is bad ``",
		"x``y":          "``` x``y ```",
	} {
		assert.Equal(t, want, codeCell(t, s), s)
	}
}

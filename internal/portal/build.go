package portal

import (
	"context"
	"fmt"

	"github.com/KubeRocketCI/cli/internal/portal/restapi"
	"github.com/KubeRocketCI/cli/internal/ptr"
)

// BuildInput is the `project build` request: the portal resolves the build
// pipeline, params, labels and service account from the project and branch.
type BuildInput struct {
	Project string            // Project (Codebase) name
	Branch  string            // "" → the defaultBranch of the project read
	Params  map[string]string // non-managed parameter overrides (may be nil)
	DryRun  bool              // true → render manifest without create
}

// MaxBranchLength is the portal's bound on BuildInput.Branch.
const MaxBranchLength = 253

// BuildManagedParams are the PipelineRun params the portal derives from the
// project and its branch; `--param` may not override them. Mirrors
// `x-krci-managed-params` in the vendored OpenAPI document.
var BuildManagedParams = []string{
	"git-source-url",
	"git-source-revision",
	"targetBranch",
	"CODEBASE_NAME",
	"CODEBASEBRANCH_NAME",
	"gitfullrepositoryname",
	"changeNumber",
	"patchsetNumber",
}

// Stable machine-readable reasons the portal reports under `error.reason` for
// `POST /rest/v1/projects/{project}/branches/{branch}/builds`;
// trigger_template_not_found is shared with start.
const (
	reasonManagedParamOverride       = "managed_param_override"
	reasonProjectNotFound            = "project_not_found"
	reasonGitLabCINotSupported       = "gitlab_ci_not_supported"
	reasonBranchNotFound             = "branch_not_found"
	reasonBranchAmbiguous            = "branch_ambiguous"
	reasonBuildPipelineNotConfigured = "build_pipeline_not_configured"
	reasonGitServerNotFound          = "git_server_not_found"
	reasonBuildTemplateMisconfigured = "build_template_misconfigured"
	reasonBranchNotReady             = "branch_not_ready"
	reasonBuildInProgress            = "build_in_progress"
	reasonListTruncated              = "list_truncated"
)

const triggerTemplateFormat = "no usable build TriggerTemplate for project '%[1]s' (platform misconfiguration)"

// buildReasons renders format and hint with the args of buildReasonArgs:
// %[1]s = project, %[2]s = branch phrase, %[3]s = managed-param phrase.
var buildReasons = reasonTable{
	reasonManagedParamOverride: {
		sentinel: ErrManagedParam,
		format:   "%[3]s",
		hint:     "krci pipelinerun start sets any parameter.",
	},
	reasonProjectNotFound: {
		sentinel: ErrProjectNotFound,
		format:   "project '%[1]s' not found",
	},
	reasonGitLabCINotSupported: {
		sentinel: ErrGitLabCIUnsupported,
		format: "project '%[1]s' builds via GitLab CI; " +
			"'krci project build' does not support it yet, trigger it from the portal",
		hint: "Start the build from the Portal.",
	},
	reasonBranchNotFound: {
		sentinel: ErrBranchNotFound,
		format:   "%[2]s of project '%[1]s' not found",
	},
	reasonBranchAmbiguous: {
		sentinel: ErrPlatformReject,
		format:   "%[2]s of project '%[1]s' matches more than one CodebaseBranch",
	},
	reasonBuildPipelineNotConfigured: {
		sentinel: ErrPlatformReject,
		format:   "%[2]s of project '%[1]s' has no build pipeline configured",
	},
	reasonGitServerNotFound: {
		sentinel: ErrPlatformReject,
		format:   "project '%[1]s' references a git server that does not exist",
	},
	reasonTriggerTemplateNotFound: {
		sentinel: ErrTriggerTemplateNotFound,
		format:   triggerTemplateFormat,
	},
	reasonBuildTemplateMisconfigured: {
		sentinel: ErrPlatformReject,
		format:   triggerTemplateFormat,
	},
	reasonBranchNotReady: {
		sentinel: ErrBranchNotReady,
		format: "%[2]s of project '%[1]s' is not ready " +
			"(status must be 'created'); check: krci project get %[1]s",
		hint: "Check: krci project get %[1]s",
	},
	reasonBuildInProgress: {
		sentinel: ErrBuildInProgress,
		format: "a build is already running for %[2]s of project '%[1]s'; " +
			"check: krci pipelinerun list --project %[1]s --status running",
		hint: "Check: krci pipelinerun list --project %[1]s --status running",
	},
	reasonListTruncated: {
		sentinel: ErrUpstreamUnavailable,
		format: "portal could not safely evaluate the build state " +
			"for project '%[1]s' (resource list truncated); retry or contact an operator",
	},
}

// buildReasonArgs are the positional format args every buildReasons entry
// renders with.
func buildReasonArgs(in BuildInput) []any {
	return []any{in.Project, fmt.Sprintf("branch '%s'", in.Branch), managedParamPhrase(in.Params)}
}

const managedParamHint = "is set from the project and branch by 'project build'; " +
	"use 'krci pipelinerun start' for raw overrides"

// firstManagedParam returns the first BuildManagedParams entry present in params.
func firstManagedParam(params map[string]string) (string, bool) {
	for _, p := range BuildManagedParams {
		if _, ok := params[p]; ok {
			return p, true
		}
	}

	return "", false
}

// managedParamPhrase names the managed param the request carries. The
// generic form only fires when the server's managed set is wider than
// BuildManagedParams.
func managedParamPhrase(params map[string]string) string {
	if p, ok := firstManagedParam(params); ok {
		return fmt.Sprintf("parameter '%s' %s", p, managedParamHint)
	}

	return "a parameter " + managedParamHint
}

// ValidateBuildParams rejects overrides of the params the portal derives from
// the project and its branch, before any network call. The server enforces the
// same set and reports reason=managed_param_override.
func ValidateBuildParams(params map[string]string) error {
	if _, ok := firstManagedParam(params); !ok {
		return nil
	}

	return newRichErr(managedParamPhrase(params), ErrManagedParam)
}

// ProjectBuildService starts the build pipeline of a project branch, the way
// the portal's Build button does.
type ProjectBuildService struct {
	client    *restapi.ClientWithResponses
	namespace string
}

func NewProjectBuildService(client *restapi.ClientWithResponses, namespace string) *ProjectBuildService {
	return &ProjectBuildService{client: client, namespace: namespace}
}

// Build calls `POST /rest/v1/projects/{project}/branches/{branch}/builds`. An
// empty in.Branch is the defaultBranch of `GET /rest/v1/projects/{project}`,
// read first.
func (s *ProjectBuildService) Build(ctx context.Context, in BuildInput) (*RunResult, error) {
	if in.Branch == "" {
		branch, err := s.defaultBranch(ctx, in)
		if err != nil {
			return nil, err
		}

		in.Branch = branch
	}

	body := restapi.PipelineRunBuildJSONRequestBody{
		Namespace: optional(s.namespace),
	}

	if len(in.Params) > 0 {
		body.Params = ptr.To(in.Params)
	}

	if in.DryRun {
		body.DryRun = ptr.To(true)
	}

	resp, err := s.client.PipelineRunBuildWithResponse(ctx, in.Project, in.Branch, body)
	if err != nil {
		return nil, fmt.Errorf("calling project build: %w", err)
	}

	if err := checkBuildResponse(resp.StatusCode(), resp.Body, in); err != nil {
		return nil, err
	}

	return decodeRunBody(resp.Body, "project build")
}

// defaultBranch errors: a 404 with no reason is ErrProjectNotFound; a project
// with no default branch is ErrPlatformReject.
func (s *ProjectBuildService) defaultBranch(ctx context.Context, in BuildInput) (string, error) {
	project, err := NewProjectService(s.client, s.namespace).Get(ctx, in.Project)

	switch {
	case IsUntaggedNotFound(err):
		return "", buildReasons[reasonProjectNotFound].err(buildReasonArgs(in)...)
	case err != nil:
		return "", err
	case ptr.Deref(project.DefaultBranch, "") == "":
		return "", newRichErr(fmt.Sprintf("project '%s' has no default branch; pass --branch", in.Project),
			ErrPlatformReject)
	default:
		return *project.DefaultBranch, nil
	}
}

// checkBuildResponse maps a build response. A 404 without a reason tag (e.g.
// a plain-text 404 from a proxy) maps to ErrProjectNotFound.
func checkBuildResponse(statusCode int, body []byte, in BuildInput) error {
	return checkReasonedResponse(statusCode, body, buildReasons, buildReasons[reasonProjectNotFound],
		buildReasonArgs(in)...)
}

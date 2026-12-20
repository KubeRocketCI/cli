package portal

import (
	"context"
	"fmt"
	"net/http"

	"github.com/KubeRocketCI/cli/internal/portal/restapi"
)

func (s *BranchService) List(ctx context.Context, project string, q PageQuery) (*BranchPage, error) {
	resp, err := s.client.BranchListWithResponse(ctx, project, &restapi.BranchListParams{
		Namespace: s.namespaceParam(),
		Limit:     q.Limit,
		Cursor:    optional(q.Cursor),
	})
	if err != nil {
		return nil, withContext(err, "listing branches")
	}

	return decodeTagged[BranchPage](resp.StatusCode(), resp.Body, "branch list")
}

// Find matches the Git branch name exactly; it is not a pattern.
func (s *BranchService) Find(ctx context.Context, gitBranch string, q PageQuery) (*BranchFindPage, error) {
	resp, err := s.client.BranchFindWithResponse(ctx, &restapi.BranchFindParams{
		Name:      gitBranch,
		Namespace: s.namespaceParam(),
		Limit:     q.Limit,
		Cursor:    optional(q.Cursor),
	})
	if err != nil {
		return nil, withContext(err, "finding branches")
	}

	return decodeTagged[BranchFindPage](resp.StatusCode(), resp.Body, "branch find")
}

// Get reads a Branch by its Git branch name. The client percent-encodes the
// name in the path, a slash included.
func (s *BranchService) Get(ctx context.Context, project, branch string) (*Branch, error) {
	resp, err := s.client.BranchGetWithResponse(ctx, project, branch,
		&restapi.BranchGetParams{Namespace: s.namespaceParam()})
	if err != nil {
		return nil, withContext(err, "getting branch")
	}

	return decodeTagged[Branch](resp.StatusCode(), resp.Body, "branch")
}

// BranchCreateInput leaves out an empty optional field: the Portal takes its
// value from the Default Branch of the project.
type BranchCreateInput struct {
	Name           string // Git branch name
	FromCommit     string // Git branch name or full commit hash
	BuildPipeline  string
	ReviewPipeline string
}

const reasonBranchExists = "branch_exists"

// Format args: %[1]s project, %[2]s Git branch name, %[3]s and %[4]s the same
// as shell words.
var branchCreateReasons = reasonTable{
	reasonBranchExists: {
		sentinel: ErrBranchExists,
		format:   "branch '%[2]s' of project '%[1]s' already exists",
		hint:     "Check: krci branch get %[3]s %[4]s",
	},
	reasonProjectNotFound: {
		sentinel: ErrProjectNotFound,
		format:   "project '%[1]s' not found",
	},
}

// branchCreateTags are the x-krci-reasons of the error answers of the route in
// the contract copy.
var branchCreateTags = map[string]bool{
	"archive_not_configured":           true,
	"archive_unreachable":              true,
	"branch_ambiguous":                 true,
	"branch_exists":                    true,
	"branch_not_found":                 true,
	"branch_not_ready":                 true,
	"branch_stale":                     true,
	"build_in_progress":                true,
	"build_pipeline_not_configured":    true,
	"build_template_misconfigured":     true,
	"deploy_in_progress":               true,
	"deploy_template_misconfigured":    true,
	"deploy_template_not_found":        true,
	"deployment_not_found":             true,
	"environment_not_found":            true,
	"git_server_not_found":             true,
	"gitlab_ci_not_supported":          true,
	"invalid_input":                    true,
	"list_truncated":                   true,
	"malformed_trigger_template_label": true,
	"managed_param_override":           true,
	"param_not_declared":               true,
	"permission_denied":                true,
	"pipeline_not_found":               true,
	"pipelinerun_not_found":            true,
	"project_not_found":                true,
	"project_not_in_deployment":        true,
	"project_version_missing":          true,
	"rerun_superseded":                 true,
	"task_not_found":                   true,
	"trigger_template_not_found":       true,
	"unauthenticated":                  true,
	"version_not_found":                true,
}

// Create does not wait: the new Branch is not available at once.
func (s *BranchService) Create(ctx context.Context, project string, in BranchCreateInput) (*Branch, error) {
	resp, err := s.client.BranchCreateWithResponse(ctx, project, restapi.BranchCreateJSONRequestBody{
		Name:           in.Name,
		Namespace:      s.namespaceParam(),
		FromCommit:     optional(in.FromCommit),
		BuildPipeline:  optional(in.BuildPipeline),
		ReviewPipeline: optional(in.ReviewPipeline),
	})
	if err != nil {
		return nil, fmt.Errorf("creating branch: %w", err)
	}

	if code := resp.StatusCode(); code != http.StatusCreated && code >= 200 && code < 300 {
		return nil, fmt.Errorf("creating branch: %w: HTTP %d, not %d", ErrUnexpectedResponse, code, http.StatusCreated)
	}

	if err := checkBranchCreateResponse(resp.StatusCode(), resp.Body, project, in.Name); err != nil {
		return nil, answerError(err, resp.HTTPResponse.Header, resp.Body, branchCreateTags)
	}

	return decodeBody[Branch](resp.Body, "branch create")
}

func checkBranchCreateResponse(statusCode int, body []byte, project, name string) error {
	return checkReasonedResponse(statusCode, body, branchCreateReasons, branchCreateReasons[reasonProjectNotFound],
		branchCreateArgs(project, name)...)
}

func branchCreateArgs(project, name string) []any {
	return []any{project, name, shellArg(project), shellArg(name)}
}

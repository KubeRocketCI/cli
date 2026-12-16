package portal

import (
	"context"
	"fmt"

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
	Name           string // Git branch name; sent in the body, a slash included
	FromCommit     string // Git branch name or commit hash to start from
	BuildPipeline  string
	ReviewPipeline string
}

const reasonBranchExists = "branch_exists"

// branchCreateReasons renders with %[1]s = project, %[2]s = Git branch name.
var branchCreateReasons = reasonTable{
	reasonBranchExists: {
		sentinel: ErrBranchExists,
		format:   "branch '%[2]s' of project '%[1]s' already exists",
		hint:     "Check: krci branch get %[1]s %[2]s",
	},
	reasonProjectNotFound: {
		sentinel: ErrProjectNotFound,
		format:   "project '%[1]s' not found",
	},
}

// Create calls `POST /rest/v1/projects/{project}/branches` and returns the
// created Branch. The Branch is not available at once; the call does not
// wait. Errors: branchCreateReasons by reason tag; a 404 without a reason is
// ErrProjectNotFound; the rest per checkReasonedResponse.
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

	if err := checkBranchCreateResponse(resp.StatusCode(), resp.Body, project, in.Name); err != nil {
		return nil, err
	}

	return decodeBody[Branch](resp.Body, "branch create")
}

func checkBranchCreateResponse(statusCode int, body []byte, project, name string) error {
	return checkReasonedResponse(statusCode, body, branchCreateReasons, branchCreateReasons[reasonProjectNotFound],
		project, name)
}

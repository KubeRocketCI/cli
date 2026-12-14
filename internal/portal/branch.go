package portal

import (
	"context"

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

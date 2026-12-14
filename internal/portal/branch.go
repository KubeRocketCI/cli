package portal

import (
	"context"

	"github.com/KubeRocketCI/cli/internal/portal/restapi"
)

// BranchService reads the Branches of a Project; each method sends one API
// call. An empty namespace is not sent, and the Portal default applies.
type BranchService struct {
	client    *restapi.ClientWithResponses
	namespace string
}

func NewBranchService(client *restapi.ClientWithResponses, namespace string) *BranchService {
	return &BranchService{client: client, namespace: namespace}
}

// List reads one page. A nil limit and an empty cursor are not sent; limit is
// sent as is, and the API checks its range.
func (s *BranchService) List(ctx context.Context, project string, limit *int, cursor string) (*BranchPage, error) {
	resp, err := s.client.BranchListWithResponse(ctx, project, &restapi.BranchListParams{
		Namespace: optional(s.namespace), Limit: limit, Cursor: optional(cursor),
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
		&restapi.BranchGetParams{Namespace: optional(s.namespace)})
	if err != nil {
		return nil, withContext(err, "getting branch")
	}

	return decodeTagged[Branch](resp.StatusCode(), resp.Body, "branch")
}

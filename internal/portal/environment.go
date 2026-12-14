package portal

import (
	"context"

	"github.com/KubeRocketCI/cli/internal/portal/restapi"
)

// EnvironmentService: each method sends one call of an Environments route. An
// empty namespace is not sent, and the Portal default applies.
type EnvironmentService struct {
	client    *restapi.ClientWithResponses
	namespace string
}

func NewEnvironmentService(client *restapi.ClientWithResponses, namespace string) *EnvironmentService {
	return &EnvironmentService{client: client, namespace: namespace}
}

// EnvironmentQuery: a nil Limit and an empty Cursor are not sent. Limit is
// sent as is; the API checks its range.
type EnvironmentQuery struct {
	Limit  *int
	Cursor string
}

func (s *EnvironmentService) List(
	ctx context.Context, deployment string, q EnvironmentQuery,
) (*EnvironmentPage, error) {
	resp, err := s.client.EnvironmentListWithResponse(ctx, deployment, &restapi.EnvironmentListParams{
		Namespace: optional(s.namespace),
		Limit:     q.Limit,
		Cursor:    optional(q.Cursor),
	})
	if err != nil {
		return nil, withContext(err, "listing environments")
	}

	return decodeTagged[EnvironmentPage](resp.StatusCode(), resp.Body, "environment list")
}

func (s *EnvironmentService) Get(ctx context.Context, deployment, environment string) (*Environment, error) {
	resp, err := s.client.EnvironmentGetWithResponse(ctx, deployment, environment,
		&restapi.EnvironmentGetParams{Namespace: optional(s.namespace)})
	if err != nil {
		return nil, withContext(err, "getting environment")
	}

	return decodeTagged[Environment](resp.StatusCode(), resp.Body, "environment")
}

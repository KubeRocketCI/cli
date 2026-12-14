package portal

import (
	"context"

	"github.com/KubeRocketCI/cli/internal/portal/restapi"
)

func (s *EnvironmentService) Get(ctx context.Context, deployment, environment string) (*Environment, error) {
	resp, err := s.client.EnvironmentGetWithResponse(ctx, deployment, environment,
		&restapi.EnvironmentGetParams{Namespace: s.namespaceParam()})
	if err != nil {
		return nil, withContext(err, "getting environment")
	}

	return decodeTagged[Environment](resp.StatusCode(), resp.Body, "environment")
}

func (s *EnvironmentService) List(ctx context.Context, deployment string, q PageQuery) (*EnvironmentPage, error) {
	resp, err := s.client.EnvironmentListWithResponse(ctx, deployment, &restapi.EnvironmentListParams{
		Namespace: s.namespaceParam(),
		Limit:     q.Limit,
		Cursor:    optional(q.Cursor),
	})
	if err != nil {
		return nil, withContext(err, "listing environments")
	}

	return decodeTagged[EnvironmentPage](resp.StatusCode(), resp.Body, "environment list")
}

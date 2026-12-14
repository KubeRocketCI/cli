package portal

import (
	"context"

	"github.com/KubeRocketCI/cli/internal/portal/restapi"
)

func (s *DeploymentService) List(ctx context.Context, q PageQuery) (*DeploymentPage, error) {
	resp, err := s.client.DeploymentListWithResponse(ctx, &restapi.DeploymentListParams{
		Namespace: s.namespaceParam(),
		Limit:     q.Limit,
		Cursor:    optional(q.Cursor),
	})
	if err != nil {
		return nil, withContext(err, "listing deployments")
	}

	return decodeTagged[DeploymentPage](resp.StatusCode(), resp.Body, "deployment list")
}

func (s *DeploymentService) Get(ctx context.Context, name string) (*Deployment, error) {
	resp, err := s.client.DeploymentGetWithResponse(ctx, name,
		&restapi.DeploymentGetParams{Namespace: s.namespaceParam()})
	if err != nil {
		return nil, withContext(err, "getting deployment")
	}

	return decodeTagged[Deployment](resp.StatusCode(), resp.Body, "deployment")
}

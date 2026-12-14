package portal

import "github.com/KubeRocketCI/cli/internal/portal/restapi"

// PageQuery: the API checks the range of Limit.
type PageQuery struct {
	Limit  *int
	Cursor string
}

// readService reads one noun over its typed read routes, one API call for
// each method. An empty namespace is not sent, and the Portal default applies.
type readService struct {
	client    *restapi.ClientWithResponses
	namespace string
}

func (s readService) namespaceParam() *string { return optional(s.namespace) }

type (
	ProjectService     struct{ readService }
	BranchService      struct{ readService }
	DeploymentService  struct{ readService }
	EnvironmentService struct{ readService }
)

func NewProjectService(client *restapi.ClientWithResponses, namespace string) *ProjectService {
	return &ProjectService{readService{client: client, namespace: namespace}}
}

func NewBranchService(client *restapi.ClientWithResponses, namespace string) *BranchService {
	return &BranchService{readService{client: client, namespace: namespace}}
}

func NewDeploymentService(client *restapi.ClientWithResponses, namespace string) *DeploymentService {
	return &DeploymentService{readService{client: client, namespace: namespace}}
}

func NewEnvironmentService(client *restapi.ClientWithResponses, namespace string) *EnvironmentService {
	return &EnvironmentService{readService{client: client, namespace: namespace}}
}

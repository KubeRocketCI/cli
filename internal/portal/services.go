package portal

import (
	"cmp"
	"context"
	"fmt"

	"github.com/KubeRocketCI/cli/internal/portal/restapi"
)

// Target is the portal, cluster and namespace that services talk to.
type Target struct {
	PortalURL string
	Cluster   string

	// Namespace is the namespace that the user selects for the command; empty
	// selects none. A route with an optional namespace gets it as is: empty
	// sends no namespace, and the Portal default applies.
	Namespace string

	// ConfiguredNamespace is the namespace of the configuration: the Portal
	// default at login, or KRCI_NAMESPACE.
	ConfiguredNamespace string
}

// resourceNamespace is the namespace of the resource routes, which have no
// Portal default: Namespace, else ConfiguredNamespace.
func (t Target) resourceNamespace() string {
	return cmp.Or(t.Namespace, t.ConfiguredNamespace)
}

// Services builds the portal services of one Target over one client.
type Services struct {
	client *restapi.ClientWithResponses
	target Target
}

// NewServices returns the services of target over client. target is not
// validated.
func NewServices(client *restapi.ClientWithResponses, target Target) *Services {
	return &Services{client: client, target: target}
}

// VerifySession calls the authenticated /rest/v1/config endpoint, so the
// portal validates the client's bearer token. ErrUnauthorized means the portal
// rejected the token. A 200 is accepted only when its body is the cluster
// config (see readClusterConfig).
func (s *Services) VerifySession(ctx context.Context) error {
	resp, err := s.client.ConfigGet(ctx)
	if err != nil {
		return fmt.Errorf("requesting cluster config: %w", err)
	}

	cfg, err := readClusterConfig(resp)
	if err != nil {
		return err
	}

	return checkContractVersion(ContractVersion(), cfg.ContractVersion)
}

// Sonar returns the SonarQube service.
func (s *Services) Sonar() *SonarService {
	return NewSonarService(s.client)
}

// SCA returns the Dependency-Track service.
func (s *Services) SCA() *SCAService {
	return NewSCAService(s.client)
}

// Project returns the project service of Target.Namespace; empty sends no
// namespace.
func (s *Services) Project() *ProjectService {
	return NewProjectService(s.client, s.target.Namespace)
}

// ProjectVersions returns the project versions service of the target.
func (s *Services) ProjectVersions() *ProjectVersionsService {
	return NewProjectVersionsService(s.client, s.target.Cluster, s.target.resourceNamespace())
}

// DeploymentByProject returns the per-project deployments service of the target.
func (s *Services) DeploymentByProject() *DeploymentByProjectService {
	return NewDeploymentByProjectService(s.client, s.target.Cluster, s.target.resourceNamespace())
}

// Deployment returns the deployment service of Target.Namespace; empty sends
// no namespace.
func (s *Services) Deployment() *DeploymentService {
	return NewDeploymentService(s.client, s.target.Namespace)
}

// Env returns the service of `env projects`, `env pods` and `env events`: the
// resource routes, in the resource namespace. `env list` and `env get` use
// Environment.
func (s *Services) Env() *EnvService {
	return NewEnvService(s.client, s.target.Cluster, s.target.resourceNamespace())
}

// Environment returns the service of the Environments routes for
// Target.Namespace; empty sends no namespace.
func (s *Services) Environment() *EnvironmentService {
	return NewEnvironmentService(s.client, s.target.Namespace)
}

// PipelineRun returns the pipeline run service of Target.Namespace; empty
// sends no namespace.
func (s *Services) PipelineRun() *PipelineRunService {
	return NewPipelineRunService(s.client, s.target.Namespace)
}

// PipelineRunStart returns the pipeline run start service of the target.
func (s *Services) PipelineRunStart() *PipelineRunStartService {
	return NewPipelineRunStartService(s.client, s.target.Namespace)
}

// Branch returns the branch service of Target.Namespace; empty sends no
// namespace.
func (s *Services) Branch() *BranchService {
	return NewBranchService(s.client, s.target.Namespace)
}

// ProjectBuild returns the project build service of the target.
func (s *Services) ProjectBuild() *ProjectBuildService {
	return NewProjectBuildService(s.client, s.target.Namespace)
}

package portal

import (
	"context"
	"fmt"

	"github.com/KubeRocketCI/cli/internal/portal/restapi"
	"github.com/KubeRocketCI/cli/internal/ptr"
)

// A nil CustomValues keeps the customValues of the Project in the Environment.
type DeployVersion struct {
	Project      string
	Version      string
	CustomValues *bool
}

type DeployInput struct {
	Deployment  string
	Environment string
	Versions    []DeployVersion
	DryRun      bool
}

// Bounds of the deploy request in the contract.
const (
	MaxDeployVersions = 500
	MaxVersionLength  = 128
)

const (
	reasonDeploymentNotFound          = "deployment_not_found"
	reasonEnvironmentNotFound         = "environment_not_found"
	reasonVersionNotFound             = "version_not_found"
	reasonDeployTemplateNotFound      = "deploy_template_not_found"
	reasonDeployTemplateMisconfigured = "deploy_template_misconfigured"
	reasonProjectVersionMissing       = "project_version_missing"
	reasonProjectNotInDeployment      = "project_not_in_deployment"
	reasonInvalidInput                = "invalid_input"
)

const deployTemplateFormat = "no usable deploy TriggerTemplate for environment '%[2]s' of deployment '%[1]s' " +
	"(platform misconfiguration)"

// Format args: %[1]s deployment, %[2]s environment.
var deployReasons = reasonTable{
	reasonPermissionDenied: {
		sentinel: ErrPermissionDenied,
		format:   "permission denied to deploy to environment '%[2]s' of deployment '%[1]s'",
	},
	reasonDeploymentNotFound: {
		sentinel: ErrDeploymentNotFound,
		format:   "deployment '%[1]s' not found",
	},
	reasonEnvironmentNotFound: {
		sentinel: ErrEnvNotFound,
		format:   "environment '%[2]s' not found in deployment '%[1]s'",
	},
	reasonVersionNotFound: {
		sentinel: ErrVersionNotFound,
		format: "a Version of the request does not exist for its Project in environment '%[2]s' " +
			"of deployment '%[1]s'",
	},
	reasonDeployInProgress: {
		sentinel: ErrPlatformReject,
		format:   "a deploy run or a clean run of environment '%[2]s' of deployment '%[1]s' is in progress",
	},
	reasonDeployTemplateNotFound: {
		sentinel: ErrPlatformReject,
		format:   deployTemplateFormat,
	},
	reasonDeployTemplateMisconfigured: {
		sentinel: ErrPlatformReject,
		format:   deployTemplateFormat,
	},
	reasonProjectVersionMissing: {
		sentinel: ErrPlatformReject,
		format:   "the request has no Version for a Project of deployment '%[1]s'; give one --version for each Project",
	},
	reasonProjectNotInDeployment: {
		sentinel: ErrPlatformReject,
		format: "the request names a Project that deployment '%[1]s' does not deploy; " +
			"give one --version for each Project of the deployment only",
	},
	reasonInvalidInput: {
		sentinel: ErrPlatformReject,
		format:   "the deploy request for environment '%[2]s' of deployment '%[1]s' is not valid",
	},
}

// deployItem is identical to the item type of the generated request body.
type deployItem = struct {
	CustomValues *bool  `json:"customValues,omitempty"`
	Project      string `json:"project"`
	Version      string `json:"version"`
}

type EnvDeployService struct {
	client    *restapi.ClientWithResponses
	namespace string
}

func NewEnvDeployService(client *restapi.ClientWithResponses, namespace string) *EnvDeployService {
	return &EnvDeployService{client: client, namespace: namespace}
}

func (s *EnvDeployService) Deploy(ctx context.Context, in DeployInput) (*RunResult, error) {
	items := make([]deployItem, 0, len(in.Versions))

	for _, v := range in.Versions {
		items = append(items, deployItem{CustomValues: v.CustomValues, Project: v.Project, Version: v.Version})
	}

	body := restapi.PipelineRunDeployJSONRequestBody{
		Namespace: optional(s.namespace),
		Versions:  items,
	}

	if in.DryRun {
		body.DryRun = ptr.To(true)
	}

	resp, err := s.client.PipelineRunDeployWithResponse(ctx, in.Deployment, in.Environment, body)
	if err != nil {
		return nil, fmt.Errorf("calling env deploy: %w", err)
	}

	if err := checkDeployResponse(resp.StatusCode(), resp.Body, in.Deployment, in.Environment); err != nil {
		return nil, err
	}

	return decodeRunBody(resp.Body, "env deploy")
}

// A 404 without a reason tag, e.g. a plain-text 404 from a proxy, is ErrEnvNotFound.
func checkDeployResponse(statusCode int, body []byte, deployment, environment string) error {
	return checkReasonedResponse(statusCode, body, deployReasons, deployReasons[reasonEnvironmentNotFound],
		deployment, environment)
}

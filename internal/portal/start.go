package portal

import (
	"context"
	"fmt"

	"github.com/KubeRocketCI/cli/internal/portal/restapi"
	"github.com/KubeRocketCI/cli/internal/ptr"
)

type StartInput struct {
	Pipeline string            // Kubernetes name of the Tekton Pipeline
	Params   map[string]string // user-supplied parameter overrides (may be nil)
	Labels   map[string]string // labels to attach to metadata.labels (may be nil)
	DryRun   bool              // true → render manifest without create
}

// Stable machine-readable reasons the portal reports under `error.reason` for
// `POST /rest/v1/pipelineruns/start`. Map on the reason: `error.message` can be
// the HTTP status phrase. trigger_template_not_found is shared with build.
const (
	reasonPipelineNotFound        = "pipeline_not_found"
	reasonTriggerTemplateNotFound = "trigger_template_not_found"
	reasonMalformedTTLabel        = "malformed_trigger_template_label"
)

// startReasons renders with %[1]s = pipeline name.
var startReasons = reasonTable{
	reasonPipelineNotFound: {
		sentinel: ErrPipelineNotFound,
		format:   "pipeline '%[1]s' not found",
	},
	reasonTriggerTemplateNotFound: {
		sentinel: ErrTriggerTemplateNotFound,
		format:   "pipeline '%[1]s' references a TriggerTemplate that does not exist",
	},
	reasonMalformedTTLabel: {
		sentinel: ErrPlatformReject,
		format:   "pipeline '%[1]s' has malformed TriggerTemplate label",
	},
}

// PipelineRunStartService: an empty namespace is not sent, and the Portal
// default applies.
type PipelineRunStartService struct {
	client    *restapi.ClientWithResponses
	namespace string
}

func NewPipelineRunStartService(client *restapi.ClientWithResponses, namespace string) *PipelineRunStartService {
	return &PipelineRunStartService{client: client, namespace: namespace}
}

// Start calls `POST /rest/v1/pipelineruns/start`. Errors: startReasons by
// reason tag; a 404 without a reason is ErrPipelineNotFound; the rest per
// checkReasonedResponse.
func (s *PipelineRunStartService) Start(ctx context.Context, in StartInput) (*RunResult, error) {
	body := restapi.PipelineRunStartJSONRequestBody{
		Namespace: optional(s.namespace),
		Pipeline:  in.Pipeline,
	}

	if len(in.Params) > 0 {
		body.Params = ptr.To(in.Params)
	}

	if len(in.Labels) > 0 {
		body.Labels = ptr.To(in.Labels)
	}

	if in.DryRun {
		body.DryRun = ptr.To(true)
	}

	resp, err := s.client.PipelineRunStartWithResponse(ctx, body)
	if err != nil {
		return nil, fmt.Errorf("calling pipelinerun start: %w", err)
	}

	if err := checkStartResponse(resp.StatusCode(), resp.Body, in.Pipeline); err != nil {
		return nil, err
	}

	return decodeRunBody(resp.Body, "pipelinerun start")
}

// checkStartResponse maps a start response. A 404 without a reason tag (e.g.
// a plain-text 404 from a proxy) maps to ErrPipelineNotFound.
func checkStartResponse(statusCode int, body []byte, pipeline string) error {
	return checkReasonedResponse(statusCode, body, startReasons, startReasons[reasonPipelineNotFound], pipeline)
}

package portal

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/KubeRocketCI/cli/internal/portal/restapi"
	"github.com/KubeRocketCI/cli/internal/ptr"
)

// PipelineRunService: each method except Wait sends one API call.
type PipelineRunService struct {
	client    *restapi.ClientWithResponses
	namespace string
}

func NewPipelineRunService(client *restapi.ClientWithResponses, namespace string) *PipelineRunService {
	return &PipelineRunService{client: client, namespace: namespace}
}

// PipelineRunQuery: an empty field is not sent. Status is a contract status value.
type PipelineRunQuery struct {
	Project      string
	ChangeNumber string
	Author       string
	Branch       string
	SourceBranch string
	Type         string
	Status       string
	Deployment   string
	Environment  string
	Limit        int
	Cursor       string
}

func (s *PipelineRunService) List(ctx context.Context, q PipelineRunQuery) (*PipelineRunPage, error) {
	params := &restapi.PipelineRunListParams{
		Namespace:    &s.namespace,
		Project:      optional(q.Project),
		ChangeNumber: optional(q.ChangeNumber),
		Author:       optional(q.Author),
		Branch:       optional(q.Branch),
		SourceBranch: optional(q.SourceBranch),
		Type:         optional(q.Type),
		Deployment:   optional(q.Deployment),
		Environment:  optional(q.Environment),
		Cursor:       optional(q.Cursor),
	}

	if q.Status != "" {
		params.Status = ptr.To(restapi.PipelineRunListParamsStatus(q.Status))
	}

	if q.Limit != 0 {
		params.Limit = &q.Limit
	}

	resp, err := s.client.PipelineRunListWithResponse(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("listing pipeline runs: %w", err)
	}

	return decodeTagged[PipelineRunPage](resp.StatusCode(), resp.Body, "pipeline run list")
}

func (s *PipelineRunService) Get(ctx context.Context, name string) (*PipelineRunDetail, error) {
	resp, err := s.client.PipelineRunGetWithResponse(ctx, name,
		&restapi.PipelineRunGetParams{Namespace: &s.namespace})
	if err != nil {
		return nil, fmt.Errorf("getting pipeline run: %w", err)
	}

	return decodeTagged[PipelineRunDetail](resp.StatusCode(), resp.Body, "pipeline run")
}

// Wait polls until an end status as InProgress defines it; an unknown status
// ends the wait.
func (s *PipelineRunService) Wait(
	ctx context.Context, name string, interval time.Duration,
) (*PipelineRunDetail, error) {
	for {
		run, err := s.Get(ctx, name)
		if err != nil {
			return nil, err
		}

		if !InProgress(run.Status) {
			return run, nil
		}

		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("waiting for pipeline run %q: %w", name, ctx.Err())
		case <-time.After(interval):
		}
	}
}

// LogsQuery: an empty Step, a zero Lines and an empty Contains are not sent.
type LogsQuery struct {
	Task     string
	Step     string
	Lines    int
	Contains string
}

func (s *PipelineRunService) Logs(ctx context.Context, name string, q LogsQuery) (*PipelineRunLogs, error) {
	params := &restapi.PipelineRunLogsParams{
		Namespace: &s.namespace,
		Task:      q.Task,
		Step:      optional(q.Step),
		Contains:  optional(q.Contains),
	}

	if q.Lines != 0 {
		params.Lines = &q.Lines
	}

	resp, err := s.client.PipelineRunLogsWithResponse(ctx, name, params)
	if err != nil {
		return nil, fmt.Errorf("getting pipeline run logs: %w", err)
	}

	return decodeTagged[PipelineRunLogs](resp.StatusCode(), resp.Body, "pipeline run logs")
}

func decodeTagged[T any](statusCode int, body []byte, what string) (*T, error) {
	if err := checkTaggedResponse(statusCode, body); err != nil {
		return nil, err
	}

	var v T
	if err := json.Unmarshal(body, &v); err != nil {
		return nil, fmt.Errorf("decoding %s response: %w", what, err)
	}

	return &v, nil
}

// checkTaggedResponse: 401 is always ErrUnauthorized, whose message names the
// CLI remedy 'krci auth login' instead of the API remedy.
func checkTaggedResponse(statusCode int, body []byte) error {
	if statusCode == http.StatusOK || statusCode == http.StatusUnauthorized {
		return checkResponse(statusCode, body)
	}

	reason, message := parseErrorEnvelope(body)
	if reason == "" || message == "" {
		return checkResponse(statusCode, body)
	}

	return newRichErr(message, statusSentinel(statusCode))
}

func statusSentinel(statusCode int) error {
	switch statusCode {
	case http.StatusForbidden:
		return ErrPermissionDenied
	case http.StatusNotFound:
		return ErrNotFound
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return ErrUpstreamUnavailable
	default:
		return ErrPlatformReject
	}
}

func optional(s string) *string {
	if s == "" {
		return nil
	}

	return &s
}

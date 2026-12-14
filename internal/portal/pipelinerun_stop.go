package portal

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/KubeRocketCI/cli/internal/portal/restapi"
)

// Result values of a run in the stop answer.
const (
	StopResultStopping = "stopping"
	StopResultSkipped  = "skipped"
	StopResultFailed   = "failed"
)

type PipelineRunStop struct {
	Results []PipelineRunStopResult `json:"results"`
	Summary PipelineRunStopSummary  `json:"summary"`

	raw json.RawMessage
}

type PipelineRunStopResult struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Result    string `json:"result"`
	Reason    string `json:"reason,omitempty"`
}

type PipelineRunStopSummary struct {
	Stopping int `json:"stopping"`
	Skipped  int `json:"skipped"`
	Failed   int `json:"failed"`
}

func (s *PipelineRunStop) UnmarshalJSON(b []byte) error {
	type fields PipelineRunStop

	var f fields
	if err := json.Unmarshal(b, &f); err != nil {
		return err
	}

	*s = PipelineRunStop(f)
	s.raw = slices.Clone(b)

	return nil
}

func (s PipelineRunStop) MarshalJSON() ([]byte, error) {
	if s.raw == nil {
		return nil, fmt.Errorf("pipeline run stop: no API response to encode")
	}

	return s.raw, nil
}

// Stop stops names in the service namespace with one call. The API takes 1 to
// 100 names.
func (s *PipelineRunService) Stop(ctx context.Context, names []string) (*PipelineRunStop, error) {
	var body restapi.PipelineRunStopJSONRequestBody

	body.Runs = make([]struct {
		Name      string  `json:"name"`
		Namespace *string `json:"namespace,omitempty"`
	}, len(names))

	for i, name := range names {
		body.Runs[i].Name = name
		body.Runs[i].Namespace = optional(s.namespace)
	}

	resp, err := s.client.PipelineRunStopWithResponse(ctx, body)
	if err != nil {
		return nil, withContext(err, "stopping pipeline runs")
	}

	return decodeTagged[PipelineRunStop](resp.StatusCode(), resp.Body, "pipeline run stop")
}

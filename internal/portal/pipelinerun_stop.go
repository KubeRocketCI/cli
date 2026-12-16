package portal

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/KubeRocketCI/cli/internal/portal/restapi"
)

// Result values of a run in the stop answer.
const (
	StopResultStopping = "stopping"
	StopResultSkipped  = "skipped"
	StopResultFailed   = "failed"
)

// StopReasonError is the reason of a failed result; krci also gives it to a
// run whose call got an error answer.
const StopReasonError = "error"

// MaxStopRuns is the most run names one stop takes.
const MaxStopRuns = 100

// PipelineRunStop is the answer of one stop: the API answer of each run and
// the counts of the results.
type PipelineRunStop struct {
	Results []PipelineRunStopResult `json:"results"`
	Summary PipelineRunStopSummary  `json:"summary"`
}

type PipelineRunStopResult struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Result    string `json:"result"`
	Reason    string `json:"reason,omitempty"`

	raw json.RawMessage
}

type PipelineRunStopSummary struct {
	Stopping int `json:"stopping"`
	Skipped  int `json:"skipped"`
	Failed   int `json:"failed"`
}

func (r *PipelineRunStopResult) UnmarshalJSON(b []byte) error {
	type fields PipelineRunStopResult

	return decodeAnswer(b, (*fields)(r), &r.raw)
}

func (r PipelineRunStopResult) MarshalJSON() ([]byte, error) {
	type fields PipelineRunStopResult

	return encodeAnswer(r.raw, fields(r))
}

// Stop sends `PATCH /rest/v1/pipelineruns/{name}` with state stopped, one call
// per unique name, in order. ErrUnauthorized and a done ctx end the loop and
// are returned. Any other error is the `failed` result of that run, reason
// `error`.
func (s *PipelineRunService) Stop(ctx context.Context, names []string) (*PipelineRunStop, error) {
	names = uniqueNames(names)
	answer := &PipelineRunStop{Results: make([]PipelineRunStopResult, 0, len(names))}

	for _, name := range names {
		r, err := s.stopRun(ctx, name)

		switch {
		case errors.Is(err, ErrUnauthorized):
			return nil, err
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case err != nil:
			r = &PipelineRunStopResult{Namespace: s.namespace, Name: name, Result: StopResultFailed, Reason: StopReasonError}
		}

		answer.Results = append(answer.Results, *r)
	}

	for _, r := range answer.Results {
		switch r.Result {
		case StopResultStopping:
			answer.Summary.Stopping++
		case StopResultSkipped:
			answer.Summary.Skipped++
		case StopResultFailed:
			answer.Summary.Failed++
		}
	}

	return answer, nil
}

func (s *PipelineRunService) stopRun(ctx context.Context, name string) (*PipelineRunStopResult, error) {
	resp, err := s.client.PipelineRunUpdateWithResponse(ctx, name, restapi.PipelineRunUpdateJSONRequestBody{
		Namespace: optional(s.namespace),
		State:     restapi.Stopped,
	})
	if err != nil {
		return nil, withContext(err, "stopping pipeline run %q", name)
	}

	return decodeTagged[PipelineRunStopResult](resp.StatusCode(), resp.Body, "pipeline run stop")
}

func uniqueNames(names []string) []string {
	seen := make(map[string]bool, len(names))
	out := make([]string, 0, len(names))

	for _, name := range names {
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}

	return out
}

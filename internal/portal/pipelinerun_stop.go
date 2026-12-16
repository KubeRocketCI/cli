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
// per unique name, in order. A call with no HTTP answer (a connection error, a
// timeout, a done ctx), ErrUnauthorized and ErrPortalUnsupported end the loop
// and are returned. Any other error is the `failed` result of that run, reason
// `error`.
func (s *PipelineRunService) Stop(ctx context.Context, names []string) (*PipelineRunStop, error) {
	names = uniqueNames(names)
	answer := &PipelineRunStop{Results: make([]PipelineRunStopResult, 0, len(names))}

	for _, name := range names {
		r, err := s.stopRun(ctx, name)

		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}

			var noAnswer *noAnswerError

			switch {
			case errors.As(err, &noAnswer):
				return nil, noAnswer.err
			case errors.Is(err, ErrUnauthorized), errors.Is(err, ErrPortalUnsupported):
				return nil, err
			}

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
		err = withContext(err, "stopping pipeline run %q", name)

		for _, answered := range []error{ErrUnexpectedResponse, ErrResponseTooLarge, ErrRedirectRefused} {
			if errors.Is(err, answered) {
				return nil, err
			}
		}

		return nil, &noAnswerError{err: err}
	}

	return decodeTagged[PipelineRunStopResult](resp.StatusCode(), resp.Body, "pipeline run stop")
}

// noAnswerError marks a call that got no HTTP answer. A web page, an answer
// over the size cap and a refused redirect are answers.
type noAnswerError struct{ err error }

func (e *noAnswerError) Error() string { return e.err.Error() }

func (e *noAnswerError) Unwrap() error { return e.err }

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

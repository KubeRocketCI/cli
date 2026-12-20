package portal

import (
	"encoding/json"
	"errors"
	"fmt"
)

// RunResult is the answer of a call that creates a run. It has exactly one field set.
type RunResult struct {
	PipelineRun    *PipelineRun
	DryRunManifest map[string]any
}

// Discriminator values of the oneOf answer of a call that creates a run.
const (
	runKindCreated = "created"
	runKindDryRun  = "dryRun"
)

// decodeRunBody exists because the generated client has no accessor for a
// oneOf body. call names the command in an error.
func decodeRunBody(body []byte, call string) (*RunResult, error) {
	var env struct {
		Kind        string         `json:"kind"`
		PipelineRun *PipelineRun   `json:"pipelineRun"`
		Manifest    map[string]any `json:"manifest"`
	}

	if err := json.Unmarshal(body, &env); err != nil {
		return nil, fmt.Errorf("decoding %s response: %w", call, err)
	}

	switch {
	case env.Kind == runKindCreated && env.PipelineRun != nil:
		return &RunResult{PipelineRun: env.PipelineRun}, nil
	case env.Kind == runKindDryRun && len(env.Manifest) > 0:
		return &RunResult{DryRunManifest: env.Manifest}, nil
	case env.Kind == runKindDryRun:
		return nil, errors.New("portal returned empty dry-run manifest")
	default:
		return nil, fmt.Errorf("unexpected %s response: kind %q", call, env.Kind)
	}
}

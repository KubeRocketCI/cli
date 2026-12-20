package portal

import (
	"context"
	"fmt"
	"maps"

	"github.com/KubeRocketCI/cli/internal/portal/restapi"
	"github.com/KubeRocketCI/cli/internal/ptr"
)

// A param that Params does not name keeps the value of the Source run.
type RerunInput struct {
	Name   string
	Params map[string]string
	DryRun bool
}

const (
	reasonParamNotDeclared   = "param_not_declared"
	reasonPipelineRunMissing = "pipelinerun_not_found"
	reasonDeployInProgress   = "deploy_in_progress"
	reasonRerunSuperseded    = "rerun_superseded"
	reasonBranchStale        = "branch_stale"
	reasonPermissionDenied   = "permission_denied"
)

// %[1]s is the Source run name. A format applies only to an answer that has the
// status phrase and no message.
var rerunReasons = reasonTable{
	reasonManagedParamOverride: {
		sentinel: ErrManagedParam,
		format:   "a parameter of the request is managed by the Portal for pipeline run '%[1]s'; " + startSetsAnyParamHint,
		hint:     startSetsAnyParamHint,
	},
	reasonParamNotDeclared: {
		sentinel: ErrPlatformReject,
		format: "a parameter of the request is not declared as a text parameter " +
			"by the Pipeline of pipeline run '%[1]s'",
	},
	reasonPipelineRunMissing: {
		sentinel: ErrPipelineRunNotFound,
		format:   "pipeline run '%[1]s' not found",
	},
	reasonPipelineNotFound: {
		sentinel: ErrPipelineNotFound,
		format:   "pipeline run '%[1]s' references a pipeline that does not exist",
	},
	reasonBranchNotFound: {
		sentinel: ErrBranchNotFound,
		format:   "the branch of pipeline run '%[1]s' not found",
	},
	reasonProjectNotFound: {
		sentinel: ErrProjectNotFound,
		format:   "the project of pipeline run '%[1]s' not found",
	},
	reasonBuildInProgress: {
		sentinel: ErrPlatformReject,
		format:   "a build is already running for the branch of pipeline run '%[1]s'",
	},
	reasonDeployInProgress: {
		sentinel: ErrPlatformReject,
		format:   "a deploy run or a clean run of the environment of pipeline run '%[1]s' is in progress",
	},
	reasonRerunSuperseded: {
		sentinel: ErrPlatformReject,
		format:   "a newer run of the branch or environment of pipeline run '%[1]s' exists",
	},
	reasonBranchNotReady: {
		sentinel: ErrPlatformReject,
		format:   "the branch of pipeline run '%[1]s' is not ready (status must be 'created')",
	},
	reasonBranchStale: {
		sentinel: ErrPlatformReject,
		format:   "the branch of pipeline run '%[1]s' is stale",
	},
	reasonPermissionDenied: {
		sentinel: ErrPermissionDenied,
		format:   "permission denied to rerun pipeline run '%[1]s'",
	},
}

const (
	buildSupersededHint = "Start a new Build run with krci project build."
	runTypeBuild        = "build"
)

// The error answer names no run type; the Source run gives it.
var rerunSupersededOfBuildRun = func() reasonError {
	r := rerunReasons[reasonRerunSuperseded]
	r.format += ". " + buildSupersededHint
	r.hint = buildSupersededHint

	return r
}()

type PipelineRunRerunService struct {
	client    *restapi.ClientWithResponses
	namespace string
	runs      *PipelineRunService
}

func NewPipelineRunRerunService(client *restapi.ClientWithResponses, namespace string) *PipelineRunRerunService {
	return &PipelineRunRerunService{
		client: client, namespace: namespace, runs: NewPipelineRunService(client, namespace),
	}
}

// After a rerun_superseded answer it reads the Source run for its type; a failed
// read keeps the Portal message.
func (s *PipelineRunRerunService) Rerun(ctx context.Context, in RerunInput) (*RunResult, error) {
	body := restapi.PipelineRunRerunJSONRequestBody{Namespace: optional(s.namespace)}

	if len(in.Params) > 0 {
		body.Params = ptr.To(in.Params)
	}

	if in.DryRun {
		body.DryRun = ptr.To(true)
	}

	resp, err := s.client.PipelineRunRerunWithResponse(ctx, in.Name, body)
	if err != nil {
		return nil, fmt.Errorf("calling pipelinerun rerun: %w", err)
	}

	buildRun := false
	if reason, _ := parseErrorEnvelope(resp.Body); reason == reasonRerunSuperseded {
		buildRun = s.isBuildRun(ctx, in.Name)
	}

	if err := checkRerunResponse(resp.StatusCode(), resp.Body, in.Name, buildRun); err != nil {
		return nil, err
	}

	return decodeRunBody(resp.Body, "pipelinerun rerun")
}

func (s *PipelineRunRerunService) isBuildRun(ctx context.Context, name string) bool {
	run, err := s.runs.Get(ctx, name)

	return err == nil && ptr.Deref(run.Type, "") == runTypeBuild
}

// buildRun is known only for a rerun_superseded answer. A 404 without a reason
// tag, as from a proxy, is ErrPipelineRunNotFound.
func checkRerunResponse(statusCode int, body []byte, name string, buildRun bool) error {
	reasons := rerunReasons

	if buildRun {
		reasons = maps.Clone(rerunReasons)
		reasons[reasonRerunSuperseded] = rerunSupersededOfBuildRun
	}

	return checkReasonedResponse(statusCode, body, reasons, reasons[reasonPipelineRunMissing], name)
}

package portal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

const (
	buildProject = "my-app"
	buildBranch  = "feat/x"
)

func newBuildService(t *testing.T, handler http.HandlerFunc) (*ProjectBuildService, func()) {
	t.Helper()

	client, closer := newTestClient(t, handler)

	return NewProjectBuildService(client, "edp"), closer
}

func errorBody(code, reason string) string {
	return fmt.Sprintf(`{"error":{"code":%q,"reason":%q,"message":%q}}`, code, reason, http.StatusText(statusForCode(code)))
}

func statusForCode(code string) int {
	switch code {
	case "BAD_REQUEST":
		return http.StatusBadRequest
	case "NOT_FOUND":
		return http.StatusNotFound
	case "CONFLICT":
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

func TestCheckBuildResponse_Reasons(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		status   int
		body     string
		in       BuildInput
		sentinel error
		wantMsg  string
	}{
		{
			name:     "managed param override names the offending param",
			status:   http.StatusBadRequest,
			body:     errorBody("BAD_REQUEST", "managed_param_override"),
			in:       BuildInput{Project: buildProject, Params: map[string]string{"git-source-url": "x"}},
			sentinel: ErrManagedParam,
			wantMsg:  "parameter 'git-source-url' is set from the project and branch by 'project build'; use 'krci pipelinerun start' for raw overrides",
		},
		{
			name:     "managed param override falls back when the server set is wider",
			status:   http.StatusBadRequest,
			body:     errorBody("BAD_REQUEST", "managed_param_override"),
			in:       BuildInput{Project: buildProject, Params: map[string]string{"SOME_NEW_PARAM": "x"}},
			sentinel: ErrManagedParam,
			wantMsg:  "a parameter is set from the project and branch by 'project build'; use 'krci pipelinerun start' for raw overrides",
		},
		{
			name:     "project not found",
			status:   http.StatusNotFound,
			body:     errorBody("NOT_FOUND", "project_not_found"),
			in:       BuildInput{Project: buildProject},
			sentinel: ErrProjectNotFound,
			wantMsg:  "project 'my-app' not found",
		},
		{
			name:     "gitlab ci not supported",
			status:   http.StatusBadRequest,
			body:     errorBody("BAD_REQUEST", "gitlab_ci_not_supported"),
			in:       BuildInput{Project: buildProject},
			sentinel: ErrGitLabCIUnsupported,
			wantMsg:  "project 'my-app' builds via GitLab CI; 'krci project build' does not support it yet, trigger it from the portal",
		},
		{
			name:     "branch not specified",
			status:   http.StatusBadRequest,
			body:     errorBody("BAD_REQUEST", "branch_not_specified"),
			in:       BuildInput{Project: buildProject},
			sentinel: ErrPlatformReject,
			wantMsg:  "project 'my-app' has no default branch; pass --branch",
		},
		{
			name:     "branch not found with --branch",
			status:   http.StatusNotFound,
			body:     errorBody("NOT_FOUND", "branch_not_found"),
			in:       BuildInput{Project: buildProject, Branch: buildBranch},
			sentinel: ErrBranchNotFound,
			wantMsg:  "branch 'feat/x' of project 'my-app' not found",
		},
		{
			name:     "branch not found without --branch",
			status:   http.StatusNotFound,
			body:     errorBody("NOT_FOUND", "branch_not_found"),
			in:       BuildInput{Project: buildProject},
			sentinel: ErrBranchNotFound,
			wantMsg:  "the default branch of project 'my-app' not found",
		},
		{
			name:     "branch ambiguous with --branch",
			status:   http.StatusConflict,
			body:     errorBody("CONFLICT", "branch_ambiguous"),
			in:       BuildInput{Project: buildProject, Branch: buildBranch},
			sentinel: ErrPlatformReject,
			wantMsg:  "branch 'feat/x' of project 'my-app' matches more than one CodebaseBranch",
		},
		{
			name:     "branch ambiguous without --branch",
			status:   http.StatusConflict,
			body:     errorBody("CONFLICT", "branch_ambiguous"),
			in:       BuildInput{Project: buildProject},
			sentinel: ErrPlatformReject,
			wantMsg:  "the default branch of project 'my-app' matches more than one CodebaseBranch",
		},
		{
			name:     "build pipeline not configured with --branch",
			status:   http.StatusBadRequest,
			body:     errorBody("BAD_REQUEST", "build_pipeline_not_configured"),
			in:       BuildInput{Project: buildProject, Branch: buildBranch},
			sentinel: ErrPlatformReject,
			wantMsg:  "branch 'feat/x' of project 'my-app' has no build pipeline configured",
		},
		{
			name:     "build pipeline not configured without --branch",
			status:   http.StatusBadRequest,
			body:     errorBody("BAD_REQUEST", "build_pipeline_not_configured"),
			in:       BuildInput{Project: buildProject},
			sentinel: ErrPlatformReject,
			wantMsg:  "the default branch of project 'my-app' has no build pipeline configured",
		},
		{
			name:     "git server not found",
			status:   http.StatusNotFound,
			body:     errorBody("NOT_FOUND", "git_server_not_found"),
			in:       BuildInput{Project: buildProject, Branch: buildBranch},
			sentinel: ErrPlatformReject,
			wantMsg:  "project 'my-app' references a git server that does not exist",
		},
		{
			name:     "trigger template not found",
			status:   http.StatusNotFound,
			body:     errorBody("NOT_FOUND", "trigger_template_not_found"),
			in:       BuildInput{Project: buildProject},
			sentinel: ErrTriggerTemplateNotFound,
			wantMsg:  "no usable build TriggerTemplate for project 'my-app' (platform misconfiguration)",
		},
		{
			name:     "build template misconfigured",
			status:   http.StatusBadRequest,
			body:     errorBody("BAD_REQUEST", "build_template_misconfigured"),
			in:       BuildInput{Project: buildProject},
			sentinel: ErrPlatformReject,
			wantMsg:  "no usable build TriggerTemplate for project 'my-app' (platform misconfiguration)",
		},
		{
			name:     "branch not ready with --branch",
			status:   http.StatusConflict,
			body:     errorBody("CONFLICT", "branch_not_ready"),
			in:       BuildInput{Project: buildProject, Branch: buildBranch},
			sentinel: ErrBranchNotReady,
			wantMsg:  "branch 'feat/x' of project 'my-app' is not ready (status must be 'created'); check: krci project get my-app",
		},
		{
			name:     "branch not ready without --branch",
			status:   http.StatusConflict,
			body:     errorBody("CONFLICT", "branch_not_ready"),
			in:       BuildInput{Project: buildProject},
			sentinel: ErrBranchNotReady,
			wantMsg:  "the default branch of project 'my-app' is not ready (status must be 'created'); check: krci project get my-app",
		},
		{
			name:     "build in progress with --branch",
			status:   http.StatusConflict,
			body:     errorBody("CONFLICT", "build_in_progress"),
			in:       BuildInput{Project: buildProject, Branch: buildBranch},
			sentinel: ErrBuildInProgress,
			wantMsg:  "a build is already running for branch 'feat/x' of project 'my-app'; check: krci pipelinerun list --project my-app --status running",
		},
		{
			name:     "build in progress without --branch",
			status:   http.StatusConflict,
			body:     errorBody("CONFLICT", "build_in_progress"),
			in:       BuildInput{Project: buildProject},
			sentinel: ErrBuildInProgress,
			wantMsg:  "a build is already running for the default branch of project 'my-app'; check: krci pipelinerun list --project my-app --status running",
		},
		{
			name:     "list truncated",
			status:   http.StatusInternalServerError,
			body:     errorBody("INTERNAL_SERVER_ERROR", "list_truncated"),
			in:       BuildInput{Project: buildProject},
			sentinel: ErrUpstreamUnavailable,
			wantMsg:  "portal could not safely evaluate the build state for project 'my-app' (resource list truncated); retry or contact an operator",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := checkBuildResponse(tc.status, []byte(tc.body), tc.in)
			if !errors.Is(err, tc.sentinel) {
				t.Fatalf("want sentinel %v, got %v", tc.sentinel, err)
			}

			if err.Error() != tc.wantMsg {
				t.Fatalf("message:\n got  %q\n want %q", err.Error(), tc.wantMsg)
			}
		})
	}
}

func portalErrorBody(code, reason, message string) string {
	return fmt.Sprintf(`{"error":{"code":%q,"reason":%q,"message":%q}}`, code, reason, message)
}

func TestCheckBuildResponse_PortalMessage(t *testing.T) {
	t.Parallel()

	cases := []struct {
		reason   string
		code     string
		message  string
		sentinel error
		want     string
	}{
		{
			reason:   "project_not_found",
			code:     "NOT_FOUND",
			message:  "The namespace edp has no Project my-app.",
			sentinel: ErrProjectNotFound,
			want:     "The namespace edp has no Project my-app.",
		},
		{
			reason:   "branch_not_specified",
			code:     "BAD_REQUEST",
			message:  "The Project my-app has no default Branch. Give the Branch in the request.",
			sentinel: ErrPlatformReject,
			want:     "The Project my-app has no default Branch. Give the Branch in the request. Pass --branch.",
		},
		{
			reason:   "branch_not_found",
			code:     "NOT_FOUND",
			message:  "The Project my-app has no Branch feat/x.",
			sentinel: ErrBranchNotFound,
			want:     "The Project my-app has no Branch feat/x.",
		},
		{
			reason: "branch_ambiguous",
			code:   "CONFLICT",
			message: "More than one Branch resource of the Project my-app has the Git branch feat/x. " +
				"A platform administrator removes the duplicate.",
			sentinel: ErrPlatformReject,
			want: "More than one Branch resource of the Project my-app has the Git branch feat/x. " +
				"A platform administrator removes the duplicate.",
		},
		{
			reason: "branch_not_ready",
			code:   "CONFLICT",
			message: "The Branch feat/x of the Project my-app is not ready. " +
				"A build can start when the status of the Branch is created.",
			sentinel: ErrBranchNotReady,
			want: "The Branch feat/x of the Project my-app is not ready. " +
				"A build can start when the status of the Branch is created. Check: krci project get my-app",
		},
		{
			reason: "build_pipeline_not_configured",
			code:   "BAD_REQUEST",
			message: "The Branch feat/x of the Project my-app has no build pipeline. " +
				"Set the build pipeline of the Branch, then call again.",
			sentinel: ErrPlatformReject,
			want: "The Branch feat/x of the Project my-app has no build pipeline. " +
				"Set the build pipeline of the Branch, then call again.",
		},
		{
			reason: "git_server_not_found",
			code:   "NOT_FOUND",
			message: "The Git server github of the Project my-app does not exist. " +
				"A platform administrator adds the Git server.",
			sentinel: ErrPlatformReject,
			want: "The Git server github of the Project my-app does not exist. " +
				"A platform administrator adds the Git server.",
		},
		{
			reason:   "gitlab_ci_not_supported",
			code:     "BAD_REQUEST",
			message:  "The Project my-app uses GitLab CI. This call starts Tekton builds only.",
			sentinel: ErrGitLabCIUnsupported,
			want: "The Project my-app uses GitLab CI. This call starts Tekton builds only. " +
				"Start the build from the Portal.",
		},
		{
			reason:   "managed_param_override",
			code:     "BAD_REQUEST",
			message:  "The parameter git-source-url comes from the Project and the Branch. Remove it from the request.",
			sentinel: ErrManagedParam,
			want: "The parameter git-source-url comes from the Project and the Branch. Remove it from the request. " +
				"krci pipelinerun start sets any parameter.",
		},
		{
			reason: "trigger_template_not_found",
			code:   "NOT_FOUND",
			message: "The namespace edp has no TriggerTemplate github-build-template. " +
				"A platform administrator adds the TriggerTemplate.",
			sentinel: ErrTriggerTemplateNotFound,
			want: "The namespace edp has no TriggerTemplate github-build-template. " +
				"A platform administrator adds the TriggerTemplate.",
		},
		{
			reason: "build_template_misconfigured",
			code:   "BAD_REQUEST",
			message: "The build TriggerTemplate github-build-template has no resource template. " +
				"A platform administrator corrects the TriggerTemplate.",
			sentinel: ErrPlatformReject,
			want: "The build TriggerTemplate github-build-template has no resource template. " +
				"A platform administrator corrects the TriggerTemplate.",
		},
		{
			reason: "build_in_progress",
			code:   "CONFLICT",
			message: "A build of this Branch is in progress: the PipelineRun build-my-app-main-q1w2e " +
				"in the namespace edp. Start a new build after this PipelineRun ends.",
			sentinel: ErrBuildInProgress,
			want: "A build of this Branch is in progress: the PipelineRun build-my-app-main-q1w2e " +
				"in the namespace edp. Start a new build after this PipelineRun ends. " +
				"Check: krci pipelinerun list --project my-app --status running",
		},
		{
			reason:   "list_truncated",
			code:     "INTERNAL_SERVER_ERROR",
			message:  "The Kubernetes API returned a part of the CodebaseBranch list in the namespace edp. Call again.",
			sentinel: ErrUpstreamUnavailable,
			want:     "The Kubernetes API returned a part of the CodebaseBranch list in the namespace edp. Call again.",
		},
	}

	if len(cases) != len(buildReasons) {
		t.Fatalf("%d cases for %d build reasons", len(cases), len(buildReasons))
	}

	for _, tc := range cases {
		t.Run(tc.reason, func(t *testing.T) {
			t.Parallel()

			err := checkBuildResponse(statusForCode(tc.code), []byte(portalErrorBody(tc.code, tc.reason, tc.message)),
				BuildInput{Project: buildProject, Branch: buildBranch})
			if !errors.Is(err, tc.sentinel) {
				t.Fatalf("want sentinel %v, got %v", tc.sentinel, err)
			}

			if err.Error() != tc.want {
				t.Fatalf("message:\n got  %q\n want %q", err.Error(), tc.want)
			}
		})
	}
}

// TestCheckBuildResponse_NotFoundSentinelsWrapErrNotFound checks that every
// not-found reason stays matchable by generic not-found callers.
func TestCheckBuildResponse_NotFoundSentinelsWrapErrNotFound(t *testing.T) {
	t.Parallel()

	for _, reason := range []string{"project_not_found", "branch_not_found", "trigger_template_not_found"} {
		t.Run(reason, func(t *testing.T) {
			t.Parallel()

			err := checkBuildResponse(http.StatusNotFound, []byte(errorBody("NOT_FOUND", reason)),
				BuildInput{Project: buildProject})
			if !errors.Is(err, ErrNotFound) {
				t.Fatalf("want ErrNotFound match, got %v", err)
			}
		})
	}
}

func TestCheckBuildResponse_Fallbacks(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		status   int
		body     string
		sentinel error
		contains string
	}{
		{
			name:     "plain text 404",
			status:   http.StatusNotFound,
			body:     "plain text 404 from a misbehaving proxy",
			sentinel: ErrProjectNotFound,
			contains: "project 'my-app' not found",
		},
		{
			name:     "route missing on an older portal",
			status:   http.StatusNotFound,
			body:     fastifyRouteMissing,
			sentinel: ErrPortalUnsupported,
			contains: "upgrade the portal",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := checkBuildResponse(tc.status, []byte(tc.body), BuildInput{Project: buildProject})
			if !errors.Is(err, tc.sentinel) {
				t.Fatalf("want sentinel %v, got %v", tc.sentinel, err)
			}

			if !strings.Contains(err.Error(), tc.contains) {
				t.Fatalf("message %q missing %q", err.Error(), tc.contains)
			}
		})
	}
}

func TestCheckBuildResponse_UnknownReasonKeepsTheAPIMessage(t *testing.T) {
	t.Parallel()

	for _, status := range []int{http.StatusNotFound, http.StatusConflict, http.StatusForbidden} {
		body := `{"error":{"code":"X","reason":"brand_new_reason","message":"The Project my-app is frozen."}}`

		err := checkBuildResponse(status, []byte(body), BuildInput{Project: buildProject})

		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("%d: want *APIError, got %v", status, err)
		}

		want := APIError{Status: status, Reason: "brand_new_reason", Message: "The Project my-app is frozen."}
		if *apiErr != want || err.Error() != want.Message {
			t.Errorf("%d: got %+v (%q), want %+v", status, *apiErr, err.Error(), want)
		}

		if errors.Is(err, ErrProjectNotFound) {
			t.Errorf("%d: an unknown reason must not map to ErrProjectNotFound", status)
		}
	}
}

func TestCheckBuildResponse_UnknownReasonWithStatusPhraseOn404NamesTheReason(t *testing.T) {
	t.Parallel()

	err := checkBuildResponse(http.StatusNotFound, []byte(errorBody("NOT_FOUND", "brand_new_reason")),
		BuildInput{Project: buildProject})

	if want := "portal answered 404 Not Found with reason brand_new_reason"; err == nil || err.Error() != want {
		t.Fatalf("got %v, want %q", err, want)
	}

	if !errors.Is(err, ErrNotFound) || errors.Is(err, ErrProjectNotFound) {
		t.Errorf("want ErrNotFound and not ErrProjectNotFound, got %v", err)
	}
}

func TestCheckBuildResponse_AuthStatuses(t *testing.T) {
	t.Parallel()

	cases := []struct {
		status   int
		sentinel error
	}{
		{http.StatusOK, nil},
		{http.StatusUnauthorized, ErrUnauthorized},
		{http.StatusForbidden, ErrPermissionDenied},
	}

	for _, tc := range cases {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			t.Parallel()

			err := checkBuildResponse(tc.status, []byte("portal exploded"), BuildInput{Project: buildProject})
			if tc.sentinel == nil {
				if err != nil {
					t.Fatalf("want nil error, got %v", err)
				}

				return
			}

			if !errors.Is(err, tc.sentinel) {
				t.Fatalf("want sentinel %v, got %v", tc.sentinel, err)
			}
		})
	}
}

func TestBuildService_Build_RequestBody(t *testing.T) {
	t.Parallel()

	type request struct {
		Namespace string            `json:"namespace"`
		Project   string            `json:"project"`
		Codebase  *string           `json:"codebase"`
		Branch    *string           `json:"branch"`
		Params    map[string]string `json:"params"`
		DryRun    *bool             `json:"dryRun"`
	}

	cases := []struct {
		name   string
		in     BuildInput
		assert func(t *testing.T, got request)
	}{
		{
			name: "branch omitted",
			in:   BuildInput{Project: buildProject},
			assert: func(t *testing.T, got request) {
				t.Helper()

				if got.Branch != nil {
					t.Errorf("branch must be omitted, got %q", *got.Branch)
				}

				if got.Params != nil {
					t.Errorf("params must be omitted when empty, got %v", got.Params)
				}

				if got.DryRun != nil {
					t.Errorf("dryRun must be omitted when false, got %v", *got.DryRun)
				}
			},
		},
		{
			name: "branch, params and dry-run supplied",
			in: BuildInput{
				Project: buildProject,
				Branch:  buildBranch,
				Params:  map[string]string{"COMMIT_MESSAGE": "hello"},
				DryRun:  true,
			},
			assert: func(t *testing.T, got request) {
				t.Helper()

				if got.Branch == nil || *got.Branch != buildBranch {
					t.Errorf("branch not forwarded: %v", got.Branch)
				}

				if got.Params["COMMIT_MESSAGE"] != "hello" {
					t.Errorf("params not forwarded: %v", got.Params)
				}

				if got.DryRun == nil || !*got.DryRun {
					t.Errorf("dryRun not forwarded: %v", got.DryRun)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			handler := func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/rest/v1/pipelineruns/build" {
					t.Errorf("unexpected path: %s", r.URL.Path)
				}

				if r.Method != http.MethodPost {
					t.Errorf("unexpected method: %s", r.Method)
				}

				raw, _ := io.ReadAll(r.Body)

				var got request
				if err := json.Unmarshal(raw, &got); err != nil {
					t.Fatalf("unmarshal request: %v", err)
				}

				if got.Namespace != "edp" || got.Project != buildProject {
					t.Errorf("identity fields not forwarded: %+v", got)
				}

				if got.Codebase != nil {
					t.Errorf("the deprecated codebase field must not be sent, got %q", *got.Codebase)
				}

				tc.assert(t, got)

				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"kind":"dryRun","manifest":{"kind":"PipelineRun"}}`))
			}

			svc, closer := newBuildService(t, handler)
			defer closer()

			if _, err := svc.Build(context.Background(), tc.in); err != nil {
				t.Fatalf("Build: %v", err)
			}
		})
	}
}

func TestBuildService_Build_DecodesThePipelineRun(t *testing.T) {
	t.Parallel()

	handler := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"kind": "created",
			"row": {"name": "build-my-app-main-x9k2p", "status": "Pending", "project": "my-app", "pr": "",
				"author": "", "type": "build", "started": "", "duration": ""},
			"pipelineRun": {"name": "build-my-app-main-x9k2p", "namespace": "edp", "project": "my-app",
				"branch": "main", "sourceBranch": null, "changeNumber": null, "changeUrl": null, "author": null,
				"type": "build", "pipeline": "my-app-build", "deployment": null, "environment": null,
				"status": "Pending", "message": null, "startTime": null,
				"completionTime": null, "commitSha": null, "origin": "live",
				"portalUrl": "https://portal.example.com/c/in-cluster/cicd/pipelineruns/edp/build-my-app-main-x9k2p"}
		}`))
	}

	svc, closer := newBuildService(t, handler)
	defer closer()

	got, err := svc.Build(context.Background(), BuildInput{Project: buildProject})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	run := got.PipelineRun
	if run == nil || run.Name != "build-my-app-main-x9k2p" || run.Status != StatusPending || run.ChangeNumber != nil {
		t.Fatalf("unexpected pipelineRun: %+v", run)
	}

	if got.DryRunManifest != nil {
		t.Fatalf("dry-run manifest must be nil on the live path: %v", got.DryRunManifest)
	}
}

func TestBuildService_Build_CreatedWithoutPipelineRunIsUnexpected(t *testing.T) {
	t.Parallel()

	handler := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"kind":"created","row":{"name":"build-my-app-main-x9k2p"}}`))
	}

	svc, closer := newBuildService(t, handler)
	defer closer()

	_, err := svc.Build(context.Background(), BuildInput{Project: buildProject})
	if err == nil || err.Error() != `unexpected project build response: kind "created"` {
		t.Fatalf("want the unexpected response error, got %v", err)
	}
}

func TestBuildService_Build_DecodesDryRunManifest(t *testing.T) {
	t.Parallel()

	handler := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		payload := map[string]any{
			"kind": "dryRun",
			"manifest": map[string]any{
				"apiVersion": "tekton.dev/v1",
				"kind":       "PipelineRun",
				"metadata":   map[string]any{"generateName": "build-my-app-main-"},
			},
		}

		_ = json.NewEncoder(w).Encode(payload)
	}

	svc, closer := newBuildService(t, handler)
	defer closer()

	got, err := svc.Build(context.Background(), BuildInput{Project: buildProject, DryRun: true})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	metadata, ok := got.DryRunManifest["metadata"].(map[string]any)
	if !ok {
		t.Fatalf("metadata not parsed as object: %T", got.DryRunManifest["metadata"])
	}

	if metadata["generateName"] != "build-my-app-main-" {
		t.Fatalf("generateName mismatch: %v", metadata["generateName"])
	}

	if got.PipelineRun != nil {
		t.Fatalf("pipelineRun must be nil on dry-run: %+v", got.PipelineRun)
	}
}

func TestBuildService_Build_MapsReason(t *testing.T) {
	t.Parallel()

	handler := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(errorBody("CONFLICT", "build_in_progress")))
	}

	svc, closer := newBuildService(t, handler)
	defer closer()

	_, err := svc.Build(context.Background(), BuildInput{Project: buildProject, Branch: "main"})
	if !errors.Is(err, ErrBuildInProgress) {
		t.Fatalf("want ErrBuildInProgress, got %v", err)
	}
}

func TestBuildService_Build_RouteMissingIsPortalUnsupported(t *testing.T) {
	t.Parallel()

	// Fastify's own not-found reply of a portal that predates the build route.
	handler := func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(fastifyRouteMissing))
	}

	svc, closer := newBuildService(t, handler)
	defer closer()

	_, err := svc.Build(context.Background(), BuildInput{Project: buildProject})
	if !errors.Is(err, ErrPortalUnsupported) {
		t.Fatalf("want ErrPortalUnsupported, got %v", err)
	}

	if !strings.Contains(err.Error(), "upgrade the portal") {
		t.Fatalf("message should name the remedy: %q", err.Error())
	}
}

package portal

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	rerunSource = "build-my-app-main-f9x8y"
	pathRerun   = "/rest/v1/pipelineruns/" + rerunSource + "/reruns"

	rerunCreatedBody = `{"kind":"created","pipelineRun":{"name":"build-my-app-main-r9e5t","namespace":"edp",` +
		`"project":"my-app","branch":"main","sourceBranch":null,"changeNumber":null,"changeUrl":null,"author":null,` +
		`"type":"build","pipeline":"my-app-build","deployment":null,"environment":null,"status":"Pending",` +
		`"message":null,"startTime":null,"completionTime":null,"commitSha":null,"rerunOf":"build-my-app-main-f9x8y",` +
		`"autoDeploy":false,"versions":null,"origin":"live","portalUrl":null}}`
)

type rerunRequest struct {
	method, path string
	body         map[string]any
}

func rerunServer(t *testing.T, status int, body string) (*PipelineRunRerunService, *[]rerunRequest) {
	t.Helper()

	var requests []rerunRequest

	client, closer := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)

		var fields map[string]any
		_ = json.Unmarshal(raw, &fields)

		requests = append(requests, rerunRequest{r.Method, r.URL.EscapedPath(), fields})
		writeJSON(w, status, body)
	})
	t.Cleanup(closer)

	return NewPipelineRunRerunService(client, "edp"), &requests
}

func TestPipelineRunRerunService_Rerun_SendsOneCallWithTheBodyFields(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		in   RerunInput
		want map[string]any
	}{
		"no param": {
			in:   RerunInput{Name: rerunSource},
			want: map[string]any{"namespace": "edp"},
		},
		"two params": {
			in: RerunInput{Name: rerunSource, Params: map[string]string{"COMMIT_MESSAGE": "again", "git-revision": "main"}},
			want: map[string]any{
				"namespace": "edp", "params": map[string]any{"COMMIT_MESSAGE": "again", "git-revision": "main"},
			},
		},
		"an empty param value": {
			in:   RerunInput{Name: rerunSource, Params: map[string]string{"COMMIT_MESSAGE": ""}},
			want: map[string]any{"namespace": "edp", "params": map[string]any{"COMMIT_MESSAGE": ""}},
		},
		"dry run": {
			in:   RerunInput{Name: rerunSource, DryRun: true},
			want: map[string]any{"namespace": "edp", "dryRun": true},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			svc, requests := rerunServer(t, http.StatusCreated, rerunCreatedBody)

			_, err := svc.Rerun(context.Background(), tt.in)
			require.NoError(t, err)

			assert.Equal(t, []rerunRequest{{http.MethodPost, pathRerun, tt.want}}, *requests)
		})
	}
}

func TestPipelineRunRerunService_Rerun_Answers(t *testing.T) {
	t.Parallel()

	t.Run("created", func(t *testing.T) {
		t.Parallel()

		svc, _ := rerunServer(t, http.StatusCreated, rerunCreatedBody)

		got, err := svc.Rerun(context.Background(), RerunInput{Name: rerunSource})
		require.NoError(t, err)
		require.NotNil(t, got.PipelineRun)
		assert.Equal(t, "build-my-app-main-r9e5t", got.PipelineRun.Name)
		assert.Equal(t, rerunSource, *got.PipelineRun.RerunOf)
		assert.Nil(t, got.DryRunManifest)
	})

	t.Run("dry run", func(t *testing.T) {
		t.Parallel()

		svc, _ := rerunServer(t, http.StatusCreated,
			`{"kind":"dryRun","manifest":{"apiVersion":"tekton.dev/v1","kind":"PipelineRun",`+
				`"metadata":{"generateName":"build-my-app-main-"}}}`)

		got, err := svc.Rerun(context.Background(), RerunInput{Name: rerunSource, DryRun: true})
		require.NoError(t, err)
		assert.Nil(t, got.PipelineRun)
		assert.Equal(t, "PipelineRun", got.DryRunManifest["kind"])
	})
}

const wantStartHint = "krci pipelinerun start sets any parameter."

var rerunReasonCases = []struct {
	reason, code    string
	status          int
	portalMessage   string
	sentinel        error
	phraseMessage   string
	portalMsgSuffix string
}{
	{
		reason: "managed_param_override", code: "BAD_REQUEST", status: http.StatusBadRequest,
		portalMessage: "The Portal manages the parameter CODEBASE_NAME for this run type. Remove it from the request.",
		sentinel:      ErrManagedParam,
		phraseMessage: "a parameter of the request is managed by the Portal for pipeline run 'build-my-app-main-f9x8y'; " +
			wantStartHint,
		portalMsgSuffix: " " + wantStartHint,
	},
	{
		reason: "param_not_declared", code: "BAD_REQUEST", status: http.StatusBadRequest,
		portalMessage: "The Pipeline my-app-build does not declare the parameter COMMIT_MSG as a text parameter. " +
			"Remove it from the request or choose a declared text parameter.",
		sentinel: ErrPlatformReject,
		phraseMessage: "a parameter of the request is not declared as a text parameter " +
			"by the Pipeline of pipeline run 'build-my-app-main-f9x8y'",
	},
	{
		reason: "pipelinerun_not_found", code: "NOT_FOUND", status: http.StatusNotFound,
		portalMessage: "The namespace edp has no PipelineRun build-my-app-main-f9x8y. " +
			"The list call gives the PipelineRun names.",
		sentinel:      ErrPipelineRunNotFound,
		phraseMessage: "pipeline run 'build-my-app-main-f9x8y' not found",
	},
	{
		reason: "pipeline_not_found", code: "NOT_FOUND", status: http.StatusNotFound,
		portalMessage: "The namespace edp has no Pipeline my-app-build.",
		sentinel:      ErrPipelineNotFound,
		phraseMessage: "pipeline run 'build-my-app-main-f9x8y' references a pipeline that does not exist",
	},
	{
		reason: "branch_not_found", code: "NOT_FOUND", status: http.StatusNotFound,
		portalMessage: "The Project my-app has no Branch main.",
		sentinel:      ErrBranchNotFound,
		phraseMessage: "the branch of pipeline run 'build-my-app-main-f9x8y' not found",
	},
	{
		reason: "project_not_found", code: "NOT_FOUND", status: http.StatusNotFound,
		portalMessage: "The namespace edp has no Project my-app.",
		sentinel:      ErrProjectNotFound,
		phraseMessage: "the project of pipeline run 'build-my-app-main-f9x8y' not found",
	},
	{
		reason: "build_in_progress", code: "CONFLICT", status: http.StatusConflict,
		portalMessage: "A build of this Branch is in progress: the PipelineRun build-my-app-main-q1w2e " +
			"in the namespace edp. Start a new build after this PipelineRun ends.",
		sentinel:      ErrPlatformReject,
		phraseMessage: "a build is already running for the branch of pipeline run 'build-my-app-main-f9x8y'",
	},
	{
		reason: "deploy_in_progress", code: "CONFLICT", status: http.StatusConflict,
		portalMessage: "A Deploy run or a Clean run of this Environment is in progress: the PipelineRun " +
			"deploy-demo-dev-n0p0d in the namespace edp. Call again after this PipelineRun ends.",
		sentinel: ErrPlatformReject,
		phraseMessage: "a deploy run or a clean run of the environment of pipeline run " +
			"'build-my-app-main-f9x8y' is in progress",
	},
	{
		reason: "rerun_superseded", code: "CONFLICT", status: http.StatusConflict,
		portalMessage: "A newer Build run of this Branch exists: the PipelineRun build-my-app-main-r9e5t " +
			"in the namespace edp. A Rerun of the PipelineRun build-my-app-main-f9x8y can build an old commit again. " +
			"Start a new build of the Branch, or Rerun the newer PipelineRun.",
		sentinel:      ErrPlatformReject,
		phraseMessage: "a newer run of the branch or environment of pipeline run 'build-my-app-main-f9x8y' exists",
	},
	{
		reason: "branch_not_ready", code: "CONFLICT", status: http.StatusConflict,
		portalMessage: "The Branch main of the Project my-app is not ready. " +
			"A build can start when the status of the Branch is created.",
		sentinel:      ErrPlatformReject,
		phraseMessage: "the branch of pipeline run 'build-my-app-main-f9x8y' is not ready (status must be 'created')",
	},
	{
		reason: "branch_stale", code: "CONFLICT", status: http.StatusConflict,
		portalMessage: "The codebase operator did not find the Git branch main in the Git repository of the Project " +
			"my-app at its last check.",
		sentinel:      ErrPlatformReject,
		phraseMessage: "the branch of pipeline run 'build-my-app-main-f9x8y' is stale",
	},
	{
		reason: "permission_denied", code: "FORBIDDEN", status: http.StatusForbidden,
		portalMessage: "The Caller has no permission to create PipelineRuns in the namespace edp. " +
			"A platform administrator gives this permission. A call with the same token fails.",
		sentinel:      ErrPermissionDenied,
		phraseMessage: "permission denied to rerun pipeline run 'build-my-app-main-f9x8y'",
	},
}

func TestCheckRerunResponse_Reasons(t *testing.T) {
	t.Parallel()

	for _, tc := range rerunReasonCases {
		t.Run(tc.reason, func(t *testing.T) {
			t.Parallel()

			withMessage := checkRerunResponse(tc.status, []byte(portalErrorBody(tc.code, tc.reason, tc.portalMessage)),
				rerunSource, false)
			require.ErrorIs(t, withMessage, tc.sentinel)
			assert.EqualError(t, withMessage, tc.portalMessage+tc.portalMsgSuffix)

			withPhrase := checkRerunResponse(tc.status,
				[]byte(portalErrorBody(tc.code, tc.reason, http.StatusText(tc.status))), rerunSource, false)
			require.ErrorIs(t, withPhrase, tc.sentinel)
			assert.EqualError(t, withPhrase, tc.phraseMessage)
		})
	}
}

const (
	supersededMessage = "A newer Build run of this Branch exists: the PipelineRun build-my-app-main-r9e5t " +
		"in the namespace edp. A Rerun of the PipelineRun build-my-app-main-f9x8y can build an old commit again. " +
		"Start a new build of the Branch, or Rerun the newer PipelineRun."

	wantBuildHint = "Start a new Build run with krci project build."
)

func supersededServer(t *testing.T, sourceStatus int, sourceBody string) (*PipelineRunRerunService, *[]string) {
	t.Helper()

	var reads []string

	client, closer := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			reads = append(reads, r.URL.EscapedPath()+"?"+r.URL.RawQuery)
			writeJSON(w, sourceStatus, sourceBody)

			return
		}

		writeJSON(w, http.StatusConflict, portalErrorBody("CONFLICT", "rerun_superseded", supersededMessage))
	})
	t.Cleanup(closer)

	return NewPipelineRunRerunService(client, "edp"), &reads
}

func sourceRunBody(runType string) string {
	return `{"name":"build-my-app-main-f9x8y","namespace":"edp","project":"my-app","branch":"main","type":"` + runType +
		`","status":"Failed","origin":"live","results":[],"tasks":[],"failureCause":null}`
}

func TestPipelineRunRerunService_Rerun_SupersededBuildRunGetsTheBuildHint(t *testing.T) {
	t.Parallel()

	svc, reads := supersededServer(t, http.StatusOK, sourceRunBody("build"))

	_, err := svc.Rerun(context.Background(), RerunInput{Name: rerunSource})
	require.ErrorIs(t, err, ErrPlatformReject)
	assert.EqualError(t, err, supersededMessage+" "+wantBuildHint)
	assert.Equal(t, []string{"/rest/v1/pipelineruns/" + rerunSource + "?namespace=edp"}, *reads)
}

func TestCheckRerunResponse_SupersededBuildRunWithAStatusPhraseGetsTheBuildHint(t *testing.T) {
	t.Parallel()

	body := []byte(portalErrorBody("CONFLICT", "rerun_superseded", http.StatusText(http.StatusConflict)))

	err := checkRerunResponse(http.StatusConflict, body, rerunSource, true)
	require.ErrorIs(t, err, ErrPlatformReject)
	assert.EqualError(t, err, "a newer run of the branch or environment of pipeline run '"+rerunSource+"' exists. "+
		wantBuildHint)
}

func TestPipelineRunRerunService_Rerun_SupersededRunOfAnotherTypeGetsNoHint(t *testing.T) {
	t.Parallel()

	for _, runType := range []string{"deploy", "clean"} {
		svc, _ := supersededServer(t, http.StatusOK, sourceRunBody(runType))

		_, err := svc.Rerun(context.Background(), RerunInput{Name: rerunSource})
		require.ErrorIs(t, err, ErrPlatformReject, runType)
		assert.EqualError(t, err, supersededMessage, runType)
	}
}

func TestPipelineRunRerunService_Rerun_SupersededWithAnUnreadableSourceKeepsThePortalMessage(t *testing.T) {
	t.Parallel()

	for name, status := range map[string]int{
		"forbidden": http.StatusForbidden, "not found": http.StatusNotFound, "server error": http.StatusInternalServerError,
	} {
		svc, _ := supersededServer(t, status, `{"error":{"code":"X","message":"x"}}`)

		_, err := svc.Rerun(context.Background(), RerunInput{Name: rerunSource})
		require.ErrorIs(t, err, ErrPlatformReject, name)
		assert.EqualError(t, err, supersededMessage, name)
	}
}

func TestPipelineRunRerunService_Rerun_OtherRefusalsSendNoSecondCall(t *testing.T) {
	t.Parallel()

	for _, tc := range rerunReasonCases {
		if tc.reason == "rerun_superseded" {
			continue
		}

		var calls int

		client, closer := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			calls++

			writeJSON(w, tc.status, portalErrorBody(tc.code, tc.reason, tc.portalMessage))
		})

		_, err := NewPipelineRunRerunService(client, "edp").Rerun(context.Background(), RerunInput{Name: rerunSource})
		closer()

		require.ErrorIs(t, err, tc.sentinel, tc.reason)
		assert.Equal(t, 1, calls, tc.reason)
	}
}

func TestPipelineRunRerunService_Rerun_OtherAnswers(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		status   int
		body     string
		sentinel error
		want     string
	}{
		"404 with no reason": {
			http.StatusNotFound, "not found", ErrPipelineRunNotFound, "pipeline run 'build-my-app-main-f9x8y' not found",
		},
		"route missing": {
			http.StatusNotFound,
			`{"message":"Route POST:/rest/v1/pipelineruns/build-my-app-main-f9x8y/reruns not found",` +
				`"error":"Not Found","statusCode":404}`,
			ErrPortalUnsupported,
			"portal has no endpoint for this command " +
				"(Route POST:/rest/v1/pipelineruns/build-my-app-main-f9x8y/reruns not found); upgrade the portal",
		},
		"unknown reason": {
			http.StatusConflict, portalErrorBody("CONFLICT", "brand_new_reason", "The Project my-app is frozen."),
			ErrPlatformReject, "The Project my-app is frozen.",
		},
		"403 with no reason": {http.StatusForbidden, "", ErrPermissionDenied, "permission denied"},
		"unauthorized":       {http.StatusUnauthorized, "", ErrUnauthorized, ErrUnauthorized.Error()},
		"invalid input": {
			http.StatusBadRequest, portalErrorBody("BAD_REQUEST", "invalid_input", "The input is not valid."),
			ErrPlatformReject, "The input is not valid.",
		},
		"server error": {
			http.StatusInternalServerError, errorBody("INTERNAL_SERVER_ERROR", ""), ErrUpstreamUnavailable,
			"upstream service unavailable: Internal Server Error",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			svc, requests := rerunServer(t, tt.status, tt.body)

			got, err := svc.Rerun(context.Background(), RerunInput{Name: rerunSource})
			require.ErrorIs(t, err, tt.sentinel)
			assert.EqualError(t, err, tt.want)
			assert.Nil(t, got)
			assert.Len(t, *requests, 1)
		})
	}
}

func TestRerunInput_SendsEveryFieldOfTheRoute(t *testing.T) {
	t.Parallel()

	schema := specNode(t, readSpec(t), "paths", "/v1/pipelineruns/{name}/reruns", "post", "requestBody", "content",
		"application/json", "schema").(map[string]any)

	svc, requests := rerunServer(t, http.StatusCreated, rerunCreatedBody)

	_, err := svc.Rerun(context.Background(), RerunInput{Name: rerunSource, Params: map[string]string{"k": "v"}, DryRun: true})
	require.NoError(t, err)
	require.Len(t, *requests, 1)

	sent := slices.Sorted(mapKeys((*requests)[0].body))
	assert.Equal(t, slices.Sorted(mapKeys(properties(schema))), sent,
		"the fields of a rerun with every input differ from the request fields of the route")
}

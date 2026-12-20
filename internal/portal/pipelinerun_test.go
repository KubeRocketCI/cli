package portal

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/KubeRocketCI/cli/internal/portal/restapi"
)

const (
	pathPipelineRuns = "/v1/pipelineruns"
	testNamespace    = "ns"
	runName          = "review-my-app-main-a1b2c"
)

func newRunService(t *testing.T, handler http.HandlerFunc) *PipelineRunService {
	t.Helper()

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	client, err := NewRestClient(srv.URL, 5*time.Second)
	require.NoError(t, err)

	return NewPipelineRunService(client, testNamespace)
}

func writeJSON(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}

const pageBody = `{
  "items": [
    {
      "name": "review-my-app-main-a1b2c", "namespace": "ns", "project": "my-app", "branch": "main",
      "sourceBranch": "feature-x", "changeNumber": "42",
      "changeUrl": "https://git.example.com/my-app/merge_requests/42", "author": "dev", "type": "review",
      "pipeline": "review-pipeline", "deployment": null, "environment": null, "status": "Failed",
      "message": null, "startTime": "2026-01-02T10:00:00Z", "completionTime": "2026-01-02T10:05:00Z",
      "commitSha": "0123456789abcdef0123456789abcdef01234567", "origin": "archived",
      "portalUrl": "https://portal.example.com/c/in-cluster/cicd/pipelineruns/ns/review-my-app-main-a1b2c",
      "addedLater": {"x": 1}
    },
    {
      "name": "deploy-demo-dev-q1w2e", "namespace": "ns", "project": null, "branch": null,
      "sourceBranch": null, "changeNumber": null, "changeUrl": null, "author": null, "type": "deploy",
      "pipeline": null, "deployment": "demo", "environment": "dev", "status": "Queued", "message": null,
      "startTime": null, "completionTime": null, "commitSha": null, "origin": "live", "portalUrl": null
    }
  ],
  "nextCursor": "c2",
  "archive": "ready"
}`

func TestList_SendsEachFilterUnderItsContractName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		query PipelineRunQuery
		want  url.Values
	}{
		{
			name:  "no filter sends the namespace only",
			query: PipelineRunQuery{},
			want:  url.Values{"namespace": {testNamespace}},
		},
		{
			name: "every filter and the page",
			query: PipelineRunQuery{
				Project: "my-app", ChangeNumber: "42", Author: "dev", Branch: "main", SourceBranch: "feature-x",
				Type: "review", Status: StatusFailed, Deployment: "demo", Environment: "dev", Limit: 50, Cursor: "c1",
			},
			want: url.Values{
				"namespace": {testNamespace}, "project": {"my-app"}, "changeNumber": {"42"}, "author": {"dev"},
				"branch": {"main"}, "sourceBranch": {"feature-x"}, "type": {"review"}, "status": {"Failed"},
				"deployment": {"demo"}, "environment": {"dev"}, "limit": {"50"}, "cursor": {"c1"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var calls atomic.Int32

			s := newRunService(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				assert.Equal(t, http.MethodGet, r.Method)
				assert.Equal(t, pathPipelineRuns, r.URL.Path)
				assert.Equal(t, tt.want, r.URL.Query())
				writeJSON(w, http.StatusOK, `{"items":[],"nextCursor":null,"archive":"ready"}`)
			})

			_, err := s.List(t.Context(), tt.query)
			require.NoError(t, err)
			assert.Equal(t, int32(1), calls.Load(), "one API call")
		})
	}
}

func TestList_DecodesThePageAndToleratesNewContractValues(t *testing.T) {
	t.Parallel()

	s := newRunService(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, pageBody)
	})

	page, err := s.List(t.Context(), PipelineRunQuery{})
	require.NoError(t, err)

	require.Len(t, page.Items, 2)
	assert.Equal(t, "42", *page.Items[0].ChangeNumber)
	assert.Equal(t, "0123456789abcdef0123456789abcdef01234567", *page.Items[0].CommitSHA)
	assert.Equal(t, "archived", page.Items[0].Origin)
	assert.Equal(t, "feature-x", *page.Items[0].SourceBranch)
	assert.Nil(t, page.Items[0].Deployment)
	assert.Nil(t, page.Items[1].ChangeNumber)
	assert.Nil(t, page.Items[1].SourceBranch)
	assert.Equal(t, "demo", *page.Items[1].Deployment)
	assert.Equal(t, "dev", *page.Items[1].Environment)
	assert.Equal(t, "Queued", page.Items[1].Status, "an unknown enum value is kept")
	assert.Equal(t, "c2", *page.NextCursor)
	assert.Equal(t, ArchiveReady, page.Archive)

	out, err := json.Marshal(page.Items[0])
	require.NoError(t, err)
	assert.NotContains(t, string(out), "addedLater", "an unknown response field is dropped")
	assert.Contains(t, string(out), `"message":null`, "a null field stays null")
}

const detailBody = `{
  "name": "review-my-app-main-a1b2c", "namespace": "ns", "project": "my-app", "branch": "main",
  "sourceBranch": "feature-x", "changeNumber": "42", "changeUrl": null, "author": "dev", "type": "review",
  "pipeline": "review-pipeline", "deployment": null, "environment": null,
  "status": "Failed", "message": "Tasks Completed: 2 (Failed: 1, Cancelled 0), Skipped: 1",
  "startTime": "2026-01-02T10:00:00Z", "completionTime": "2026-01-02T10:05:00Z", "commitSha": null,
  "gitTag": null, "rerunOf": null, "autoDeploy": false, "versions": null,
  "origin": "archived", "portalUrl": null,
  "results": [{"name": "VCS_TAG", "value": "build/1.2.3"}],
  "tasks": [
    {
      "name": "compile", "status": "Failed", "message": "\"step-build\" exited with code 2",
      "startTime": "2026-01-02T10:01:00Z", "completionTime": "2026-01-02T10:04:00Z", "retries": 1,
      "steps": [
        {"name": "build", "status": "Failed", "exitCode": 2, "startTime": "2026-01-02T10:01:05Z",
         "completionTime": "2026-01-02T10:04:00Z"},
        {"name": "push", "status": "Cancelled", "exitCode": null, "startTime": null, "completionTime": null}
      ]
    }
  ],
  "failureCause": {"task": "compile", "step": "build", "excerpt": "error: undefined: foo"}
}`

func TestGet_DecodesTheRead(t *testing.T) {
	t.Parallel()

	s := newRunService(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, pathPipelineRuns+"/"+runName, r.URL.Path)
		assert.Equal(t, url.Values{"namespace": {testNamespace}}, r.URL.Query())
		writeJSON(w, http.StatusOK, detailBody)
	})

	run, err := s.Get(t.Context(), runName)
	require.NoError(t, err)

	assert.Equal(t, runName, run.Name)
	assert.Equal(t, StatusFailed, run.Status)
	assert.Equal(t, []PipelineRunResult{{Name: "VCS_TAG", Value: "build/1.2.3"}}, run.Results)
	require.Len(t, run.Tasks, 1)
	assert.Equal(t, 1, run.Tasks[0].Retries)
	assert.Equal(t, `"step-build" exited with code 2`, *run.Tasks[0].Message)
	assert.Equal(t, "feature-x", *run.SourceBranch)
	require.Len(t, run.Tasks[0].Steps, 2)
	assert.Equal(t, 2, *run.Tasks[0].Steps[0].ExitCode)
	assert.Nil(t, run.Tasks[0].Steps[1].ExitCode)
	require.NotNil(t, run.FailureCause)
	assert.Equal(t, "compile", run.FailureCause.Task)
	assert.Equal(t, "build", *run.FailureCause.Step)
	assert.Equal(t, "error: undefined: foo", *run.FailureCause.Excerpt)

	out, err := json.Marshal(run)
	require.NoError(t, err)
	assert.JSONEq(t, detailBody, string(out), "the read round-trips with the contract field names")
}

func TestGitTag_ReadAndListGiveTheTagOfABuildRun(t *testing.T) {
	t.Parallel()

	run := func(gitTag string) string {
		return `{"name":"build-my-app-main-a1b2c","namespace":"ns","project":"my-app","branch":"main",` +
			`"sourceBranch":null,"changeNumber":null,"changeUrl":null,"author":null,"type":"build",` +
			`"pipeline":"my-build","deployment":null,"environment":null,"status":"Succeeded","message":null,` +
			`"startTime":null,"completionTime":null,"commitSha":null,` + gitTag + `"rerunOf":null,` +
			`"autoDeploy":false,"versions":null,"origin":"live","portalUrl":null`
	}

	for name, tt := range map[string]struct {
		gitTag string
		want   *string
	}{
		"a tag":               {`"gitTag":"main-20260102-100000",`, new("main-20260102-100000")},
		"null":                {`"gitTag":null,`, nil},
		"a Portal before 4.9": {``, nil},
	} {
		s := newRunService(t, func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == pathPipelineRuns {
				writeJSON(w, http.StatusOK, `{"items":[`+run(tt.gitTag)+`}],"nextCursor":null,"archive":"ready"}`)

				return
			}

			writeJSON(w, http.StatusOK, run(tt.gitTag)+`,"results":[],"tasks":[],"failureCause":null}`)
		})

		page, err := s.List(t.Context(), PipelineRunQuery{})
		require.NoError(t, err, name)
		require.Len(t, page.Items, 1, name)
		assert.Equal(t, tt.want, page.Items[0].GitTag, "list: %s", name)

		got, err := s.Get(t.Context(), runName)
		require.NoError(t, err, name)
		assert.Equal(t, tt.want, got.GitTag, "read: %s", name)
	}
}

// fastifyRouteMissingGet is the 404 body of a Portal with no route for the call.
const fastifyRouteMissingGet = `{"message":"Route GET:/rest/v1/pipelineruns/x not found",` +
	`"error":"Not Found","statusCode":404}`

func TestGet_Errors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		status   int
		body     string
		sentinel error
		message  string
	}{
		{
			name:   "unknown run keeps the API message",
			status: http.StatusNotFound,
			body: `{"error":{"code":"NOT_FOUND","reason":"pipelinerun_not_found",` +
				`"message":"The namespace ns has no PipelineRun x. The list call gives the PipelineRun names."}}`,
			sentinel: ErrNotFound,
			message:  "The namespace ns has no PipelineRun x. The list call gives the PipelineRun names.",
		},
		{
			name:   "no permission keeps the API message",
			status: http.StatusForbidden,
			body: `{"error":{"code":"FORBIDDEN","reason":"permission_denied","message":"The Caller has no ` +
				`permission to get PipelineRuns in the namespace ns."}}`,
			sentinel: ErrPermissionDenied,
			message:  "The Caller has no permission to get PipelineRuns in the namespace ns.",
		},
		{
			name:   "run history unreachable",
			status: http.StatusServiceUnavailable,
			body: `{"error":{"code":"SERVICE_UNAVAILABLE","reason":"archive_unreachable",` +
				`"message":"The run history does not answer. A later call can succeed."}}`,
			sentinel: ErrUpstreamUnavailable,
			message:  "The run history does not answer. A later call can succeed.",
		},
		{
			name:   "invalid input",
			status: http.StatusBadRequest,
			body: `{"error":{"code":"BAD_REQUEST","reason":"invalid_input",` +
				"\"message\":\"The input is not valid. `lines` must be at most 1000.\"}}",
			sentinel: ErrPlatformReject,
			message:  "The input is not valid. `lines` must be at most 1000.",
		},
		{
			name:     "401 asks for a login, not for the API remedy",
			status:   http.StatusUnauthorized,
			body:     `{"error":{"code":"UNAUTHORIZED","reason":"unauthenticated","message":"The token is expired."}}`,
			sentinel: ErrUnauthorized,
			message:  ErrUnauthorized.Error(),
		},
		{
			name:     "a Portal with no route for the call",
			status:   http.StatusNotFound,
			body:     fastifyRouteMissingGet,
			sentinel: ErrPortalUnsupported,
		},
		{
			name:     "404 with no body",
			status:   http.StatusNotFound,
			sentinel: ErrNotFound,
			message:  ErrNotFound.Error(),
		},
		{
			name:     "a gateway error page",
			status:   http.StatusBadGateway,
			body:     "<html>bad gateway</html>",
			sentinel: ErrUpstreamUnavailable,
			message:  "upstream service unavailable: Bad Gateway",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := newRunService(t, func(w http.ResponseWriter, _ *http.Request) {
				writeJSON(w, tt.status, tt.body)
			})

			_, err := s.Get(t.Context(), "x")
			require.ErrorIs(t, err, tt.sentinel)

			if tt.message != "" {
				assert.Equal(t, tt.message, err.Error())
			}
		})
	}
}

func TestCheckResponse_TaggedSentinelOfEachStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		status   int
		reason   string
		sentinel error
		not      error
	}{
		{http.StatusConflict, "branch_ambiguous", ErrPlatformReject, ErrBuildInProgress},
		{http.StatusInternalServerError, "list_truncated", ErrUpstreamUnavailable, ErrPlatformReject},
		{http.StatusBadRequest, "invalid_input", ErrPlatformReject, nil},
	}

	for _, tt := range tests {
		err := checkResponse(tt.status,
			[]byte(`{"error":{"code":"X","reason":"`+tt.reason+`","message":"public message"}}`))
		require.ErrorIs(t, err, tt.sentinel, tt.reason)

		if tt.not != nil {
			assert.NotErrorIs(t, err, tt.not, tt.reason)
		}

		assert.Equal(t, "public message", err.Error())
	}
}

func TestWait_PollsUntilAnEndStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		statuses []string
	}{
		{name: "each in-progress status polls again", statuses: []string{"Pending", "Running", "Cancelling", "Failed"}},
		{name: "an unknown status is an end status", statuses: []string{"Running", "Queued"}},
		{name: "an ended run answers at once", statuses: []string{"Succeeded"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var calls atomic.Int32

			s := newRunService(t, func(w http.ResponseWriter, _ *http.Request) {
				status := tt.statuses[calls.Add(1)-1]
				writeJSON(w, http.StatusOK, `{"name":"x","status":"`+status+`","tasks":[],"results":[]}`)
			})

			run, err := s.Wait(t.Context(), "x", time.Millisecond)
			require.NoError(t, err)
			assert.Equal(t, tt.statuses[len(tt.statuses)-1], run.Status)
			assert.Equal(t, int32(len(tt.statuses)), calls.Load())
		})
	}
}

func TestWait_StopsWhenTheContextEnds(t *testing.T) {
	t.Parallel()

	s := newRunService(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, `{"name":"x","status":"Running"}`)
	})

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()

	_, err := s.Wait(ctx, "x", time.Millisecond)
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

func TestWait_AnErrorEndsTheWait(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32

	s := newRunService(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		writeJSON(w, http.StatusNotFound,
			`{"error":{"code":"NOT_FOUND","reason":"pipelinerun_not_found","message":"no run"}}`)
	})

	_, err := s.Wait(t.Context(), "x", time.Millisecond)
	require.ErrorIs(t, err, ErrNotFound)
	assert.Equal(t, int32(1), calls.Load())
}

func TestLogs_SendsEachInputUnderItsContractName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		query LogsQuery
		want  url.Values
	}{
		{
			name:  "task only",
			query: LogsQuery{Task: "compile"},
			want:  url.Values{"namespace": {testNamespace}, "task": {"compile"}},
		},
		{
			name:  "every input",
			query: LogsQuery{Task: "compile", Step: "build", Lines: 25, Contains: "error"},
			want: url.Values{
				"namespace": {testNamespace}, "task": {"compile"}, "step": {"build"},
				"lines": {"25"}, "contains": {"error"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := newRunService(t, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, pathPipelineRuns+"/"+runName+"/logs", r.URL.Path)
				assert.Equal(t, tt.want, r.URL.Query())
				writeJSON(w, http.StatusOK, `{"state":"empty","totalLines":0}`)
			})

			_, err := s.Logs(t.Context(), runName, tt.query)
			require.NoError(t, err)
		})
	}
}

func TestLogs_EachStateDecodesAndEncodesAsTheAPIResponse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		body string
		want PipelineRunLogs
	}{
		{
			body: `{"state":"available","text":"a\n<b> & c","totalLines":3,"returnedLines":2,` +
				`"truncated":true,"stepFiltered":true,"matchedLines":2,"addedLater":"kept"}`,
			want: PipelineRunLogs{
				State: LogsAvailable, Text: "a\n<b> & c", TotalLines: 3, ReturnedLines: 2,
				Truncated: true, StepFiltered: true, MatchedLines: new(2),
			},
		},
		{
			body: `{"state":"notReady","reason":"notArchivedYet","retryAfterSeconds":2}`,
			want: PipelineRunLogs{State: LogsNotReady, Reason: LogsNotArchivedYet, RetryAfterSeconds: 2},
		},
		{
			body: `{"state":"unavailable","reason":"taskNotRun"}`,
			want: PipelineRunLogs{State: LogsUnavailable, Reason: LogsTaskNotRun},
		},
		{
			body: `{"state":"empty","totalLines":0}`,
			want: PipelineRunLogs{State: LogsEmpty},
		},
		{
			body: `{"state":"noMatch","searchedLines":120}`,
			want: PipelineRunLogs{State: LogsNoMatch, SearchedLines: 120},
		},
	}

	for _, tt := range tests {
		t.Run(tt.want.State, func(t *testing.T) {
			t.Parallel()

			s := newRunService(t, func(w http.ResponseWriter, _ *http.Request) {
				writeJSON(w, http.StatusOK, tt.body)
			})

			logs, err := s.Logs(t.Context(), runName, LogsQuery{Task: "compile"})
			require.NoError(t, err)

			got := *logs
			got.raw = nil
			assert.Equal(t, tt.want, got)

			out, err := json.Marshal(logs)
			require.NoError(t, err)
			assert.JSONEq(t, tt.body, string(out), "the JSON encoding is the API response, unknown fields included")
		})
	}
}

func TestLogs_TaskNotInTheRun(t *testing.T) {
	t.Parallel()

	const message = "The PipelineRun x has no Task y. The read call of the PipelineRun gives the Task names."

	s := newRunService(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusNotFound,
			`{"error":{"code":"NOT_FOUND","reason":"task_not_found","message":"`+message+`"}}`)
	})

	_, err := s.Logs(t.Context(), "x", LogsQuery{Task: "y"})
	require.ErrorIs(t, err, ErrNotFound)
	assert.Equal(t, message, err.Error())
}

func TestListAndLogs_APortalWithNoRouteForTheCall(t *testing.T) {
	t.Parallel()

	calls := map[string]func(*PipelineRunService) error{
		"list": func(s *PipelineRunService) error {
			_, err := s.List(t.Context(), PipelineRunQuery{})
			return err
		},
		"logs": func(s *PipelineRunService) error {
			_, err := s.Logs(t.Context(), "x", LogsQuery{Task: "y"})
			return err
		},
	}

	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			s := newRunService(t, func(w http.ResponseWriter, r *http.Request) {
				writeJSON(w, http.StatusNotFound, `{"message":"Route GET:/rest`+r.URL.Path+` not found",`+
					`"error":"Not Found","statusCode":404}`)
			})

			require.ErrorIs(t, call(s), ErrPortalUnsupported)
		})
	}
}

func TestPipelineRunStatus(t *testing.T) {
	t.Parallel()

	for _, in := range []string{"failed", "FAILED", "Failed"} {
		got, err := PipelineRunStatus("--status", in)
		require.NoError(t, err)
		assert.Equal(t, StatusFailed, got)
	}

	_, err := PipelineRunStatus("--status", "done")
	require.EqualError(t, err, "invalid --status=done; must be one of "+
		"Pending, Running, Cancelling, Succeeded, Failed, Timeout, Cancelled, Unknown")
}

func TestInProgress(t *testing.T) {
	t.Parallel()

	for _, s := range PipelineRunStatuses() {
		assert.Equal(t, slices.Contains([]string{"Pending", "Running", "Cancelling"}, s), InProgress(s), s)
	}

	assert.False(t, InProgress("Queued"), "an unknown status is an end status")
}

func readSpec(t *testing.T) map[string]any {
	t.Helper()

	var spec map[string]any
	require.NoError(t, json.Unmarshal(contractDocument, &spec))

	return spec
}

func specNode(t *testing.T, root any, keys ...string) any {
	t.Helper()

	node := root
	for i, k := range keys {
		m, ok := node.(map[string]any)
		require.True(t, ok, "spec path %s is not an object", strings.Join(keys[:i], "/"))

		node, ok = m[k]
		require.True(t, ok, "spec path %s is missing", strings.Join(keys[:i+1], "/"))
	}

	return node
}

func response200(t *testing.T, spec map[string]any, path, method string) map[string]any {
	t.Helper()

	return responseSchema(t, spec, path, method, "200")
}

func responseSchema(t *testing.T, spec map[string]any, path, method, status string) map[string]any {
	t.Helper()

	node := specNode(t, spec, "paths", path, method, "responses", status, "content", "application/json", "schema")

	return node.(map[string]any)
}

func properties(schema map[string]any) map[string]any {
	for _, key := range []string{"oneOf", "anyOf"} {
		members, ok := schema[key].([]any)
		if !ok {
			continue
		}

		all := map[string]any{}

		for _, m := range members {
			maps.Copy(all, properties(m.(map[string]any)))
		}

		return all
	}

	props, _ := schema["properties"].(map[string]any)

	return props
}

// jsonFields inlines embedded structs, as encoding/json does.
func jsonFields(typ reflect.Type) map[string]reflect.Type {
	fields := map[string]reflect.Type{}

	for f := range typ.Fields() {
		if !f.IsExported() {
			continue
		}

		if f.Anonymous {
			for k, v := range jsonFields(f.Type) {
				fields[k] = v
			}

			continue
		}

		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		fields[name] = f.Type
	}

	return fields
}

func assertFieldsMatch(t *testing.T, typ reflect.Type, schema map[string]any, where string) {
	t.Helper()

	props := properties(schema)
	fields := jsonFields(typ)

	assert.ElementsMatch(t, slices.Collect(mapKeys(props)), slices.Collect(mapKeys(fields)),
		"%s: JSON fields of %s differ from the contract", where, typ)

	for name, prop := range props {
		ft, ok := fields[name]
		if !ok {
			continue
		}

		p := prop.(map[string]any)
		for ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}

		switch {
		case p["type"] == "object" && p["properties"] != nil:
			assertFieldsMatch(t, ft, p, where+"."+name)
		case p["type"] == "array":
			if items, ok := p["items"].(map[string]any); ok && items["properties"] != nil {
				assertFieldsMatch(t, ft.Elem(), items, where+"."+name+"[]")
			}
		}
	}
}

func mapKeys[V any](m map[string]V) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

func TestTypes_MatchTheContractCopy(t *testing.T) {
	t.Parallel()

	spec := readSpec(t)

	assertFieldsMatch(t, reflect.TypeFor[PipelineRunPage](),
		response200(t, spec, "/v1/pipelineruns", "get"), "list")
	assertFieldsMatch(t, reflect.TypeFor[PipelineRunDetail](),
		response200(t, spec, "/v1/pipelineruns/{name}", "get"), "read")
	assertFieldsMatch(t, reflect.TypeFor[PipelineRunBasic](),
		specNode(t, spec, "components", "schemas", "PipelineRunBasic").(map[string]any), "basic")
	assertFieldsMatch(t, reflect.TypeFor[PipelineRunLogs](),
		response200(t, spec, "/v1/pipelineruns/{name}/logs", "get"), "logs")
	assertFieldsMatch(t, reflect.TypeFor[BranchFindPage](),
		response200(t, spec, "/v1/branches", "get"), "branch find")

	for call, path := range map[string]string{
		"build": "/v1/projects/{project}/branches/{branch}/builds",
		"start": "/v1/pipelineruns",
		"rerun": "/v1/pipelineruns/{name}/reruns",
	} {
		answer := responseSchema(t, spec, path, "post", "201")
		created := answer["oneOf"].([]any)[0].(map[string]any)
		assertFieldsMatch(t, reflect.TypeFor[PipelineRun](),
			specNode(t, created, "properties", "pipelineRun").(map[string]any), call+".pipelineRun")
	}
}

func TestStatuses_AreTheContractEnum(t *testing.T) {
	t.Parallel()

	spec := readSpec(t)
	params := specNode(t, spec, "paths", "/v1/pipelineruns", "get", "parameters").([]any)

	var enum []string

	for _, p := range params {
		param := p.(map[string]any)
		if param["name"] != "status" {
			continue
		}

		for _, v := range specNode(t, param, "schema", "enum").([]any) {
			enum = append(enum, v.(string))
		}
	}

	assert.Equal(t, enum, PipelineRunStatuses())
}

func TestStatuses_AreInTheResponseEnums(t *testing.T) {
	t.Parallel()

	for _, s := range PipelineRunStatuses() {
		assert.True(t, restapi.PipelineRunList200JSONResponseBodyItemsStatus(s).Valid(), "list: %s", s)
		assert.True(t, restapi.PipelineRunGet200JSONResponseBody0Status(s).Valid(), "get: %s", s)
		assert.True(t, restapi.PipelineRunBasicStatus(s).Valid(), "basic: %s", s)
	}
}

func TestCheckResponse_UntaggedErrorFallsBack(t *testing.T) {
	t.Parallel()

	err := checkResponse(http.StatusInternalServerError,
		[]byte(`{"error":{"code":"INTERNAL_SERVER_ERROR","message":"Internal Server Error"}}`))
	require.EqualError(t, err, `portal returned HTTP 500: Internal Server Error`)
}

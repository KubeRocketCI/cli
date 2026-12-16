package portal

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stopCall is one request of a stop.
type stopCall struct {
	method, path, body string
}

// stopServer answers each PATCH with the run of the path and the result
// results[name] gives, "stopping" when absent. It records each request in
// arrival order and fails the test on a request sent while another is in
// flight.
func stopServer(t *testing.T, namespace string, results map[string]string) (*PipelineRunService, func() []stopCall) {
	t.Helper()

	var (
		mu       sync.Mutex
		calls    []stopCall
		inFlight atomic.Int32
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if inFlight.Add(1) > 1 {
			t.Errorf("%s %s sent while another stop call is in flight", r.Method, r.URL.Path)
		}
		defer inFlight.Add(-1)

		raw, _ := io.ReadAll(r.Body)

		mu.Lock()
		calls = append(calls, stopCall{method: r.Method, path: r.URL.Path, body: string(raw)})
		mu.Unlock()

		time.Sleep(5 * time.Millisecond)

		name := strings.TrimPrefix(r.URL.Path, pathPipelineRuns+"/")
		result := results[name]

		if result == "" {
			result = `"result":"stopping"`
		}

		writeJSON(w, http.StatusOK, `{"namespace":"ns","name":"`+name+`",`+result+`}`)
	}))
	t.Cleanup(srv.Close)

	client, err := NewRestClient(srv.URL, 5*time.Second)
	require.NoError(t, err)

	return NewPipelineRunService(client, namespace), func() []stopCall {
		mu.Lock()
		defer mu.Unlock()

		return calls
	}
}

func TestStop_PatchesEachRunInTheNamespaceOrWithNone(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		namespace string
		want      string
	}{
		"no namespace": {"", `{"state":"stopped"}`},
		"namespace":    {"team-b", `{"state":"stopped","namespace":"team-b"}`},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			s, calls := stopServer(t, tt.namespace, nil)

			_, err := s.Stop(t.Context(), []string{"a", "b.c"})
			require.NoError(t, err)

			got := calls()
			require.Len(t, got, 2)

			paths := make([]string, 0, len(got))

			for _, c := range got {
				assert.Equal(t, http.MethodPatch, c.method)
				assert.JSONEq(t, tt.want, c.body)

				paths = append(paths, c.path)
			}

			assert.Equal(t, []string{pathPipelineRuns + "/a", pathPipelineRuns + "/b.c"}, paths)
		})
	}
}

func TestStop_ResultsInNameOrderWithARepeatedNameOnce(t *testing.T) {
	t.Parallel()

	s, calls := stopServer(t, "", map[string]string{
		"b": `"result":"skipped","reason":"already_done"`,
		"c": `"result":"failed","reason":"forbidden"`,
	})

	answer, err := s.Stop(t.Context(), []string{"c", "a", "b", "a", "c"})
	require.NoError(t, err)

	paths := make([]string, 0, 3)
	for _, c := range calls() {
		paths = append(paths, c.path)
	}

	assert.Equal(t, []string{pathPipelineRuns + "/c", pathPipelineRuns + "/a", pathPipelineRuns + "/b"}, paths,
		"one call per name, in the order of the names")

	got := make([]string, 0, len(answer.Results))

	for _, r := range answer.Results {
		got = append(got, strings.Join([]string{r.Namespace, r.Name, r.Result, r.Reason}, " "))
	}

	assert.Equal(t, []string{"ns c failed forbidden", "ns a stopping ", "ns b skipped already_done"}, got)
	assert.Equal(t, PipelineRunStopSummary{Stopping: 1, Skipped: 1, Failed: 1}, answer.Summary)
}

func TestStop_EncodesEachResultAsTheAPIAnswerAndTheSummary(t *testing.T) {
	t.Parallel()

	s, _ := stopServer(t, "", map[string]string{
		"b": `"result":"failed","reason":"forbidden","addedLater":1`,
	})

	answer, err := s.Stop(t.Context(), []string{"a", "b"})
	require.NoError(t, err)

	out, err := json.Marshal(answer)
	require.NoError(t, err)
	assert.JSONEq(t, `{"results":[`+
		`{"namespace":"ns","name":"a","result":"stopping"},`+
		`{"namespace":"ns","name":"b","result":"failed","reason":"forbidden","addedLater":1}],`+
		`"summary":{"stopping":1,"skipped":0,"failed":1}}`, string(out),
		"each result is the API answer, unknown fields included")
}

// stopSecondAnswers answers the PATCH of "b" with status and body, every
// other run with stopping. It records the paths in order.
func stopSecondAnswers(t *testing.T, status int, body, contentType string) (*PipelineRunService, *[]string) {
	t.Helper()

	var paths []string

	s := newRunService(t, func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		name := strings.TrimPrefix(r.URL.Path, pathPipelineRuns+"/")

		if name != "b" {
			writeJSON(w, http.StatusOK, `{"namespace":"ns","name":"`+name+`","result":"stopping"}`)

			return
		}

		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	})

	return s, &paths
}

func TestStop_AnErrorAnswerOfOneRunIsItsFailedResult(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		status      int
		body        string
		contentType string
	}{
		"internal server error": {http.StatusInternalServerError, `portal exploded`, "text/plain"},
		"bad request": {http.StatusBadRequest,
			`{"error":{"code":"BAD_REQUEST","reason":"invalid_input","message":"The input is not valid."}}`,
			"application/json"},
		"forbidden":         {http.StatusForbidden, `{"error":{"code":"FORBIDDEN"}}`, "application/json"},
		"not found":         {http.StatusNotFound, `{"error":{"code":"NOT_FOUND"}}`, "application/json"},
		"bad gateway":       {http.StatusBadGateway, `bad gateway`, "text/html"},
		"unexpected status": {http.StatusTeapot, ``, "text/plain"},
		"web page":          {http.StatusOK, `<html></html>`, "text/html"},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			s, paths := stopSecondAnswers(t, tt.status, tt.body, tt.contentType)

			answer, err := s.Stop(t.Context(), []string{"a", "b", "c"})
			require.NoError(t, err)

			assert.Equal(t, []string{pathPipelineRuns + "/a", pathPipelineRuns + "/b", pathPipelineRuns + "/c"},
				*paths, "the loop goes on after the error answer")

			out, err := json.Marshal(answer)
			require.NoError(t, err)
			assert.JSONEq(t, `{"results":[`+
				`{"namespace":"ns","name":"a","result":"stopping"},`+
				`{"namespace":"ns","name":"b","result":"failed","reason":"error"},`+
				`{"namespace":"ns","name":"c","result":"stopping"}],`+
				`"summary":{"stopping":2,"skipped":0,"failed":1}}`, string(out))
		})
	}
}

func TestStop_AMissingRouteEndsTheCommand(t *testing.T) {
	t.Parallel()

	s, paths := stopSecondAnswers(t, http.StatusNotFound, fastifyRouteMissing, "application/json")

	answer, err := s.Stop(t.Context(), []string{"a", "b", "c"})
	require.ErrorIs(t, err, ErrPortalUnsupported)
	assert.Nil(t, answer)
	assert.Equal(t, []string{pathPipelineRuns + "/a", pathPipelineRuns + "/b"}, *paths, "no call after the missing route")
}

func TestStop_ANoAnswerOfOneRunEndsTheCommand(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		timeout time.Duration
		serve   func(t *testing.T, w http.ResponseWriter, r *http.Request)
	}{
		"connection closed": {
			timeout: 5 * time.Second,
			serve: func(t *testing.T, w http.ResponseWriter, _ *http.Request) {
				t.Helper()

				hj, ok := w.(http.Hijacker)
				require.True(t, ok)

				conn, _, err := hj.Hijack()
				require.NoError(t, err)
				_ = conn.Close()
			},
		},
		"timeout": {
			timeout: 100 * time.Millisecond,
			serve: func(_ *testing.T, _ http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				<-r.Context().Done()
			},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var (
				mu    sync.Mutex
				paths []string
			)

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				paths = append(paths, r.URL.Path)
				mu.Unlock()

				runName := strings.TrimPrefix(r.URL.Path, pathPipelineRuns+"/")
				if runName == "b" {
					tt.serve(t, w, r)

					return
				}

				writeJSON(w, http.StatusOK, `{"namespace":"ns","name":"`+runName+`","result":"stopping"}`)
			}))
			t.Cleanup(srv.Close)

			client, err := NewRestClient(srv.URL, tt.timeout)
			require.NoError(t, err)

			answer, err := NewPipelineRunService(client, "team-b").Stop(t.Context(), []string{"a", "b", "c"})
			require.Error(t, err)
			require.NotErrorIs(t, err, ErrUnauthorized)
			assert.Contains(t, err.Error(), `"b"`)
			assert.Nil(t, answer)

			mu.Lock()
			defer mu.Unlock()

			assert.Equal(t, []string{pathPipelineRuns + "/a", pathPipelineRuns + "/b"}, paths, "no call after the lost answer")
		})
	}
}

func TestStop_UnauthorizedEndsTheCommand(t *testing.T) {
	t.Parallel()

	s, paths := stopSecondAnswers(t, http.StatusUnauthorized, `{"error":{"code":"UNAUTHORIZED"}}`, "application/json")

	answer, err := s.Stop(t.Context(), []string{"a", "b", "c"})
	require.ErrorIs(t, err, ErrUnauthorized)
	assert.Nil(t, answer)
	assert.Equal(t, []string{pathPipelineRuns + "/a", pathPipelineRuns + "/b"}, *paths, "no call after the 401")
}

func TestStop_ACancelledContextEndsTheCommand(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())

	s := newRunService(t, func(w http.ResponseWriter, r *http.Request) {
		cancel()

		writeJSON(w, http.StatusOK, `{"namespace":"ns","name":"a","result":"stopping"}`)
	})

	answer, err := s.Stop(ctx, []string{"a", "b"})
	require.ErrorIs(t, err, context.Canceled)
	assert.Nil(t, answer)
}

func TestStop_TypesAndResultsMatchTheContractCopy(t *testing.T) {
	t.Parallel()

	spec := readSpec(t)
	answer := response200(t, spec, "/v1/pipelineruns/{name}", "patch")

	assertFieldsMatch(t, reflect.TypeFor[PipelineRunStopResult](), answer, "stop")

	enum := specNode(t, answer, "properties", "result", "enum").([]any)
	results := make([]string, 0, len(enum))

	for _, v := range enum {
		results = append(results, v.(string))
	}

	assert.Equal(t, []string{StopResultStopping, StopResultSkipped, StopResultFailed}, results)
}

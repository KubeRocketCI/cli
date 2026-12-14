package portal

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStop_SendsEachNameInTheNamespaceOrWithNone(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		namespace string
		want      string
	}{
		"no namespace": {"", `{"runs":[{"name":"a"},{"name":"b"}]}`},
		"namespace":    {"team-b", `{"runs":[{"name":"a","namespace":"team-b"},{"name":"b","namespace":"team-b"}]}`},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var method, path, body string

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				raw, _ := io.ReadAll(r.Body)
				method, path, body = r.Method, r.URL.Path, string(raw)

				writeJSON(w, http.StatusOK, `{"results":[],"summary":{"stopping":0,"skipped":0,"failed":0}}`)
			}))
			t.Cleanup(srv.Close)

			client, err := NewRestClient(srv.URL, 5*time.Second)
			require.NoError(t, err)

			_, err = NewPipelineRunService(client, tt.namespace).Stop(t.Context(), []string{"a", "b"})
			require.NoError(t, err)

			assert.Equal(t, http.MethodPost, method)
			assert.Equal(t, pathPipelineRuns+"/stop", path)
			assert.JSONEq(t, tt.want, body)
		})
	}
}

func TestStop_DecodesAndEncodesAsTheAPIResponse(t *testing.T) {
	t.Parallel()

	const body = `{"results":[{"namespace":"ns","name":"a","result":"stopping"},` +
		`{"namespace":"ns","name":"b","result":"failed","reason":"forbidden","addedLater":1}],` +
		`"summary":{"stopping":1,"skipped":0,"failed":1}}`

	s := newRunService(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, body)
	})

	answer, err := s.Stop(t.Context(), []string{"a", "b"})
	require.NoError(t, err)

	assert.Equal(t, []PipelineRunStopResult{
		{Namespace: "ns", Name: "a", Result: StopResultStopping},
		{Namespace: "ns", Name: "b", Result: StopResultFailed, Reason: "forbidden"},
	}, answer.Results)
	assert.Equal(t, PipelineRunStopSummary{Stopping: 1, Failed: 1}, answer.Summary)

	out, err := json.Marshal(answer)
	require.NoError(t, err)
	assert.JSONEq(t, body, string(out), "the JSON encoding is the API response, unknown fields included")
}

func TestStop_TooManyRunsIsTheAPIMessage(t *testing.T) {
	t.Parallel()

	const message = "The input is not valid. `runs` must have 100 or fewer items."

	s := newRunService(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusBadRequest,
			`{"error":{"code":"BAD_REQUEST","reason":"invalid_input","message":"`+message+`"}}`)
	})

	_, err := s.Stop(t.Context(), []string{"a"})
	require.ErrorIs(t, err, ErrPlatformReject)
	assert.Equal(t, message, err.Error())
}

func TestStop_TypesAndResultsMatchTheContractCopy(t *testing.T) {
	t.Parallel()

	spec := readSpec(t)
	answer := response200(t, spec, "/v1/pipelineruns/stop", "post")

	assertFieldsMatch(t, reflect.TypeFor[PipelineRunStop](), answer, "stop")

	enum := specNode(t, answer, "properties", "results", "items", "properties", "result", "enum").([]any)
	results := make([]string, 0, len(enum))

	for _, v := range enum {
		results = append(results, v.(string))
	}

	assert.Equal(t, []string{StopResultStopping, StopResultSkipped, StopResultFailed}, results)
}

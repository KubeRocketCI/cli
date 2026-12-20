package portal

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const pathBranchFind = "/v1/branches"

const findBranchRun = `{
  "name": "build-my-app-main-a1b2c", "namespace": "ns", "project": "my-app", "branch": "main",
  "changeNumber": null, "type": "build", "deployment": null, "environment": null, "status": "Succeeded",
  "message": null, "startTime": "2026-01-02T10:00:00Z", "completionTime": "2026-01-02T10:05:00Z",
  "commitSha": "0123456789abcdef0123456789abcdef01234567", "gitTag": "main-20260102-100000", "rerunOf": null,
  "portalUrl": "https://portal.example.com/c/in-cluster/cicd/pipelineruns/ns/build-my-app-main-a1b2c",
  "failureCause": null
}`

const findBranchFailedRun = `{
  "name": "build-my-lib-main-d3e4f", "namespace": "ns", "project": "my-lib", "branch": "main",
  "changeNumber": null, "type": "build", "deployment": null, "environment": null, "status": "Failed",
  "message": "Tasks Completed: 2 (Failed: 1, Cancelled 0), Skipped: 1", "startTime": "2026-01-02T10:00:00Z",
  "completionTime": "2026-01-02T10:01:00Z", "commitSha": null, "gitTag": null, "rerunOf": null,
  "portalUrl": null,
  "failureCause": {"task": "compile", "step": "build", "excerpt": null}
}`

func findBranchItem(project, lastBuildRun string) string {
	return `{
  "name": "main", "project": "` + project + `", "default": true, "release": false, "version": null,
  "buildPipeline": "my-build", "reviewPipeline": "my-review", "securityPipeline": null,
  "lastSuccessfulBuild": null, "status": "created", "message": null, "available": true, "stale": false,
  "portalUrl": "https://portal.example.com/c/in-cluster/projects/ns/` + project + `?tab=branches",
  "lastBuildRun": ` + lastBuildRun + `
}`
}

var findBranchPage = `{
  "items": [` + findBranchItem("my-app", findBranchRun) + `,` +
	findBranchItem("my-lib", findBranchFailedRun) + `,` +
	findBranchItem("my-tool", "null") + `],
  "nextCursor": "c2",
  "archive": "ready"
}`

func newBranchFindService(t *testing.T, handler http.HandlerFunc) *BranchService {
	t.Helper()

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	client, err := NewRestClient(srv.URL, 5*time.Second)
	require.NoError(t, err)

	return NewBranchService(client, testNamespace)
}

func TestBranchFind_SendsTheNameAndThePageUnderTheirContractNames(t *testing.T) {
	t.Parallel()

	limit := 5

	tests := []struct {
		name  string
		git   string
		query PageQuery
		want  url.Values
	}{
		{
			name: "the name and the namespace",
			git:  "main",
			want: url.Values{"name": {"main"}, "namespace": {testNamespace}},
		},
		{
			name:  "a slash in the name, the limit and the cursor",
			git:   "feature/team/x",
			query: PageQuery{Limit: &limit, Cursor: "c1"},
			want: url.Values{
				"name": {"feature/team/x"}, "namespace": {testNamespace}, "limit": {"5"}, "cursor": {"c1"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var calls int

			s := newBranchFindService(t, func(w http.ResponseWriter, r *http.Request) {
				calls++

				assert.Equal(t, http.MethodGet, r.Method)
				assert.Equal(t, pathBranchFind, r.URL.Path)
				assert.Equal(t, tt.want, r.URL.Query())
				writeJSON(w, http.StatusOK, `{"items":[],"nextCursor":null,"archive":"ready"}`)
			})

			_, err := s.Find(t.Context(), tt.git, tt.query)
			require.NoError(t, err)
			assert.Equal(t, 1, calls, "one API call")
		})
	}
}

func TestBranchFind_DecodesTheBranchAndTheLastBuildRunAsObjectAndAsNull(t *testing.T) {
	t.Parallel()

	s := newBranchFindService(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, findBranchPage)
	})

	page, err := s.Find(t.Context(), "main", PageQuery{})
	require.NoError(t, err)

	require.Len(t, page.Items, 3)
	assert.Equal(t, "c2", *page.NextCursor)
	assert.Equal(t, ArchiveReady, page.Archive)

	built := page.Items[0]
	assert.Equal(t, "my-app", built.Project)
	assert.Equal(t, "main", built.Name)
	assert.True(t, built.Available)
	require.NotNil(t, built.LastBuildRun)
	assert.Equal(t, "build-my-app-main-a1b2c", built.LastBuildRun.Name)
	assert.Equal(t, StatusSucceeded, built.LastBuildRun.Status)
	assert.Equal(t, "0123456789abcdef0123456789abcdef01234567", *built.LastBuildRun.CommitSHA)
	assert.Equal(t, "main-20260102-100000", *built.LastBuildRun.GitTag)
	assert.Nil(t, built.LastBuildRun.FailureCause, "failureCause null")

	failed := page.Items[1].LastBuildRun
	require.NotNil(t, failed)
	assert.Equal(t, StatusFailed, failed.Status)
	assert.Nil(t, failed.CommitSHA)
	assert.Nil(t, failed.GitTag)
	require.NotNil(t, failed.FailureCause, "failureCause object")
	assert.Equal(t, FailureCause{Task: "compile", Step: new("build")}, *failed.FailureCause)

	assert.Nil(t, page.Items[2].LastBuildRun, "lastBuildRun null")
}

func TestBranchFind_EncodesTheAnswerAsDecodedWithFieldsOfANewerContract(t *testing.T) {
	t.Parallel()

	item := `{"name":"main","project":"my-app","default":true,"release":false,"version":null,` +
		`"buildPipeline":null,"reviewPipeline":null,"securityPipeline":null,"lastSuccessfulBuild":null,` +
		`"status":"created","message":null,"available":true,"stale":false,"portalUrl":null,` +
		`"lastBuildRun":null,"addedLater":{"x":1}}`
	body := `{"items":[` + item + `],"nextCursor":null,"archive":"ready","addedToo":1}`

	s := newBranchFindService(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, body)
	})

	page, err := s.Find(t.Context(), "main", PageQuery{})
	require.NoError(t, err)

	assert.JSONEq(t, body, mustMarshal(t, page))
	assert.JSONEq(t, item, mustMarshal(t, page.Items[0]))
}

func mustMarshal(t *testing.T, v any) string {
	t.Helper()

	b, err := json.Marshal(v)
	require.NoError(t, err)

	return string(b)
}

func TestBranchFind_EncodesAValueThatWasNotDecodedWithTheLastBuildRun(t *testing.T) {
	t.Parallel()

	run := PipelineRunBasic{Name: "build-my-app-main-a1b2c", Status: StatusRunning}
	item := FoundBranch{Branch: Branch{Name: "main", Project: "my-app"}, LastBuildRun: &run}

	assert.JSONEq(t, `{"name":"main","project":"my-app","default":false,"release":false,"version":null,`+
		`"buildPipeline":null,"reviewPipeline":null,"securityPipeline":null,"lastSuccessfulBuild":null,`+
		`"status":null,"message":null,"available":false,"stale":null,"portalUrl":null,`+
		`"lastBuildRun":{"name":"build-my-app-main-a1b2c","namespace":"","project":null,"branch":null,`+
		`"changeNumber":null,"type":null,"deployment":null,"environment":null,"status":"Running","message":null,`+
		`"startTime":null,"completionTime":null,"commitSha":null,"gitTag":null,"rerunOf":null,"portalUrl":null,`+
		`"failureCause":null}}`, mustMarshal(t, item))
}

func TestBranchFind_ErrorAnswers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		status  int
		body    string
		wantErr string
		wantIs  error
	}{
		{
			name:   "invalid input shows the Portal message",
			status: http.StatusBadRequest,
			body: `{"error":{"code":"BAD_REQUEST","reason":"invalid_input",` +
				`"message":"The input is not valid. ` + "`cursor`" + ` is not the nextCursor of a list with the same filters."}}`,
			wantErr: "The input is not valid. `cursor` is not the nextCursor of a list with the same filters.",
			wantIs:  ErrPlatformReject,
		},
		{
			name:   "no permission shows the Portal message",
			status: http.StatusForbidden,
			body: `{"error":{"code":"FORBIDDEN","reason":"permission_denied",` +
				`"message":"The Caller has no permission to list Projects in the namespace ns."}}`,
			wantErr: "The Caller has no permission to list Projects in the namespace ns.",
			wantIs:  ErrPermissionDenied,
		},
		{
			name:    "no token",
			status:  http.StatusUnauthorized,
			body:    `{"error":{"code":"UNAUTHORIZED","reason":"unauthenticated","message":"The request has no token."}}`,
			wantErr: ErrUnauthorized.Error(),
			wantIs:  ErrUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := newBranchFindService(t, func(w http.ResponseWriter, _ *http.Request) {
				writeJSON(w, tt.status, tt.body)
			})

			page, err := s.Find(t.Context(), "main", PageQuery{})
			require.Error(t, err)
			assert.Nil(t, page)
			assert.EqualError(t, err, tt.wantErr)
			assert.ErrorIs(t, err, tt.wantIs)
		})
	}
}

func TestBranchFind_RefusesAnAnswerThatIsNotJSON(t *testing.T) {
	t.Parallel()

	s := newBranchFindService(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html></html>"))
	})

	_, err := s.Find(t.Context(), "main", PageQuery{})
	require.ErrorIs(t, err, ErrUnexpectedResponse)
}

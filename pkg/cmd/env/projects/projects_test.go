package projects

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/KubeRocketCI/cli/pkg/cmd/env/internal/envtestutil"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/cmdtest"
)

var newFactory = cmdtest.NewFactory

const (
	routePath = "/v1/deployments/my-pipeline/environments/dev/projects"

	deployedRow = `{"project":"my-api","deployed":true,"deployedVersion":"1.4.0","health":"Healthy","sync":"Synced",
	  "customValues":true,"imageDigest":"sha256:0123456789abcdef","versionSource":{"branch":"main"},
	  "latestVersion":"1.5.0","stableVersion":"1.3.0","operation":null,"conditions":[],
	  "ingressUrls":["https://my-api.example.com"],"argocdUrl":"/applications/my-pipeline-dev-my-api",
	  "deployedAt":"2026-01-02T09:00:30Z"}`

	neverDeployedRow = `{"project":"my-app","deployed":false,"deployedVersion":null,"health":null,"sync":null,
	  "customValues":false,"imageDigest":null,"versionSource":{"branch":"main"},"latestVersion":"0.1.0",
	  "stableVersion":null,"operation":null,"conditions":[],"ingressUrls":[],"argocdUrl":null,"deployedAt":null}`

	promotedRow = `{"project":"my-lib","deployed":true,"deployedVersion":"2.0.0","health":"Degraded","sync":"OutOfSync",
	  "customValues":false,"imageDigest":null,"versionSource":{"environment":"qa"},"latestVersion":"2.0.0",
	  "stableVersion":null,
	  "operation":{"phase":"Failed","message":"one or more objects failed to apply","startedAt":null,"finishedAt":null},
	  "conditions":[{"type":"SyncError","message":"apply failed","lastTransitionTime":null}],
	  "ingressUrls":[],"argocdUrl":null,"deployedAt":null}`

	rowsAnswer = `{"items":[` + deployedRow + `,` + neverDeployedRow + `,` + promotedRow + `]}`
)

type recordingPortal struct {
	status   int
	body     string
	mu       sync.Mutex
	requests []string
}

func (p *recordingPortal) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	p.requests = append(p.requests, r.Method+" "+r.URL.RequestURI())
	p.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(p.status)
	_, _ = w.Write([]byte(p.body))
}

func runProjects(t *testing.T, p *recordingPortal, args ...string) (stdout string, err error) {
	t.Helper()

	f, out := cmdtest.NewPortalFactory(t, p)
	err = cmdtest.Execute(NewCmdProjects, f, append([]string{"my-pipeline", "dev"}, args...))

	return out.String(), err
}

func TestProjects_RejectsInvalidInput(t *testing.T) {
	t.Parallel()

	envtestutil.CheckInvalidTarget(t, NewCmdProjects)
}

func TestProjects_AcceptsValidArgs(t *testing.T) {
	t.Parallel()

	called := false

	cmd := NewCmdProjects(newFactory(), func(opts *ProjectsOptions) error {
		called = true

		if opts.Deployment != "my-pipeline" {
			t.Errorf("Deployment = %q", opts.Deployment)
		}

		if opts.Env != "prod" {
			t.Errorf("Env = %q", opts.Env)
		}

		return nil
	})

	cmd.SetArgs([]string{"my-pipeline", "prod", "-o", "json"})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute error: %v", err)
	}

	if !called {
		t.Error("runF was not invoked")
	}
}

func TestProjects_HelpDescribesTheDeployedState(t *testing.T) {
	t.Parallel()

	cmd := NewCmdProjects(newFactory(), nil)

	assert.Contains(t, cmd.Long, "deployed state")
	assert.NotContains(t, cmd.Long, "Show the projects that a deployment registers")
}

func TestProjectsRun_JSONIsTheRowsOfTheRouteInOneCall(t *testing.T) {
	t.Parallel()

	p := &recordingPortal{status: http.StatusOK, body: rowsAnswer}

	stdout, err := runProjects(t, p, "-o", "json")
	require.NoError(t, err)

	assert.Equal(t, []string{"GET " + routePath + "?namespace=ns"}, p.requests, "one call, no resources route")

	var rows struct {
		Items json.RawMessage `json:"items"`
	}
	require.NoError(t, json.Unmarshal([]byte(rowsAnswer), &rows))
	assert.JSONEq(t, `{"schemaVersion":"1","data":{"projects":`+string(rows.Items)+`}}`, stdout)
}

func TestProjectsRun_JSONNeverDeployedProjectHasNoVersion(t *testing.T) {
	t.Parallel()

	p := &recordingPortal{status: http.StatusOK, body: `{"items":[` + neverDeployedRow + `]}`}

	stdout, err := runProjects(t, p, "-o", "json")
	require.NoError(t, err)

	var out struct {
		Data struct {
			Projects []map[string]any `json:"projects"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal([]byte(stdout), &out))
	require.Len(t, out.Data.Projects, 1)

	row := out.Data.Projects[0]
	assert.Equal(t, false, row["deployed"])
	assert.Nil(t, row["deployedVersion"])
	assert.NotContains(t, stdout, "NaN")

	for _, gone := range []string{"name", "status", "version", "imageTag", "valuesOverride"} {
		assert.NotContains(t, row, gone)
	}
}

func TestProjectsRun_TableShowsTheDeployedStateOfEachProject(t *testing.T) {
	t.Parallel()

	p := &recordingPortal{status: http.StatusOK, body: rowsAnswer}

	stdout, err := runProjects(t, p)
	require.NoError(t, err)

	want := `Projects (3):
PROJECT   DEPLOYED_VERSION   HEALTH     SYNC        LATEST   STABLE
my-api    1.4.0              Healthy    Synced      1.5.0    1.3.0
my-app    -                  -          -           0.1.0    -
my-lib    2.0.0              Degraded   OutOfSync   2.0.0    -

Conditions (2):
  - my-lib: SyncError: apply failed
  - my-lib: operation Failed: one or more objects failed to apply
`
	assert.Equal(t, want, stdout)
}

func TestProjectsRun_TableWithoutProjects(t *testing.T) {
	t.Parallel()

	p := &recordingPortal{status: http.StatusOK, body: `{"items":[]}`}

	stdout, err := runProjects(t, p)
	require.NoError(t, err)
	assert.Equal(t, "Projects (0):\n  (none)\n", stdout)
}

func TestProjectsRun_TableHidesASucceededOperation(t *testing.T) {
	t.Parallel()

	row := strings.Replace(promotedRow,
		`"operation":{"phase":"Failed","message":"one or more objects failed to apply","startedAt":null,"finishedAt":null},
	  "conditions":[{"type":"SyncError","message":"apply failed","lastTransitionTime":null}]`,
		`"operation":{"phase":"Succeeded","message":null,"startedAt":null,"finishedAt":null},"conditions":[]`, 1)
	require.NotEqual(t, promotedRow, row)

	p := &recordingPortal{status: http.StatusOK, body: `{"items":[` + row + `]}`}

	stdout, err := runProjects(t, p)
	require.NoError(t, err)
	assert.NotContains(t, stdout, "Conditions")
}

func TestProjectsRun_ErrorsKeepThePortalMessage(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		status int
		body   string
		want   string
	}{
		"deployment not found": {
			http.StatusNotFound,
			`{"error":{"code":"NOT_FOUND","reason":"deployment_not_found","message":"The namespace ns has no Deployment my-pipeline."}}`,
			"The namespace ns has no Deployment my-pipeline.",
		},
		"environment not found": {
			http.StatusNotFound,
			`{"error":{"code":"NOT_FOUND","reason":"environment_not_found","message":"The Deployment my-pipeline has no Environment dev."}}`,
			"The Deployment my-pipeline has no Environment dev.",
		},
		"not found without a reason": {
			http.StatusNotFound,
			`{"error":{"code":"NOT_FOUND","message":"Not Found"}}`,
			`environment "dev" not found in deployment "my-pipeline"`,
		},
		"permission denied": {
			http.StatusForbidden,
			`{"error":{"code":"FORBIDDEN","reason":"permission_denied","message":"The Caller has no permission to get Deployments in the namespace ns."}}`,
			"The Caller has no permission to get Deployments in the namespace ns.",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cmdtest.CheckErrorOutput(t, NewCmdProjects, cmdtest.PortalReply(tc.status, tc.body),
				[]string{"my-pipeline", "dev"}, tc.want)
		})
	}
}

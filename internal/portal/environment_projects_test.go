package portal

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/KubeRocketCI/cli/internal/ptr"
)

const projectsAnswer = `{"items":[
  {"project":"my-api","deployed":true,"deployedVersion":"1.4.0","health":"Healthy","sync":"Synced",
   "customValues":true,"imageDigest":"sha256:0123","versionSource":{"branch":"main"},
   "latestVersion":"1.5.0","stableVersion":"1.3.0",
   "operation":{"phase":"Failed","message":"apply failed","startedAt":"2026-01-02T09:00:00Z","finishedAt":null},
   "conditions":[{"type":"SyncError","message":"apply failed","lastTransitionTime":null}],
   "ingressUrls":["https://my-api.example.com"],"argocdUrl":"/applications/my-pipeline-dev-my-api",
   "deployedAt":"2026-01-02T09:00:30Z","next":1},
  {"project":"my-app","deployed":false,"deployedVersion":null,"health":null,"sync":null,
   "customValues":false,"imageDigest":null,"versionSource":null,"latestVersion":null,"stableVersion":null,
   "operation":null,"conditions":[],"ingressUrls":[],"argocdUrl":null,"deployedAt":null},
  {"project":"my-lib","deployed":true,"deployedVersion":"2.0.0","health":"Progressing","sync":"OutOfSync",
   "customValues":false,"imageDigest":null,"versionSource":{"environment":"dev"},
   "latestVersion":"2.0.0","stableVersion":null,
   "operation":{"phase":null,"message":null,"startedAt":null,"finishedAt":null},
   "conditions":[],"ingressUrls":[],"argocdUrl":null,"deployedAt":null}
]}`

func environmentProjectsService(t *testing.T, requests *[]string, status int, body string) *EnvironmentService {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*requests = append(*requests, r.Method+" "+r.URL.RequestURI())

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)

	client, err := NewRestClient(srv.URL, 5*time.Second)
	require.NoError(t, err)

	return NewEnvironmentService(client, "ns")
}

func TestEnvironmentProjects_ReadsTheDeployedStateWithOneCall(t *testing.T) {
	t.Parallel()

	var requests []string

	svc := environmentProjectsService(t, &requests, http.StatusOK, projectsAnswer)

	payload, err := svc.Projects(context.Background(), "my-pipeline", "dev")
	require.NoError(t, err)

	assert.Equal(t, []string{"GET /v1/deployments/my-pipeline/environments/dev/projects?namespace=ns"}, requests)
	require.Len(t, payload.Projects, 3)

	deployed := payload.Projects[0]
	assert.Equal(t, "my-api", deployed.Project)
	assert.True(t, deployed.Deployed)
	assert.Equal(t, ptr.To("1.4.0"), deployed.DeployedVersion)
	assert.Equal(t, ptr.To("Healthy"), deployed.Health)
	assert.Equal(t, ptr.To("Synced"), deployed.Sync)
	assert.True(t, deployed.CustomValues)
	assert.Equal(t, ptr.To("sha256:0123"), deployed.ImageDigest)
	assert.Equal(t, ptr.To("1.5.0"), deployed.LatestVersion)
	assert.Equal(t, ptr.To("1.3.0"), deployed.StableVersion)
	assert.Equal(t, &EnvProjectVersionSource{Branch: ptr.To("main")}, deployed.VersionSource)
	assert.Equal(t, &EnvProjectOperation{
		Phase: ptr.To("Failed"), Message: ptr.To("apply failed"), StartedAt: ptr.To("2026-01-02T09:00:00Z"),
	}, deployed.Operation)
	assert.Equal(t, []AppCondition{{Type: "SyncError", Message: "apply failed"}}, deployed.Conditions)
	assert.Equal(t, []string{"https://my-api.example.com"}, deployed.IngressURLs)
	assert.Equal(t, ptr.To("/applications/my-pipeline-dev-my-api"), deployed.ArgocdURL)
	assert.Equal(t, ptr.To("2026-01-02T09:00:30Z"), deployed.DeployedAt)

	never := payload.Projects[1]
	assert.Equal(t, "my-app", never.Project)
	assert.False(t, never.Deployed)
	assert.Nil(t, never.DeployedVersion)
	assert.Nil(t, never.Health)
	assert.Nil(t, never.Sync)
	assert.Nil(t, never.VersionSource)
	assert.Nil(t, never.Operation)
	assert.Empty(t, never.Conditions)
	assert.Empty(t, never.IngressURLs)

	promoted := payload.Projects[2]
	assert.Equal(t, &EnvProjectVersionSource{Environment: ptr.To("dev")}, promoted.VersionSource)
	assert.Equal(t, &EnvProjectOperation{}, promoted.Operation)
}

func TestEnvironmentProjects_EncodesTheRowsAsTheRouteAnswersThem(t *testing.T) {
	t.Parallel()

	var requests []string

	svc := environmentProjectsService(t, &requests, http.StatusOK, projectsAnswer)

	payload, err := svc.Projects(context.Background(), "my-pipeline", "dev")
	require.NoError(t, err)

	out, err := json.Marshal(payload)
	require.NoError(t, err)

	var want struct {
		Items json.RawMessage `json:"items"`
	}
	require.NoError(t, json.Unmarshal([]byte(projectsAnswer), &want))
	assert.JSONEq(t, `{"projects":`+string(want.Items)+`}`, string(out))
}

func TestEnvironmentProjects_GeneratedClientDecodesTheNullableObjects(t *testing.T) {
	t.Parallel()

	var requests []string

	svc := environmentProjectsService(t, &requests, http.StatusOK, projectsAnswer)

	resp, err := svc.client.EnvironmentProjectsWithResponse(context.Background(), "my-pipeline", "dev", nil)
	require.NoError(t, err)
	require.NotNil(t, resp.JSON200)
	require.Len(t, resp.JSON200.Items, 3)

	deployed, never, promoted := resp.JSON200.Items[0], resp.JSON200.Items[1], resp.JSON200.Items[2]

	operation, err := deployed.Operation.Get()
	require.NoError(t, err)

	phase, err := operation.Phase.Get()
	require.NoError(t, err)
	assert.Equal(t, "Failed", phase)
	assert.True(t, operation.FinishedAt.IsNull())

	source, err := deployed.VersionSource.Get()
	require.NoError(t, err)
	assert.Equal(t, ptr.To("main"), source.Branch)
	assert.Nil(t, source.Environment)

	assert.True(t, never.Operation.IsNull())
	assert.True(t, never.VersionSource.IsNull())

	source, err = promoted.VersionSource.Get()
	require.NoError(t, err)
	assert.Equal(t, ptr.To("dev"), source.Environment)
	assert.Nil(t, source.Branch)
}

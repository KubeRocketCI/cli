package portal

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/KubeRocketCI/cli/internal/portal/restapi"
)

func TestNewK8sResourceConfig_APIVersion(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		rc   restapi.K8sListJSONBody
		want string
	}{
		"a kind of the core group": {rc: podResourceConfig, want: "v1"},
		"a kind of a named group":  {rc: stageResourceConfig, want: "v2.edp.epam.com/v1"},
	}

	for name, tc := range cases {
		if got := tc.rc.ResourceConfig.ApiVersion; got != tc.want {
			t.Errorf("%s: apiVersion = %q, want %q", name, got, tc.want)
		}
	}
}

func TestDeploymentPage_EncodesTheDecodedAnswer(t *testing.T) {
	t.Parallel()

	answer := `{"nextCursor":null,"items":[{"portalUrl":null,"name":"demo","namespace":"ns","description":null,` +
		`"projects":[],"environments":["dev"],"status":null,"message":null,"available":false,"next":1}],"extra":true}`

	var page DeploymentPage
	require.NoError(t, json.Unmarshal([]byte(answer), &page))
	assert.Equal(t, []string{"dev"}, page.Items[0].Environments)

	page.Items = nil

	out, err := json.Marshal(page)
	require.NoError(t, err)
	assert.Equal(t, answer, string(out))
}

func TestDeployment_EncodesFieldsWithNoDecodedAnswer(t *testing.T) {
	t.Parallel()

	out, err := json.Marshal(Deployment{Name: "demo", Namespace: "ns", Projects: []string{}, Environments: []string{"dev"}})
	require.NoError(t, err)
	assert.JSONEq(t, `{"name":"demo","namespace":"ns","description":null,"projects":[],"environments":["dev"],`+
		`"status":null,"message":null,"available":false,"portalUrl":null}`, string(out))
}

func TestStringSliceVal(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		m    map[string]any
		want []string
	}{
		"nil map":       {nil, []string{}},
		"key missing":   {map[string]any{"name": "demo"}, []string{}},
		"not an array":  {map[string]any{"applications": "my-app"}, []string{}},
		"null value":    {map[string]any{"applications": nil}, []string{}},
		"empty array":   {map[string]any{"applications": []any{}}, []string{}},
		"skips non-str": {map[string]any{"applications": []any{"my-app", 1, "my-api"}}, []string{"my-app", "my-api"}},
	}

	for name, tc := range cases {
		assert.Equal(t, tc.want, stringSliceVal(tc.m, "applications"), name)
	}
}

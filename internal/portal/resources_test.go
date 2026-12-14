package portal

import (
	"testing"

	"github.com/stretchr/testify/assert"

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

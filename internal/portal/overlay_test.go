package portal

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/KubeRocketCI/cli/internal/portal/restapi"
)

// versionsProperties returns every `versions` property schema of the contract.
func versionsProperties(node any) []map[string]any {
	var found []map[string]any

	switch n := node.(type) {
	case map[string]any:
		if props, ok := n["properties"].(map[string]any); ok {
			if v, ok := props["versions"].(map[string]any); ok {
				found = append(found, v)
			}
		}

		for _, child := range n {
			found = append(found, versionsProperties(child)...)
		}
	case []any:
		for _, child := range n {
			found = append(found, versionsProperties(child)...)
		}
	}

	return found
}

const (
	generatedFailureCause = `{"task":"compile","step":"build","excerpt":null}`
	generatedVersions     = `[{"project":"my-app","version":"1.0.0","customValues":null}]`
)

func generatedBasicRun(failureCause string) string {
	return `{"name":"build-my-app-main-a1b2c","namespace":"ns","project":"my-app","branch":"main",` +
		`"changeNumber":null,"type":"build","deployment":null,"environment":null,"status":"Failed","message":null,` +
		`"startTime":null,"completionTime":null,"commitSha":null,"gitTag":null,"rerunOf":null,"portalUrl":null,` +
		`"failureCause":` + failureCause + `}`
}

func generatedFullRun(failureCause, versions string) string {
	return `{"name":"build-my-app-main-a1b2c","namespace":"ns","project":"my-app","branch":"main",` +
		`"sourceBranch":null,"changeNumber":null,"changeUrl":null,"author":null,"type":"build","pipeline":null,` +
		`"deployment":null,"environment":null,"status":"Failed","message":null,"startTime":null,` +
		`"completionTime":null,"commitSha":null,"gitTag":null,"rerunOf":null,"autoDeploy":false,"versions":` +
		versions + `,"origin":"live","portalUrl":null,"results":[],"tasks":[],"failureCause":` + failureCause + `}`
}

// oapi-codegen can drop a nullable object or array; the generated client then
// fails to decode the answer.
func TestGeneratedTypes_NullableObjectsDecodeAsObjectAndAsNull(t *testing.T) {
	t.Parallel()

	nullOrObject := map[string]string{"object": generatedFailureCause, "null": "null"}

	t.Run("lastBuildRun and its failureCause of the Branch find", func(t *testing.T) {
		t.Parallel()

		for runForm, run := range map[string]string{
			"object": generatedBasicRun(generatedFailureCause), "null": "null",
		} {
			item := `{"name":"main","project":"my-app","default":true,"release":false,"version":null,` +
				`"buildPipeline":null,"reviewPipeline":null,"securityPipeline":null,"lastSuccessfulBuild":null,` +
				`"status":"created","message":null,"available":true,"stale":false,"portalUrl":null,"lastBuildRun":` +
				run + `}`

			var resp restapi.BranchFindResponse

			decodeJSON200(t, `{"items":[`+item+`],"nextCursor":null,"archive":"ready"}`, &resp.JSON200)
			require.Len(t, resp.JSON200.Items, 1, "lastBuildRun %s", runForm)

			got := resp.JSON200.Items[0].LastBuildRun
			require.True(t, got.IsSpecified(), "lastBuildRun %s", runForm)
			assert.Equal(t, runForm == "null", got.IsNull(), "lastBuildRun %s", runForm)

			if runForm == "object" {
				cause, err := got.MustGet().FailureCause.Get()
				require.NoError(t, err)
				assert.Equal(t, "compile", cause.Task)
			}
		}
	})

	t.Run("failureCause of PipelineRunBasic", func(t *testing.T) {
		t.Parallel()

		for form, cause := range nullOrObject {
			var union restapi.PipelineRunGet200JSONResponseBody
			require.NoError(t, union.UnmarshalJSON([]byte(generatedBasicRun(cause))), form)

			basic, err := union.AsPipelineRunBasic()
			require.NoError(t, err, form)
			require.True(t, basic.FailureCause.IsSpecified(), form)
			assert.Equal(t, form == "null", basic.FailureCause.IsNull(), form)
		}
	})

	t.Run("failureCause and versions of the full view of the PipelineRun read", func(t *testing.T) {
		t.Parallel()

		for causeForm, cause := range nullOrObject {
			for versionsForm, versions := range map[string]string{"array": generatedVersions, "null": "null"} {
				var union restapi.PipelineRunGet200JSONResponseBody
				require.NoError(t, union.UnmarshalJSON([]byte(generatedFullRun(cause, versions))))

				full, err := union.AsPipelineRunGet200JSONResponseBody0()
				require.NoError(t, err, causeForm, versionsForm)
				assert.Equal(t, causeForm == "null", full.FailureCause.IsNull(), "failureCause %s", causeForm)
				assert.Equal(t, versionsForm == "null", full.Versions.IsNull(), "versions %s", versionsForm)
				assert.True(t, full.Versions.IsSpecified(), "versions %s", versionsForm)
			}
		}
	})
}

func TestOverlay_VersionsItemsAreTheItemsOfTheContract(t *testing.T) {
	t.Parallel()

	var spec any
	require.NoError(t, json.Unmarshal(contractDocument, &spec))

	raw, err := os.ReadFile("openapi/overlay.yaml")
	require.NoError(t, err)

	var overlay struct {
		Actions []struct {
			Update struct {
				Items any `yaml:"items"`
			} `yaml:"update"`
		} `yaml:"actions"`
	}
	require.NoError(t, yaml.Unmarshal(raw, &overlay))
	require.NotEmpty(t, overlay.Actions)

	versions := versionsProperties(spec)
	require.NotEmpty(t, versions, "the overlay has no `versions` property to patch")

	for _, v := range versions {
		anyOf, ok := v["anyOf"].([]any)
		require.True(t, ok, "a `versions` property without anyOf: the overlay removes nothing from it")
		require.Len(t, anyOf, 2)

		assert.Equal(t, map[string]any{"type": "array", "items": overlay.Actions[0].Update.Items}, anyOf[0],
			"the overlay declares other items than the contract")
		assert.Equal(t, map[string]any{"type": "null"}, anyOf[1])
	}
}

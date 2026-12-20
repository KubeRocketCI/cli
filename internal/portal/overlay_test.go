package portal

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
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

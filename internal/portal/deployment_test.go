package portal

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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

package list

import (
	"net/http"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/KubeRocketCI/cli/pkg/cmd/internal/cmdtest"
)

const pipeline = `{"name":"my-pipeline","namespace":"ns","description":null,` +
	`"projects":["a","b","c","d","e"],"environments":["dev","qa"],"status":"created","message":null,` +
	`"available":true,"portalUrl":null}`

// sgr matches the colour sequences of the dim notes; cmdtest streams keep them.
var sgr = regexp.MustCompile("\x1b\\[[0-9;]*m")

func TestList_Table(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		body, stdout, stderr string
		args                 []string
	}{
		"page": {
			body: `{"items":[` + pipeline + `,{"name":"api","namespace":"ns","description":null,"projects":[],` +
				`"environments":[],"status":null,"message":null,"available":false,"portalUrl":null}],"nextCursor":null}`,
			stdout: "NAME          PROJECTS          ENVIRONMENTS   STATUS    AVAILABLE\n" +
				"my-pipeline   a, b, c +2 more   dev → qa       created   Yes\n" +
				"api           -                 -              -         No\n",
		},
		"empty": {
			body:   `{"items":[],"nextCursor":null}`,
			stdout: "No deployments found\n",
		},
		"more pages": {
			body: `{"items":[` + pipeline + `],"nextCursor":"c1"}`,
			stdout: "NAME          PROJECTS          ENVIRONMENTS   STATUS    AVAILABLE\n" +
				"my-pipeline   a, b, c +2 more   dev → qa       created   Yes\n",
			stderr: "Showing 1 deployment; more exist. Show up to 100: add --limit 100\n",
		},
		"more pages at the maximum limit": {
			args:   []string{"--limit", "100"},
			body:   `{"items":[],"nextCursor":"c1"}`,
			stdout: "No deployments on this page\n",
			stderr: "More deployments exist. Read the next page: --cursor with the nextCursor of -o json\n",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f, out := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusOK, tc.body))

			require.NoError(t, cmdtest.Execute(NewCmdList, f, tc.args))
			assert.Equal(t, tc.stdout, sgr.ReplaceAllString(out.String(), ""))
			assert.Equal(t, tc.stderr, sgr.ReplaceAllString(cmdtest.Stderr(f), ""))
		})
	}
}

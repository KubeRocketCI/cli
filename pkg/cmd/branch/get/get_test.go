package get

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/KubeRocketCI/cli/pkg/cmd/internal/cmdtest"
)

func TestGet_DetailOfAStaleBranch(t *testing.T) {
	t.Parallel()

	f, out := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusOK, `{"name":"feature/gone",
	 "project":"my-app","default":false,"release":false,"version":"1.1.0-SNAPSHOT","buildPipeline":"build-go",
	 "reviewPipeline":"review-go","securityPipeline":null,"lastSuccessfulBuild":"4","status":"created",
	 "message":"The Git branch is gone.","available":false,"stale":true,
	 "portalUrl":"https://portal.example.com/p?tab=branches"}`))

	require.NoError(t, cmdtest.Execute(NewCmdGet, f, []string{"my-app", "feature/gone"}))

	assert.Equal(t, ""+
		"Name:                  feature/gone\n"+
		"Project:               my-app\n"+
		"Default:               No\n"+
		"Release:               No\n"+
		"Status:                created\n"+
		"Message:               The Git branch is gone.\n"+
		"Ready:                 No\n"+
		"Stale:                 Yes\n"+
		"Version:               1.1.0-SNAPSHOT\n"+
		"Last successful build: 4\n"+
		"Build pipeline:        build-go\n"+
		"Review pipeline:       review-go\n"+
		"Security pipeline:     -\n"+
		"Portal URL:            https://portal.example.com/p?tab=branches\n", out.String())
}

func TestGet_RefusesBeforeTheCall(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"one argument":   {[]string{"my-app"}, "requires a project name and a Git branch name"},
		"invalid name":   {[]string{"My_App", "main"}, "<project> must be a valid DNS-1123 name"},
		"dot in name":    {[]string{"my.app", "main"}, "lowercase alphanumeric and '-', no dots"},
		"empty branch":   {[]string{"my-app", ""}, "<branch> must not be empty"},
		"dot":            {[]string{"my-app", "."}, `<branch> "." is not a Git branch name`},
		"dot dot":        {[]string{"my-app", ".."}, `<branch> ".." is not a Git branch name`},
		"unknown format": {[]string{"my-app", "main", "-o", "xml"}, "unknown output format: xml"},
	} {
		opts, err := cmdtest.RunCmd(t, NewCmdGet, tc.args)
		if assert.Error(t, err, name) {
			assert.Contains(t, err.Error(), tc.want, name)
		}

		assert.Nil(t, opts, name)
	}
}

func TestGet_SendsTheBranchNameAsOnePathSegment(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("b", 254)

	for branch, want := range map[string]string{
		"release/1.0": "release%2F1.0",
		"a/../b":      "a%2F..%2Fb",
		"./x":         ".%2Fx",
		"v1.0...":     "v1.0...",
		"50%":         "50%25",
		long:          long,
	} {
		var path string

		f, _ := cmdtest.NewPortalFactory(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			path = r.URL.EscapedPath()
			cmdtest.PortalReply(http.StatusOK, `{"name":"x"}`).ServeHTTP(w, r)
		}))

		require.NoError(t, cmdtest.Execute(NewCmdGet, f, []string{"my-app", branch, "-o", "json"}), branch)
		assert.Equal(t, "/v1/projects/my-app/branches/"+want, path, branch)
	}
}

func TestGet_StaleUnknownToAnOlderPortal(t *testing.T) {
	t.Parallel()

	f, out := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusOK,
		`{"name":"main","project":"my-app","status":"created","available":true}`))

	require.NoError(t, cmdtest.Execute(NewCmdGet, f, []string{"my-app", "main"}))

	assert.Contains(t, out.String(), "Stale:                 -\n")
}

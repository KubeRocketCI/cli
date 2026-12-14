package list

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/KubeRocketCI/cli/pkg/cmd/internal/cmdtest"
)

const page = `{"items":[
 {"name":"main","project":"my-app","default":true,"release":false,"version":null,"buildPipeline":null,
  "reviewPipeline":null,"securityPipeline":null,"lastSuccessfulBuild":null,"status":"created","message":null,
  "available":true,"stale":false,"portalUrl":null},
 {"name":"release/1.0","project":"my-app","default":false,"release":true,"version":null,"buildPipeline":null,
  "reviewPipeline":null,"securityPipeline":null,"lastSuccessfulBuild":null,"status":"created","message":"gone",
  "available":false,"stale":true,"portalUrl":null}],
 "nextCursor":"c2"}`

func TestList_TableShowsTheFlagsOfEachBranch(t *testing.T) {
	t.Parallel()

	f, out := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusOK, page))

	require.NoError(t, cmdtest.Execute(NewCmdList, f, []string{"my-app"}))

	assert.Equal(t, ""+
		"NAME          DEFAULT   RELEASE   STATUS    READY   STALE\n"+
		"main          Yes       No        created   Yes     No\n"+
		"release/1.0   No        Yes       created   No      Yes\n", out.String())
	// cmdtest streams keep the dim style.
	assert.Contains(t, cmdtest.Stderr(f),
		"More branches exist. The nextCursor of the -o json output reads the next page with --cursor")
	assert.NotContains(t, cmdtest.Stderr(f), "c2")
}

func TestList_StaleUnknownToAnOlderPortal(t *testing.T) {
	t.Parallel()

	f, out := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusOK, `{"items":[
	 {"name":"main","project":"my-app","default":true,"release":false,"status":"created","available":true}],
	 "nextCursor":null}`))

	require.NoError(t, cmdtest.Execute(NewCmdList, f, []string{"my-app"}))

	assert.Equal(t, ""+
		"NAME   DEFAULT   RELEASE   STATUS    READY   STALE\n"+
		"main   Yes       No        created   Yes     -\n", out.String())
}

func TestList_CursorStartingWithADash(t *testing.T) {
	t.Parallel()

	opts, err := cmdtest.RunInTree(t, NewCmdList, []string{"my-app", "--cursor", "-c2"})
	require.NoError(t, err)
	assert.Equal(t, "-c2", opts.Cursor)
}

func TestList_EmptyProject(t *testing.T) {
	t.Parallel()

	f, out := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusOK, `{"items":[],"nextCursor":null}`))

	require.NoError(t, cmdtest.Execute(NewCmdList, f, []string{"my-app"}))

	assert.Contains(t, out.String(), "The project my-app has no branches")
	assert.Empty(t, cmdtest.Stderr(f))
}

func TestList_SendsTheLimitAsGiven(t *testing.T) {
	t.Parallel()

	for argv, want := range map[string]string{"": "", "0": "limit=0", "-1": "limit=-1", "101": "limit=101"} {
		var query string

		f, _ := cmdtest.NewPortalFactory(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			query = r.URL.RawQuery
			cmdtest.PortalReply(http.StatusOK, `{"items":[],"nextCursor":null}`).ServeHTTP(w, r)
		}))

		args := []string{"my-app"}
		if argv != "" {
			args = append(args, "--limit="+argv)
		}

		require.NoError(t, cmdtest.Execute(NewCmdList, f, args), argv)
		assert.Equal(t, want, query, "--limit %q", argv)
	}
}

func TestList_RefusesBeforeTheCall(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"no project":     {nil, "requires a project name"},
		"invalid name":   {[]string{"My_App"}, "<project> must be a valid DNS-1123 name"},
		"dot in name":    {[]string{"my.app"}, "<project> must be a valid DNS-1123 name: lowercase alphanumeric and '-', no dots"},
		"empty cursor":   {[]string{"my-app", "--cursor", ""}, "--cursor requires a non-empty value"},
		"unknown format": {[]string{"my-app", "-o", "xml"}, "unknown output format: xml"},
	} {
		opts, err := cmdtest.RunCmd(t, NewCmdList, tc.args)
		if assert.Error(t, err, name) {
			assert.Contains(t, err.Error(), tc.want, name)
		}

		assert.Nil(t, opts, name)
	}
}

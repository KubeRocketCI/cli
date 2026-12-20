package find

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/KubeRocketCI/cli/pkg/cmd/internal/cmdtest"
)

func item(project, stale, lastBuildRun string) string {
	return `{"name":"main","project":"` + project + `","default":true,"release":false,"version":null,
	 "buildPipeline":null,"reviewPipeline":null,"securityPipeline":null,"lastSuccessfulBuild":null,
	 "status":"created","message":null,"available":true,"stale":` + stale + `,"portalUrl":null,
	 "lastBuildRun":` + lastBuildRun + `}`
}

func run(name, status, commitSha, gitTag string) string {
	return `{"name":"` + name + `","namespace":"ns","project":"my-app","branch":"main","changeNumber":null,
	 "type":"build","deployment":null,"environment":null,"status":"` + status + `","message":null,
	 "startTime":null,"completionTime":null,"commitSha":` + commitSha + `,"gitTag":` + gitTag + `,
	 "rerunOf":null,"portalUrl":null,"failureCause":null}`
}

func page(archive, nextCursor string, items ...string) string {
	body := `{"items":[`

	for i, it := range items {
		if i > 0 {
			body += ","
		}

		body += it
	}

	return body + `],"nextCursor":` + nextCursor + `,"archive":"` + archive + `"}`
}

var threeProjects = page("ready", "null",
	item("my-app", "false", run("build-my-app-main-a1b2c", "Succeeded",
		`"0123456789abcdef0123456789abcdef01234567"`, `"main-20260102-100000"`)),
	item("my-lib", "true", run("build-my-lib-main-d3e4f", "Failed", "null", "null")),
	item("my-tool", "false", "null"))

func TestFind_TableShowsEachBranchWithItsNewestBuildRun(t *testing.T) {
	t.Parallel()

	f, out := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusOK, threeProjects))

	require.NoError(t, cmdtest.Execute(NewCmdFind, f, []string{"main"}))

	assert.Equal(t, ""+
		"PROJECT   READY   STALE   BUILD RUN                 STATUS      COMMIT    GIT TAG\n"+
		"my-app    Yes     No      build-my-app-main-a1b2c   Succeeded   0123456   main-20260102-100000\n"+
		"my-lib    Yes     Yes     build-my-lib-main-d3e4f   Failed      -         -\n"+
		"my-tool   Yes     No      -                         -           -         -\n", out.String())
	assert.Empty(t, cmdtest.Stderr(f))
}

func TestFind_JSONIsTheAnswerOfThePortal(t *testing.T) {
	t.Parallel()

	withNewField := strings.TrimSuffix(item("my-app", "false", "null"), "}") + `,"addedLater":{"x":1}}`
	body := page("ready", `"c2"`, withNewField)

	f, out := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusOK, body))

	require.NoError(t, cmdtest.Execute(NewCmdFind, f, []string{"main", "-o", "json"}))

	assert.JSONEq(t, body, out.String())
	assert.Empty(t, cmdtest.Stderr(f))
}

func TestFind_SendsTheNameTheNamespaceAndThePage(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		args []string
		want url.Values
	}{
		"the name":            {[]string{"main"}, url.Values{"name": {"main"}, "namespace": {"ns"}}},
		"a name with slashes": {[]string{"feature/team/x"}, url.Values{"name": {"feature/team/x"}, "namespace": {"ns"}}},
		"the limit and cursor": {
			[]string{"main", "--limit", "5", "--cursor", "eyJ2IjoxfQ"},
			url.Values{"name": {"main"}, "namespace": {"ns"}, "limit": {"5"}, "cursor": {"eyJ2IjoxfQ"}},
		},
		"a limit over the maximum is the API's to refuse": {
			[]string{"main", "--limit", "51"},
			url.Values{"name": {"main"}, "namespace": {"ns"}, "limit": {"51"}},
		},
	} {
		var (
			path  string
			query url.Values
		)

		f, _ := cmdtest.NewPortalFactory(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			path, query = r.URL.Path, r.URL.Query()
			cmdtest.PortalReply(http.StatusOK, page("ready", "null")).ServeHTTP(w, r)
		}))

		require.NoError(t, cmdtest.Execute(NewCmdFind, f, tc.args), name)
		assert.Equal(t, "/v1/branches", path, name)
		assert.Equal(t, tc.want, query, name)
	}
}

func TestFind_NothingFound(t *testing.T) {
	t.Parallel()

	f, out := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusOK, page("ready", "null")))

	require.NoError(t, cmdtest.Execute(NewCmdFind, f, []string{"main"}))

	assert.Contains(t, out.String(), "No branches found")
	assert.Empty(t, cmdtest.Stderr(f))
}

func TestFind_NotesMoreBranchesWithTheLimitOfTheRoute(t *testing.T) {
	t.Parallel()

	f, out := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusOK,
		page("ready", `"c2"`, item("my-tool", "false", "null"))))

	require.NoError(t, cmdtest.Execute(NewCmdFind, f, []string{"main"}))

	assert.Contains(t, out.String(), "my-tool")
	assert.Contains(t, cmdtest.Stderr(f), "Showing 1 branch; more exist. Show up to 50: add --limit 50")
	assert.NotContains(t, cmdtest.Stderr(f), "c2")
}

func TestFind_NotesARunHistoryThatIsNotReady(t *testing.T) {
	t.Parallel()

	for archive, want := range map[string]string{
		"notConfigured": "note: the run history is not configured; a last build run can be missing or not the newest",
		"unreachable":   "note: the run history does not answer; a last build run can be missing or not the newest",
		"newState":      "note: run history state newState; a last build run can be missing or not the newest",
	} {
		f, out := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusOK,
			page(archive, "null", item("my-tool", "false", "null"))))

		require.NoError(t, cmdtest.Execute(NewCmdFind, f, []string{"main"}), archive)
		assert.Contains(t, out.String(), "my-tool", archive)
		assert.Contains(t, cmdtest.Stderr(f), want, archive)
	}
}

func TestFind_NoRunHistoryNoteWhenNothingIsFound(t *testing.T) {
	t.Parallel()

	for _, archive := range []string{"notConfigured", "unreachable"} {
		f, out := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusOK, page(archive, "null")))

		require.NoError(t, cmdtest.Execute(NewCmdFind, f, []string{"main"}), archive)
		assert.Contains(t, out.String(), "No branches found", archive)
		assert.Empty(t, cmdtest.Stderr(f), archive)
	}
}

func TestFind_JSONHasNoRunHistoryNote(t *testing.T) {
	t.Parallel()

	f, _ := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusOK,
		page("unreachable", "null", item("my-tool", "false", "null"))))

	require.NoError(t, cmdtest.Execute(NewCmdFind, f, []string{"main", "-o", "json"}))
	assert.Empty(t, cmdtest.Stderr(f))
}

func TestFind_ShowsThePortalMessageOfAnError(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		status int
		body   string
		want   string
	}{
		"invalid cursor": {
			http.StatusBadRequest,
			`{"error":{"code":"BAD_REQUEST","reason":"invalid_input","message":"The input is not valid. ` +
				"`cursor`" + ` is not the nextCursor of a list with the same filters."}}`,
			"The input is not valid. `cursor` is not the nextCursor of a list with the same filters.",
		},
		"no permission": {
			http.StatusForbidden,
			`{"error":{"code":"FORBIDDEN","reason":"permission_denied","message":"The Caller has no permission ` +
				`to list Projects in the namespace ns."}}`,
			"The Caller has no permission to list Projects in the namespace ns.",
		},
		"no token": {
			http.StatusUnauthorized,
			`{"error":{"code":"UNAUTHORIZED","reason":"unauthenticated","message":"The request has no token."}}`,
			"authentication required: unauthorized: please run 'krci auth login'",
		},
	} {
		f, out := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(tc.status, tc.body))

		err := cmdtest.Execute(NewCmdFind, f, []string{"main"})
		require.EqualError(t, err, tc.want, name)
		assert.Empty(t, out.String(), name)
	}
}

func TestFind_ErrorUnderJSONPrintsNothingOnStdout(t *testing.T) {
	t.Parallel()

	f, out := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusForbidden,
		`{"error":{"code":"FORBIDDEN","reason":"permission_denied","message":"The Caller has no permission."}}`))

	require.EqualError(t, cmdtest.Execute(NewCmdFind, f, []string{"main", "-o", "json"}),
		"The Caller has no permission.")
	assert.Empty(t, out.String())
}

func TestFind_RefusesBeforeTheCall(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"no name":        {nil, "requires a Git branch name"},
		"two names":      {[]string{"main", "dev"}, "requires a Git branch name"},
		"empty name":     {[]string{""}, "<git-branch> must not be empty"},
		"empty cursor":   {[]string{"main", "--cursor", ""}, "--cursor requires a non-empty value"},
		"unknown format": {[]string{"main", "-o", "xml"}, "unknown output format: xml"},
	} {
		opts, err := cmdtest.RunCmd(t, NewCmdFind, tc.args)
		if assert.Error(t, err, name) {
			assert.Contains(t, err.Error(), tc.want, name)
		}

		assert.Nil(t, opts, name)
	}
}

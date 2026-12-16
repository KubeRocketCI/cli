package create

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/KubeRocketCI/cli/internal/portal/restapi"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/cmdtest"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/render"
)

const createdBody = `{"name":"feature/login","project":"my-app","default":false,"release":false,` +
	`"version":"0.1.0-feature/login-SNAPSHOT","buildPipeline":"github-go-build-default",` +
	`"reviewPipeline":"github-go-review","securityPipeline":null,"lastSuccessfulBuild":null,"status":null,` +
	`"message":null,"available":false,"stale":false,` +
	`"portalUrl":"https://portal.example.com/c/in-cluster/projects/ns/my-app?tab=branches"}`

type call struct {
	method, path string
	body         map[string]any
}

type recorder struct {
	mu     sync.Mutex
	calls  []call
	status int
	body   string
}

func (rec *recorder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)

	var fields map[string]any
	_ = json.Unmarshal(raw, &fields)

	rec.mu.Lock()
	rec.calls = append(rec.calls, call{r.Method, r.URL.EscapedPath(), fields})
	rec.mu.Unlock()

	cmdtest.PortalReply(rec.status, rec.body).ServeHTTP(w, r)
}

func TestCreate_SendsOneCallWithTheBodyFields(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		args []string
		want map[string]any
	}{
		"name only": {
			args: []string{"my-app", "feature/login"},
			want: map[string]any{"name": "feature/login", "namespace": "ns"},
		},
		"every flag": {
			args: []string{
				"my-app", "feature/login", "--from-commit", "release/1.0", "--build-pipeline", "my.build",
				"--review-pipeline", "my-review",
			},
			want: map[string]any{
				"name": "feature/login", "namespace": "ns", "fromCommit": "release/1.0",
				"buildPipeline": "my.build", "reviewPipeline": "my-review",
			},
		},
		"commit hash": {
			args: []string{"my-app", "hotfix", "--from-commit", "4f2a9c81e7d03b6a5c19f8e2d7b40a3c6e951d28"},
			want: map[string]any{"name": "hotfix", "namespace": "ns", "fromCommit": "4f2a9c81e7d03b6a5c19f8e2d7b40a3c6e951d28"},
		},
		"two slashes": {
			args: []string{"my-app", "release/0.4.3/hotfix"},
			want: map[string]any{"name": "release/0.4.3/hotfix", "namespace": "ns"},
		},
		"no path characters escaped in the body": {
			args: []string{"my-app", "feat/50%"},
			want: map[string]any{"name": "feat/50%", "namespace": "ns"},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			rec := &recorder{status: http.StatusCreated, body: createdBody}
			f, _ := cmdtest.NewPortalFactory(t, rec)

			require.NoError(t, cmdtest.Execute(NewCmdCreate, f, append(tt.args, "-o", "json")))
			assert.Equal(t, []call{{http.MethodPost, "/v1/projects/my-app/branches", tt.want}}, rec.calls)
		})
	}
}

func TestCreate_TableIsTheDetailOfBranchGet(t *testing.T) {
	t.Parallel()

	f, out := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusCreated, createdBody))

	require.NoError(t, cmdtest.Execute(NewCmdCreate, f, []string{"my-app", "feature/login"}))

	assert.Equal(t, ""+
		"Name:                  feature/login\n"+
		"Project:               my-app\n"+
		"Default:               No\n"+
		"Release:               No\n"+
		"Status:                -\n"+
		"Message:               -\n"+
		"Ready:                 No\n"+
		"Stale:                 No\n"+
		"Version:               0.1.0-feature/login-SNAPSHOT\n"+
		"Last successful build: -\n"+
		"Build pipeline:        github-go-build-default\n"+
		"Review pipeline:       github-go-review\n"+
		"Security pipeline:     -\n"+
		"Portal URL:            https://portal.example.com/c/in-cluster/projects/ns/my-app?tab=branches\n",
		out.String())
}

func TestCreate_JSONIsTheAnswerAsIs(t *testing.T) {
	t.Parallel()

	body := createdBody[:len(createdBody)-1] + `,"newerField":{"a":1}}`
	f, out := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusCreated, body))

	require.NoError(t, cmdtest.Execute(NewCmdCreate, f, []string{"my-app", "feature/login", "-o", "json"}))

	assert.JSONEq(t, body, out.String())

	var got map[string]any
	require.NoError(t, json.Unmarshal(out.Bytes(), &got))
	assert.Equal(t, false, got["available"])
}

func replyWithRequestID(status int, body, requestID string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Request-Id", requestID)
		cmdtest.PortalReply(status, body).ServeHTTP(w, r)
	})
}

func TestCreate_ErrorsPrintTheEnvelopeUnderJSONOnly(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		status int
		body   string
		want   render.ErrorBody
	}{
		"409 branch_exists": {
			http.StatusConflict,
			`{"error":{"code":"CONFLICT","reason":"branch_exists","message":"The Project my-app has a Branch with ` +
				`the Git branch feature/login. A create needs a Git branch name that no Branch of the Project has."}}`,
			render.ErrorBody{
				Message: "The Project my-app has a Branch with the Git branch feature/login. A create needs a Git " +
					"branch name that no Branch of the Project has. Check: krci branch get my-app feature/login",
				Reason: "branch_exists",
			},
		},
		"404 project_not_found": {
			http.StatusNotFound,
			`{"error":{"code":"NOT_FOUND","reason":"project_not_found","message":"The namespace ns has no Project my-app."}}`,
			render.ErrorBody{Message: "The namespace ns has no Project my-app.", Reason: "project_not_found"},
		},
		"403 permission_denied": {
			http.StatusForbidden,
			`{"error":{"code":"FORBIDDEN","reason":"permission_denied","message":"The Caller has no permission to ` +
				`create Branches in the namespace ns. A platform administrator gives this permission. ` +
				`A call with the same token fails."}}`,
			render.ErrorBody{
				Message: "The Caller has no permission to create Branches in the namespace ns. A platform " +
					"administrator gives this permission. A call with the same token fails.",
				Reason: "permission_denied",
			},
		},
		"400 invalid_input": {
			http.StatusBadRequest,
			"{\"error\":{\"code\":\"BAD_REQUEST\",\"reason\":\"invalid_input\"," +
				"\"message\":\"The input is not valid. `name` cannot end with a slash, a dot or a dash.\"}}",
			render.ErrorBody{
				Message: "The input is not valid. `name` cannot end with a slash, a dot or a dash.",
				Reason:  "invalid_input",
			},
		},
		"409 unknown reason": {
			http.StatusConflict,
			`{"error":{"code":"CONFLICT","reason":"brand_new_reason","message":"Conflict"}}`,
			render.ErrorBody{Message: "platform rejected request: Conflict"},
		},
		"401": {
			http.StatusUnauthorized,
			`{"error":{"code":"UNAUTHORIZED","reason":"unauthenticated","message":"Unauthorized"}}`,
			render.ErrorBody{
				Message: "authentication required: unauthorized: please run 'krci auth login'", Reason: "unauthenticated",
			},
		},
		"500 with the status phrase": {
			http.StatusInternalServerError,
			`{"error":{"code":"INTERNAL_SERVER_ERROR","message":"Internal Server Error"}}`,
			render.ErrorBody{Message: "upstream service unavailable: Internal Server Error"},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handler := replyWithRequestID(tt.status, tt.body, "req-7f3a9c")

			f, out := cmdtest.NewPortalFactory(t, handler)
			err := cmdtest.Execute(NewCmdCreate, f, []string{"my-app", "feature/login", "-o", "json"})
			require.EqualError(t, err, tt.want.Message)

			want := tt.want
			want.RequestID = "req-7f3a9c"
			assert.Equal(t, render.ErrorEnvelope{SchemaVersion: render.SchemaVersion, Error: want},
				cmdtest.DecodeErrorEnvelope(t, out))

			f, out = cmdtest.NewPortalFactory(t, handler)
			err = cmdtest.Execute(NewCmdCreate, f, []string{"my-app", "feature/login"})
			require.EqualError(t, err, tt.want.Message, "table")
			assert.Empty(t, out.String(), "table: stdout")
		})
	}
}

func TestCreate_NoBackendPrintsTheEnvelope(t *testing.T) {
	t.Parallel()

	noSession := errors.New("not authenticated: run 'krci auth login'")

	for format, wantStdout := range map[string]bool{"json": true, "table": false} {
		f := cmdtest.NewFactory()
		out := &bytes.Buffer{}
		f.IOStreams.Out = out
		f.RestClient = func() (*restapi.ClientWithResponses, error) { return nil, noSession }

		err := cmdtest.Execute(NewCmdCreate, f, []string{"my-app", "feature/login", "-o", format})
		require.ErrorIs(t, err, noSession, format)

		if !wantStdout {
			assert.Empty(t, out.String(), "%s: stdout", format)

			continue
		}

		assert.Equal(t, render.ErrorEnvelope{
			SchemaVersion: render.SchemaVersion,
			Error:         render.ErrorBody{Message: noSession.Error()},
		}, cmdtest.DecodeErrorEnvelope(t, out))
	}
}

// branches is a fake Portal that creates a Branch name once.
type branches struct {
	mu    sync.Mutex
	names map[string]bool
}

func (b *branches) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name string }
	_ = json.NewDecoder(r.Body).Decode(&in)

	b.mu.Lock()
	defer b.mu.Unlock()

	if b.names[in.Name] {
		cmdtest.PortalReply(http.StatusConflict, `{"error":{"code":"CONFLICT","reason":"branch_exists",`+
			`"message":"The Project my-app has a Branch with the Git branch `+in.Name+`. `+
			`A create needs a Git branch name that no Branch of the Project has."}}`).ServeHTTP(w, r)

		return
	}

	b.names[in.Name] = true
	cmdtest.PortalReply(http.StatusCreated, `{"name":"`+in.Name+`","project":"my-app","available":false}`).
		ServeHTTP(w, r)
}

func TestCreate_SecondCreateOfOneNameIsBranchExists(t *testing.T) {
	t.Parallel()

	portal := &branches{names: map[string]bool{}}
	args := []string{"my-app", "release/0.4.3", "-o", "json"}

	f, _ := cmdtest.NewPortalFactory(t, portal)
	require.NoError(t, cmdtest.Execute(NewCmdCreate, f, args))

	f, out := cmdtest.NewPortalFactory(t, portal)
	err := cmdtest.Execute(NewCmdCreate, f, args)

	require.EqualError(t, err, "The Project my-app has a Branch with the Git branch release/0.4.3. "+
		"A create needs a Git branch name that no Branch of the Project has. "+
		"Check: krci branch get my-app release/0.4.3")
	assert.Equal(t, "branch_exists", cmdtest.DecodeErrorEnvelope(t, out).Error.Reason)
}

func TestCreate_RefusesBeforeTheCall(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"no arguments":           {nil, "requires a project name and a Git branch name"},
		"one argument":           {[]string{"my-app"}, "requires a project name and a Git branch name"},
		"three arguments":        {[]string{"my-app", "a", "b"}, "requires a project name and a Git branch name"},
		"invalid project":        {[]string{"My_App", "x"}, "<project> must be a valid DNS-1123 name"},
		"dotted project":         {[]string{"my.app", "x"}, "lowercase alphanumeric and '-', no dots"},
		"empty name":             {[]string{"my-app", ""}, "<name> must not be empty"},
		"dot name":               {[]string{"my-app", "."}, `<name> must not be "." or ".."`},
		"dot dot name":           {[]string{"my-app", ".."}, `<name> must not be "." or ".."`},
		"empty from commit":      {[]string{"my-app", "x", "--from-commit="}, "--from-commit requires a non-empty value"},
		"empty build pipeline":   {[]string{"my-app", "x", "--build-pipeline="}, "--build-pipeline must not be empty"},
		"invalid build pipeline": {[]string{"my-app", "x", "--build-pipeline", "My_Build"}, "--build-pipeline must be a valid DNS-1123 name"},
		"invalid review pipeline": {
			[]string{"my-app", "x", "--review-pipeline", "-x-"},
			"--review-pipeline must be a valid DNS-1123 name",
		},
		"unknown format": {[]string{"my-app", "x", "-o", "yaml"}, "unknown output format: yaml"},
	} {
		opts, err := cmdtest.RunCmd(t, NewCmdCreate, tc.args)
		if assert.Error(t, err, name) {
			assert.Contains(t, err.Error(), tc.want, name)
		}

		assert.Nil(t, opts, name)
	}
}

func TestCreate_FlagSwallowingAFlagIsRefused(t *testing.T) {
	t.Parallel()

	_, err := cmdtest.RunInTree(t, NewCmdCreate, []string{"my-app", "x", "--from-commit", "--build-pipeline", "b"})
	require.EqualError(t, err, "flag needs an argument: --from-commit")
}

func TestCreate_HelpNamesAFullCommitHashAndNoReleaseBranch(t *testing.T) {
	t.Parallel()

	cmd := NewCmdCreate(cmdtest.NewFactory(), nil)

	assert.Regexp(t, `a full commit hash of 40\s+hexadecimal characters`, cmd.Long)
	assert.Regexp(t, `never a\s+release\s+branch`, cmd.Long)
	assert.NotContains(t, cmd.Long, "such as release/1.0")
	assert.Contains(t, cmd.Flags().Lookup(flagFromCommit).Usage, "full commit hash")
	assert.NotContains(t, cmd.Example, "release branch")
	assert.Regexp(t, `(?m)^  krci branch create my-app release/1\.0 --from-commit [0-9a-f]{40}$`, cmd.Example)
}

func TestCreate_UnsetFlagsAreNotSent(t *testing.T) {
	t.Parallel()

	opts, err := cmdtest.RunCmd(t, NewCmdCreate, []string{"my-app", "feature/login"})
	require.NoError(t, err)

	assert.Equal(t, "my-app", opts.Project)
	assert.Equal(t, "feature/login", opts.Name)
	assert.Empty(t, opts.FromCommit+opts.BuildPipeline+opts.ReviewPipeline)
}

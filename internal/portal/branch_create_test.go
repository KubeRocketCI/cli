package portal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	createProject = "my-app"
	pathCreate    = "/rest/v1/projects/" + createProject + "/branches"

	createdBranchBody = `{"name":"feat/x","project":"my-app","default":false,"release":false,` +
		`"version":"0.1.0-feat/x-SNAPSHOT","buildPipeline":"github-go-build-default","reviewPipeline":"github-go-review",` +
		`"securityPipeline":null,"lastSuccessfulBuild":null,"status":null,"message":null,"available":false,` +
		`"stale":false,"portalUrl":null,"newerField":1}`
)

type createRequest struct {
	method, escapedPath, query string
	body                       map[string]any
}

func createServer(t *testing.T, status int, body string) (*BranchService, *[]createRequest) {
	t.Helper()

	var requests []createRequest

	client, closer := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)

		var fields map[string]any
		_ = json.Unmarshal(raw, &fields)

		requests = append(requests, createRequest{r.Method, r.URL.EscapedPath(), r.URL.RawQuery, fields})
		writeJSON(w, status, body)
	})
	t.Cleanup(closer)

	return NewBranchService(client, "edp"), &requests
}

func TestBranchService_Create_SendsOneCallWithTheBodyFields(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		in   BranchCreateInput
		want map[string]any
	}{
		"name only": {
			in:   BranchCreateInput{Name: "feat/x"},
			want: map[string]any{"name": "feat/x", "namespace": "edp"},
		},
		"every field": {
			in: BranchCreateInput{
				Name: "feat/x", FromCommit: "4f2a9c81e7d03b6a5c19f8e2d7b40a3c6e951d28", BuildPipeline: "my-build", ReviewPipeline: "my-review",
			},
			want: map[string]any{
				"name": "feat/x", "namespace": "edp", "fromCommit": "4f2a9c81e7d03b6a5c19f8e2d7b40a3c6e951d28",
				"buildPipeline": "my-build", "reviewPipeline": "my-review",
			},
		},
		"two slashes": {
			in:   BranchCreateInput{Name: "release/0.4.3/hotfix"},
			want: map[string]any{"name": "release/0.4.3/hotfix", "namespace": "edp"},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			svc, requests := createServer(t, http.StatusCreated, createdBranchBody)

			_, err := svc.Create(context.Background(), createProject, tt.in)
			require.NoError(t, err)

			require.Len(t, *requests, 1)
			assert.Equal(t, createRequest{http.MethodPost, pathCreate, "", tt.want}, (*requests)[0])
		})
	}
}

func TestBranchService_Create_SendsNoNamespaceWithoutOne(t *testing.T) {
	t.Parallel()

	var body map[string]any

	client, closer := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		writeJSON(w, http.StatusCreated, createdBranchBody)
	})
	t.Cleanup(closer)

	_, err := NewBranchService(client, "").Create(context.Background(), createProject, BranchCreateInput{Name: "x"})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"name": "x"}, body)
}

func TestBranchService_Create_ReturnsTheAnswerAsIs(t *testing.T) {
	t.Parallel()

	svc, _ := createServer(t, http.StatusCreated, createdBranchBody)

	got, err := svc.Create(context.Background(), createProject, BranchCreateInput{Name: "feat/x"})
	require.NoError(t, err)

	assert.Equal(t, "feat/x", got.Name)
	assert.False(t, got.Available)

	out, err := json.Marshal(got)
	require.NoError(t, err)
	assert.JSONEq(t, createdBranchBody, string(out))
}

func TestBranchService_Create_Errors(t *testing.T) {
	t.Parallel()

	const (
		existsMessage = "The Project my-app has a Branch with the Git branch feat/x. " +
			"A create needs a Git branch name that no Branch of the Project has."
		deniedMessage = "The Caller has no permission to create Branches in the namespace edp. " +
			"A platform administrator gives this permission. A call with the same token fails."
		invalidMessage = "The input is not valid. `name` cannot end with a slash, a dot or a dash."
	)

	tests := map[string]struct {
		status   int
		body     string
		sentinel error
		want     string
	}{
		"branch exists": {
			http.StatusConflict, portalErrorBody("CONFLICT", "branch_exists", existsMessage), ErrBranchExists,
			existsMessage + " Check: krci branch get my-app feat/x",
		},
		"branch exists with the status phrase": {
			http.StatusConflict, errorBody("CONFLICT", "branch_exists"), ErrBranchExists,
			"branch 'feat/x' of project 'my-app' already exists",
		},
		"project not found": {
			http.StatusNotFound, portalErrorBody("NOT_FOUND", "project_not_found", "The namespace edp has no Project my-app."),
			ErrProjectNotFound, "The namespace edp has no Project my-app.",
		},
		"project not found with the status phrase": {
			http.StatusNotFound, errorBody("NOT_FOUND", "project_not_found"), ErrProjectNotFound,
			"project 'my-app' not found",
		},
		"404 with no reason": {http.StatusNotFound, "not found", ErrProjectNotFound, "project 'my-app' not found"},
		"permission denied": {
			http.StatusForbidden, portalErrorBody("FORBIDDEN", "permission_denied", deniedMessage), ErrPermissionDenied,
			deniedMessage,
		},
		"invalid input": {
			http.StatusBadRequest, portalErrorBody("BAD_REQUEST", "invalid_input", invalidMessage), ErrPlatformReject,
			invalidMessage,
		},
		"unknown reason": {
			http.StatusConflict, portalErrorBody("CONFLICT", "brand_new_reason", "The Project my-app is frozen."),
			ErrPlatformReject, "The Project my-app is frozen.",
		},
		"unknown reason with the status phrase": {
			http.StatusConflict, errorBody("CONFLICT", "brand_new_reason"), ErrPlatformReject,
			"platform rejected request: Conflict",
		},
		"route missing": {
			http.StatusNotFound,
			`{"message":"Route POST:/rest/v1/projects/my-app/branches not found","error":"Not Found","statusCode":404}`,
			ErrPortalUnsupported,
			"portal has no endpoint for this command (Route POST:/rest/v1/projects/my-app/branches not found); " +
				"upgrade the portal",
		},
		"unauthorized": {http.StatusUnauthorized, "", ErrUnauthorized, ErrUnauthorized.Error()},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			svc, _ := createServer(t, tt.status, tt.body)

			got, err := svc.Create(context.Background(), createProject, BranchCreateInput{Name: "feat/x"})
			require.ErrorIs(t, err, tt.sentinel)
			assert.EqualError(t, err, tt.want)
			assert.Nil(t, got)
		})
	}
}

func TestBranchService_Create_RejectsACreatedAnswerThatIsNotJSON(t *testing.T) {
	t.Parallel()

	client, closer := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`<!doctype html><html></html>`))
	})
	t.Cleanup(closer)

	got, err := NewBranchService(client, "edp").Create(context.Background(), createProject,
		BranchCreateInput{Name: "feat/x"})
	require.ErrorIs(t, err, ErrUnexpectedResponse)
	assert.EqualError(t, err,
		`creating branch: unexpected portal response: HTTP 201 with Content-Type "text/html; charset=utf-8", not JSON`)
	assert.Nil(t, got)
}

func TestBranchService_Create_ExistsHintQuotesTheNameForTheShell(t *testing.T) {
	t.Parallel()

	const exists = "The Project my-app has a Branch with this Git branch."

	for name, want := range map[string]string{
		"feat/x":         "Check: krci branch get my-app feat/x",
		"fix(#12)":       "Check: krci branch get my-app 'fix(#12)'",
		"it's":           `Check: krci branch get my-app 'it'\''s'`,
		"feat/a b":       "Check: krci branch get my-app 'feat/a b'",
		"v1.0+build@x,y": "Check: krci branch get my-app v1.0+build@x,y",
	} {
		svc, _ := createServer(t, http.StatusConflict, portalErrorBody("CONFLICT", "branch_exists", exists))

		_, err := svc.Create(context.Background(), createProject, BranchCreateInput{Name: name})
		require.ErrorIs(t, err, ErrBranchExists, name)
		assert.EqualError(t, err, exists+" "+want, name)
	}
}

func TestShellArg(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]string{
		"main":                  "main",
		"release/1.0":           "release/1.0",
		"a-b_c.d/e@f%g+h=i:j,k": "a-b_c.d/e@f%g+h=i:j,k",
		"":                      "''",
		"fix(#12)":              "'fix(#12)'",
		"a b":                   "'a b'",
		"$HOME":                 "'$HOME'",
		"a;b":                   "'a;b'",
		"`x`":                   "'`x`'",
		"it's":                  `'it'\''s'`,
		"'":                     `''\'''`,
		"é":                     "'é'",
		"a\nb":                  "'a\nb'",
	} {
		assert.Equal(t, want, shellArg(in), "%q", in)
	}
}

func TestBranchService_Create_AnotherSuccessStatusIsUnexpected(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		status int
		body   string
	}{
		{http.StatusOK, `{}`},
		{http.StatusOK, createdBranchBody},
		{http.StatusAccepted, createdBranchBody},
		{http.StatusNoContent, ``},
	} {
		svc, requests := createServer(t, tc.status, tc.body)

		got, err := svc.Create(context.Background(), createProject, BranchCreateInput{Name: "feat/x"})
		require.ErrorIs(t, err, ErrUnexpectedResponse, "HTTP %d", tc.status)
		assert.EqualError(t, err,
			fmt.Sprintf("creating branch: unexpected portal response: HTTP %d, not 201", tc.status))
		assert.Nil(t, AnswerOf(err), "HTTP %d is not an error answer", tc.status)
		assert.Nil(t, got, "HTTP %d", tc.status)
		assert.Len(t, *requests, 1, "HTTP %d", tc.status)
	}
}

func TestBranchService_Create_ExistsIsNotPlatformReject(t *testing.T) {
	t.Parallel()

	svc, _ := createServer(t, http.StatusConflict, errorBody("CONFLICT", "branch_exists"))

	_, err := svc.Create(context.Background(), createProject, BranchCreateInput{Name: "feat/x"})
	assert.NotErrorIs(t, err, ErrPlatformReject)
}

func TestBranchCreateInput_SendsEveryFieldOfTheRoute(t *testing.T) {
	t.Parallel()

	spec := readSpec(t)
	schema := specNode(t, spec, "paths", "/v1/projects/{project}/branches", "post", "requestBody", "content",
		"application/json", "schema").(map[string]any)

	svc, requests := createServer(t, http.StatusCreated, createdBranchBody)

	_, err := svc.Create(context.Background(), createProject, BranchCreateInput{
		Name: "n", FromCommit: "c", BuildPipeline: "b", ReviewPipeline: "r",
	})
	require.NoError(t, err)
	require.Len(t, *requests, 1)

	sent := slices.Sorted(mapKeys((*requests)[0].body))
	assert.Equal(t, slices.Sorted(mapKeys(properties(schema))), sent,
		"the fields of a create with every input differ from the request fields of the route")
}

func TestBranch_MatchesTheCreateAnswerOfTheContractCopy(t *testing.T) {
	t.Parallel()

	assertFieldsMatch(t, reflect.TypeFor[Branch](),
		responseSchema(t, readSpec(t), "/v1/projects/{project}/branches", "post", "201"), "create")
}

func answerServer(t *testing.T, status int, body, requestID string) *BranchService {
	t.Helper()

	client, closer := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		if requestID != "" {
			w.Header().Set("X-Request-Id", requestID)
		}

		writeJSON(w, status, body)
	})
	t.Cleanup(closer)

	return NewBranchService(client, "edp")
}

func TestBranchService_Create_ErrorCarriesTheRequestID(t *testing.T) {
	t.Parallel()

	exists := portalErrorBody("CONFLICT", "branch_exists", "The Project my-app has a Branch with the Git branch feat/x.")
	internal := `{"error":{"code":"INTERNAL_SERVER_ERROR","message":"Internal Server Error"}}`
	longest := strings.Repeat("r", 128)

	tests := map[string]struct {
		status    int
		body, id  string
		requestID string
	}{
		"409":                        {http.StatusConflict, exists, "req-7f3a9c", "req-7f3a9c"},
		"500 with the status phrase": {http.StatusInternalServerError, internal, "req-500", "req-500"},
		"401":                        {http.StatusUnauthorized, "", "req-401", "req-401"},
		"404 route missing": {
			http.StatusNotFound,
			`{"message":"Route POST:/rest/v1/projects/my-app/branches not found","error":"Not Found","statusCode":404}`,
			"req-404", "req-404",
		},
		"no header":                     {http.StatusConflict, exists, "", ""},
		"128 characters":                {http.StatusConflict, exists, longest, longest},
		"129 characters":                {http.StatusConflict, exists, longest + "r", ""},
		"a space":                       {http.StatusConflict, exists, "req 1", ""},
		"a character that is not ASCII": {http.StatusConflict, exists, "req-é", ""},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := answerServer(t, tt.status, tt.body, tt.id).Create(context.Background(), createProject,
				BranchCreateInput{Name: "feat/x"})
			require.Error(t, err)

			answer := AnswerOf(err)
			require.NotNil(t, answer, "an error answer is an AnswerError: %v", err)
			assert.Equal(t, tt.requestID, answer.RequestID)
		})
	}
}

func TestRequestID_IsBoundedVisibleASCII(t *testing.T) {
	t.Parallel()

	for value, want := range map[string]string{
		"0f8fad5b-d9cb-469f-a165-70867728950e": "0f8fad5b-d9cb-469f-a165-70867728950e",
		"!~":                                   "!~",
		"":                                     "",
		"a\tb":                                 "",
		"a\x00b":                               "",
		"a\x7fb":                               "",
		"a\x80b":                               "",
		strings.Repeat("x", 129):               "",
	} {
		header := http.Header{}
		header.Set("X-Request-Id", value)

		assert.Equal(t, want, requestID(header), "%q", value)
	}
}

func TestBranchService_Create_ErrorCarriesAKnownReason(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		status int
		body   string
		reason string
	}{
		"branch_exists": {
			http.StatusConflict,
			portalErrorBody("CONFLICT", "branch_exists", "The Project my-app has a Branch with the Git branch feat/x."),
			"branch_exists",
		},
		"branch_exists with the status phrase": {
			http.StatusConflict, errorBody("CONFLICT", "branch_exists"), "branch_exists",
		},
		"project_not_found": {
			http.StatusNotFound, portalErrorBody("NOT_FOUND", "project_not_found", "The namespace edp has no Project my-app."),
			"project_not_found",
		},
		"permission_denied": {
			http.StatusForbidden, portalErrorBody("FORBIDDEN", "permission_denied", "The Caller has no permission."),
			"permission_denied",
		},
		"invalid_input": {
			http.StatusBadRequest, portalErrorBody("BAD_REQUEST", "invalid_input", "The input is not valid."),
			"invalid_input",
		},
		"unauthenticated": {
			http.StatusUnauthorized, portalErrorBody("UNAUTHORIZED", "unauthenticated", "The token is not valid."),
			"unauthenticated",
		},
		"unknown tag": {
			http.StatusConflict, portalErrorBody("CONFLICT", "project_frozen", "The Project my-app is frozen."), "",
		},
		"unknown tag with the status phrase": {http.StatusConflict, errorBody("CONFLICT", "project_frozen"), ""},
		"no tag":                             {http.StatusInternalServerError, errorBody("INTERNAL_SERVER_ERROR", ""), ""},
		"not JSON":                           {http.StatusBadGateway, "<html>bad gateway</html>", ""},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := answerServer(t, tt.status, tt.body, "").Create(context.Background(), createProject,
				BranchCreateInput{Name: "feat/x"})

			answer := AnswerOf(err)
			require.NotNil(t, answer, "an error answer is an AnswerError: %v", err)
			assert.Equal(t, tt.reason, answer.Reason)
		})
	}
}

func TestBranchService_Create_AnswerErrorKeepsTheError(t *testing.T) {
	t.Parallel()

	_, err := answerServer(t, http.StatusConflict, errorBody("CONFLICT", "branch_exists"), "req-1").
		Create(context.Background(), createProject, BranchCreateInput{Name: "feat/x"})

	require.ErrorIs(t, err, ErrBranchExists)
	assert.EqualError(t, err, "branch 'feat/x' of project 'my-app' already exists")
}

func TestAnswerOf_NoAnswer(t *testing.T) {
	t.Parallel()

	assert.Nil(t, AnswerOf(nil))
	assert.Nil(t, AnswerOf(ErrUnauthorized))

	answer := &AnswerError{Err: ErrUnauthorized, Reason: "unauthenticated", RequestID: "req-1"}
	assert.Same(t, answer, AnswerOf(fmt.Errorf("authentication required: %w", answer)))
}

func TestBranchCreateTags_AreTheTagsOfTheRouteInTheContractCopy(t *testing.T) {
	t.Parallel()

	spec := readSpec(t)
	responses := specNode(t, spec, "paths", "/v1/projects/{project}/branches", "post", "responses").(map[string]any)

	want := map[string]bool{}

	for status, response := range responses {
		if strings.HasPrefix(status, "2") {
			continue
		}

		schema := specNode(t, response, "content", "application/json", "schema").(map[string]any)
		if ref, ok := schema["$ref"].(string); ok {
			name, found := strings.CutPrefix(ref, "#/components/schemas/")
			require.True(t, found, "status %s: $ref %s is not a component schema", status, ref)

			schema = specNode(t, spec, "components", "schemas", name).(map[string]any)
		}

		contractReasons(schema, want)
	}

	require.NotEmpty(t, want, "the route documents no tag")
	assert.Equal(t, slices.Sorted(mapKeys(want)), slices.Sorted(mapKeys(branchCreateTags)))

	for reason := range branchCreateReasons {
		assert.True(t, branchCreateTags[reason], "reason %s of branchCreateReasons is not a tag of the route", reason)
	}
}

func TestBranchCreateReasons_NotFoundWrapsErrNotFound(t *testing.T) {
	t.Parallel()

	err := checkBranchCreateResponse(http.StatusNotFound, []byte(errorBody("NOT_FOUND", "project_not_found")),
		createProject, "feat/x")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound match, got %v", err)
	}
}

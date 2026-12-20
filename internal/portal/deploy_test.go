package portal

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	deployDeployment = "my-pipeline"
	deployEnv        = "dev"
	pathDeploy       = "/rest/v1/deployments/" + deployDeployment + "/environments/" + deployEnv + "/deploys"

	deployCreatedBody = `{"kind":"created","pipelineRun":{"name":"deploy-my-pipeline-dev-a1b2","namespace":"edp",` +
		`"project":null,"branch":null,"sourceBranch":null,"changeNumber":null,"changeUrl":null,"author":"dev",` +
		`"type":"deploy","pipeline":"deploy","deployment":"my-pipeline","environment":"dev","status":"Pending",` +
		`"message":null,"startTime":null,"completionTime":null,"commitSha":null,"gitTag":null,"rerunOf":null,` +
		`"autoDeploy":false,"versions":[{"project":"my-app","version":"main-20260102-100000","customValues":true},` +
		`{"project":"my-lib","version":"1.2.3","customValues":null}],"origin":"live","portalUrl":null}}`
)

type deployRequest struct {
	method, path string
	body         map[string]any
}

func deployServer(t *testing.T, status int, body string) (*EnvDeployService, *[]deployRequest) {
	t.Helper()

	var requests []deployRequest

	client, closer := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)

		var fields map[string]any
		_ = json.Unmarshal(raw, &fields)

		requests = append(requests, deployRequest{r.Method, r.URL.EscapedPath(), fields})
		writeJSON(w, status, body)
	})
	t.Cleanup(closer)

	return NewEnvDeployService(client, "edp"), &requests
}

func deployInput(versions ...DeployVersion) DeployInput {
	return DeployInput{Deployment: deployDeployment, Environment: deployEnv, Versions: versions}
}

func TestEnvDeployService_Deploy_SendsOneCallWithTheBodyFields(t *testing.T) {
	t.Parallel()

	yes, no := true, false

	tests := map[string]struct {
		in   DeployInput
		want map[string]any
	}{
		"two projects without custom values": {
			in: deployInput(DeployVersion{Project: "my-app", Version: "1.0.0"}, DeployVersion{Project: "my-lib", Version: "2"}),
			want: map[string]any{"namespace": "edp", "versions": []any{
				map[string]any{"project": "my-app", "version": "1.0.0"},
				map[string]any{"project": "my-lib", "version": "2"},
			}},
		},
		"custom values true and false": {
			in: deployInput(
				DeployVersion{Project: "my-app", Version: "1.0.0", CustomValues: &yes},
				DeployVersion{Project: "my-lib", Version: "2", CustomValues: &no},
			),
			want: map[string]any{"namespace": "edp", "versions": []any{
				map[string]any{"project": "my-app", "version": "1.0.0", "customValues": true},
				map[string]any{"project": "my-lib", "version": "2", "customValues": false},
			}},
		},
		"custom values for one project": {
			in: deployInput(
				DeployVersion{Project: "my-app", Version: "1.0.0"},
				DeployVersion{Project: "my-lib", Version: "2", CustomValues: &yes},
			),
			want: map[string]any{"namespace": "edp", "versions": []any{
				map[string]any{"project": "my-app", "version": "1.0.0"},
				map[string]any{"project": "my-lib", "version": "2", "customValues": true},
			}},
		},
		"dry run": {
			in: DeployInput{
				Deployment: deployDeployment, Environment: deployEnv, DryRun: true,
				Versions: []DeployVersion{{Project: "my-app", Version: "1.0.0"}},
			},
			want: map[string]any{"namespace": "edp", "dryRun": true, "versions": []any{
				map[string]any{"project": "my-app", "version": "1.0.0"},
			}},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			svc, requests := deployServer(t, http.StatusCreated, deployCreatedBody)

			_, err := svc.Deploy(context.Background(), tt.in)
			require.NoError(t, err)

			assert.Equal(t, []deployRequest{{http.MethodPost, pathDeploy, tt.want}}, *requests)
		})
	}
}

func TestEnvDeployService_Deploy_Answers(t *testing.T) {
	t.Parallel()

	t.Run("created", func(t *testing.T) {
		t.Parallel()

		svc, _ := deployServer(t, http.StatusCreated, deployCreatedBody)

		got, err := svc.Deploy(context.Background(), deployInput(DeployVersion{Project: "my-app", Version: "1"}))
		require.NoError(t, err)
		require.NotNil(t, got.PipelineRun)
		assert.Equal(t, "deploy-my-pipeline-dev-a1b2", got.PipelineRun.Name)
		assert.Equal(t, "deploy", *got.PipelineRun.Type)
		require.Len(t, got.PipelineRun.Versions, 2)
		assert.True(t, *got.PipelineRun.Versions[0].CustomValues)
		assert.Nil(t, got.PipelineRun.Versions[1].CustomValues)
		assert.Nil(t, got.DryRunManifest)
	})

	t.Run("dry run", func(t *testing.T) {
		t.Parallel()

		svc, _ := deployServer(t, http.StatusCreated,
			`{"kind":"dryRun","manifest":{"apiVersion":"tekton.dev/v1","kind":"PipelineRun",`+
				`"metadata":{"generateName":"deploy-my-pipeline-dev-"}}}`)

		got, err := svc.Deploy(context.Background(), deployInput(DeployVersion{Project: "my-app", Version: "1"}))
		require.NoError(t, err)
		assert.Nil(t, got.PipelineRun)
		assert.Equal(t, "PipelineRun", got.DryRunManifest["kind"])
	})
}

var deployReasonCases = []struct {
	reason, code  string
	status        int
	portalMessage string
	sentinel      error
	phraseMessage string
}{
	{
		reason: "permission_denied", code: "FORBIDDEN", status: http.StatusForbidden,
		portalMessage: "The Caller has no permission to create PipelineRuns in the namespace edp. " +
			"A platform administrator gives this permission. A call with the same token fails.",
		sentinel:      ErrPermissionDenied,
		phraseMessage: "permission denied to deploy to environment 'dev' of deployment 'my-pipeline'",
	},
	{
		reason: "deployment_not_found", code: "NOT_FOUND", status: http.StatusNotFound,
		portalMessage: "The namespace edp has no Deployment my-pipeline.",
		sentinel:      ErrDeploymentNotFound,
		phraseMessage: "deployment 'my-pipeline' not found",
	},
	{
		reason: "environment_not_found", code: "NOT_FOUND", status: http.StatusNotFound,
		portalMessage: "The Deployment my-pipeline has no Environment dev.",
		sentinel:      ErrEnvNotFound,
		phraseMessage: "environment 'dev' not found in deployment 'my-pipeline'",
	},
	{
		reason: "version_not_found", code: "BAD_REQUEST", status: http.StatusBadRequest,
		portalMessage: "The Project my-app has no Version 0.0.0-nope in this Environment: the Version source is " +
			"the Branch main. The projects read of the Environment gives the Version source and the Latest version.",
		sentinel: ErrVersionNotFound,
		phraseMessage: "a Version of the request does not exist for its Project in environment 'dev' " +
			"of deployment 'my-pipeline'",
	},
	{
		reason: "deploy_in_progress", code: "CONFLICT", status: http.StatusConflict,
		portalMessage: "A Deploy run or a Clean run of this Environment is in progress: the PipelineRun " +
			"deploy-my-pipeline-dev-a1b2 in the namespace edp. Call again after this PipelineRun ends.",
		sentinel:      ErrPlatformReject,
		phraseMessage: "a deploy run or a clean run of environment 'dev' of deployment 'my-pipeline' is in progress",
	},
	{
		reason: "deploy_template_not_found", code: "CONFLICT", status: http.StatusConflict,
		portalMessage: "The Environment dev of the Deployment my-pipeline names the TriggerTemplate deploy-tt, " +
			"and the namespace edp has no TriggerTemplate with this name. " +
			"A platform administrator adds the TriggerTemplate or corrects the Environment.",
		sentinel: ErrPlatformReject,
		phraseMessage: "no usable deploy TriggerTemplate for environment 'dev' of deployment 'my-pipeline' " +
			"(platform misconfiguration)",
	},
	{
		reason: "deploy_template_misconfigured", code: "CONFLICT", status: http.StatusConflict,
		portalMessage: "The deploy TriggerTemplate deploy-tt has no resource template with metadata and spec. " +
			"A platform administrator corrects the TriggerTemplate.",
		sentinel: ErrPlatformReject,
		phraseMessage: "no usable deploy TriggerTemplate for environment 'dev' of deployment 'my-pipeline' " +
			"(platform misconfiguration)",
	},
	{
		reason: "project_version_missing", code: "BAD_REQUEST", status: http.StatusBadRequest,
		portalMessage: "The request has no Version for the Project my-lib of the Deployment my-pipeline. " +
			"Give one item in `versions` for each Project of the Deployment.",
		sentinel: ErrPlatformReject,
		phraseMessage: "the request has no Version for a Project of deployment 'my-pipeline'; " +
			"give one --version for each Project",
	},
	{
		reason: "project_not_in_deployment", code: "BAD_REQUEST", status: http.StatusBadRequest,
		portalMessage: "The Deployment my-pipeline does not deploy the Project other-app. " +
			"Give one item in `versions` for each Project of the Deployment, and no other item.",
		sentinel: ErrPlatformReject,
		phraseMessage: "the request names a Project that deployment 'my-pipeline' does not deploy; " +
			"give one --version for each Project of the deployment only",
	},
	{
		reason: "invalid_input", code: "BAD_REQUEST", status: http.StatusBadRequest,
		portalMessage: "The input is not valid. `versions.1.project` names a Project that an earlier item names.",
		sentinel:      ErrPlatformReject,
		phraseMessage: "the deploy request for environment 'dev' of deployment 'my-pipeline' is not valid",
	},
}

func TestCheckDeployResponse_Reasons(t *testing.T) {
	t.Parallel()

	for _, tc := range deployReasonCases {
		t.Run(tc.reason, func(t *testing.T) {
			t.Parallel()

			withMessage := checkDeployResponse(tc.status, []byte(portalErrorBody(tc.code, tc.reason, tc.portalMessage)),
				deployDeployment, deployEnv)
			require.ErrorIs(t, withMessage, tc.sentinel)
			assert.EqualError(t, withMessage, tc.portalMessage)

			withPhrase := checkDeployResponse(tc.status,
				[]byte(portalErrorBody(tc.code, tc.reason, http.StatusText(tc.status))), deployDeployment, deployEnv)
			require.ErrorIs(t, withPhrase, tc.sentinel)
			assert.EqualError(t, withPhrase, tc.phraseMessage)
		})
	}
}

func TestCheckDeployResponse_NotFoundTagsWrapNotFound(t *testing.T) {
	t.Parallel()

	notFound := []string{"deployment_not_found", "environment_not_found", "version_not_found"}

	for _, tc := range deployReasonCases {
		err := checkDeployResponse(tc.status, []byte(portalErrorBody(tc.code, tc.reason, tc.portalMessage)),
			deployDeployment, deployEnv)
		assert.Equal(t, slices.Contains(notFound, tc.reason), errors.Is(err, ErrNotFound), tc.reason)
	}
}

func TestEnvDeployService_Deploy_RefusalsSendOneCall(t *testing.T) {
	t.Parallel()

	for _, tc := range deployReasonCases {
		var calls int

		client, closer := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
			calls++

			writeJSON(w, tc.status, portalErrorBody(tc.code, tc.reason, tc.portalMessage))
		})

		_, err := NewEnvDeployService(client, "edp").Deploy(context.Background(),
			deployInput(DeployVersion{Project: "my-app", Version: "1"}))
		closer()

		require.ErrorIs(t, err, tc.sentinel, tc.reason)
		assert.Equal(t, 1, calls, tc.reason)
	}
}

func TestEnvDeployService_Deploy_OtherAnswers(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		status   int
		body     string
		sentinel error
		want     string
	}{
		"404 with no reason": {
			http.StatusNotFound, "not found", ErrEnvNotFound, "environment 'dev' not found in deployment 'my-pipeline'",
		},
		"route missing": {
			http.StatusNotFound,
			`{"message":"Route POST:` + pathDeploy + ` not found","error":"Not Found","statusCode":404}`,
			ErrPortalUnsupported,
			"portal has no endpoint for this command (Route POST:" + pathDeploy + " not found); upgrade the portal",
		},
		"unknown reason": {
			http.StatusConflict, portalErrorBody("CONFLICT", "brand_new_reason", "The Environment dev is frozen."),
			ErrPlatformReject, "The Environment dev is frozen.",
		},
		"403 with no reason": {http.StatusForbidden, "", ErrPermissionDenied, "permission denied"},
		"unauthorized":       {http.StatusUnauthorized, "", ErrUnauthorized, ErrUnauthorized.Error()},
		"server error": {
			http.StatusInternalServerError, errorBody("INTERNAL_SERVER_ERROR", ""), ErrUpstreamUnavailable,
			"upstream service unavailable: Internal Server Error",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			svc, requests := deployServer(t, tt.status, tt.body)

			got, err := svc.Deploy(context.Background(), deployInput(DeployVersion{Project: "my-app", Version: "1"}))
			require.ErrorIs(t, err, tt.sentinel)
			assert.EqualError(t, err, tt.want)
			assert.Nil(t, got)
			assert.Len(t, *requests, 1)
		})
	}
}

func TestEnvDeployService_Deploy_PathSegmentsAreEscaped(t *testing.T) {
	t.Parallel()

	svc, requests := deployServer(t, http.StatusCreated, deployCreatedBody)

	_, err := svc.Deploy(context.Background(), DeployInput{
		Deployment: "my-pipeline", Environment: "a/b", Versions: []DeployVersion{{Project: "my-app", Version: "1"}},
	})
	require.NoError(t, err)
	require.Len(t, *requests, 1)
	assert.Equal(t, "/rest/v1/deployments/my-pipeline/environments/a%2Fb/deploys", (*requests)[0].path)
}

func TestDeployInput_SendsEveryFieldOfTheRoute(t *testing.T) {
	t.Parallel()

	spec := readSpec(t)
	schema := specNode(t, spec, "paths", "/v1/deployments/{deployment}/environments/{environment}/deploys", "post",
		"requestBody", "content", "application/json", "schema").(map[string]any)
	item := specNode(t, schema, "properties", "versions", "items").(map[string]any)

	yes := true
	svc, requests := deployServer(t, http.StatusCreated, deployCreatedBody)

	_, err := svc.Deploy(context.Background(), DeployInput{
		Deployment: deployDeployment, Environment: deployEnv, DryRun: true,
		Versions: []DeployVersion{{Project: "my-app", Version: "1", CustomValues: &yes}},
	})
	require.NoError(t, err)
	require.Len(t, *requests, 1)

	body := (*requests)[0].body
	assert.Equal(t, slices.Sorted(mapKeys(properties(schema))), slices.Sorted(mapKeys(body)),
		"the fields of a deploy with every input differ from the request fields of the route")

	sentItem := body["versions"].([]any)[0].(map[string]any)
	assert.Equal(t, slices.Sorted(mapKeys(properties(item))), slices.Sorted(mapKeys(sentItem)),
		"the item of a version with every input differs from the item fields of the route")
}

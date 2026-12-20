package deploy

import (
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/KubeRocketCI/cli/internal/cmdutil"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/cmdtest"
)

const (
	deployment = "my-pipeline"
	env        = "dev"
	pathDeploy = "/v1/deployments/" + deployment + "/environments/" + env + "/deploys"

	createdBody = `{"kind":"created","pipelineRun":{"name":"deploy-my-pipeline-dev-a1b2","namespace":"ns",` +
		`"project":null,"branch":null,"sourceBranch":null,"changeNumber":null,"changeUrl":null,"author":"dev",` +
		`"type":"deploy","pipeline":"deploy","deployment":"my-pipeline","environment":"dev","status":"Pending",` +
		`"message":null,"startTime":null,"completionTime":null,"commitSha":null,"gitTag":null,` +
		`"rerunOf":null,"autoDeploy":false,"versions":[{"project":"my-app","version":"1.0.0","customValues":null},` +
		`{"project":"my-lib","version":"2.0.0","customValues":true}],"origin":"live","portalUrl":null}}`
)

type request struct {
	method, path string
	body         map[string]any
}

type portalCalls struct {
	mu       sync.Mutex
	requests []request
}

func (p *portalCalls) handler(status int, body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)

		var fields map[string]any
		_ = json.Unmarshal(raw, &fields)

		p.mu.Lock()
		p.requests = append(p.requests, request{r.Method, r.URL.EscapedPath(), fields})
		p.mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})
}

func (p *portalCalls) calls() []request {
	p.mu.Lock()
	defer p.mu.Unlock()

	return append([]request(nil), p.requests...)
}

func runDeploy(t *testing.T, body string, argv ...string) ([]request, *cmdutil.Factory, string, error) {
	t.Helper()

	portal := &portalCalls{}
	f, out := cmdtest.NewPortalFactory(t, portal.handler(http.StatusCreated, body))

	err := cmdtest.Execute(NewCmdDeploy, f, append([]string{deployment, env}, argv...))

	return portal.calls(), f, out.String(), err
}

func versionItem(project, version string, customValues ...bool) map[string]any {
	item := map[string]any{"project": project, "version": version}
	if len(customValues) > 0 {
		item["customValues"] = customValues[0]
	}

	return item
}

func TestDeploy_SendsOneItemForEachProjectWithCustomValuesOnlyWhereTheFlagNamesIt(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		args  []string
		items []any
	}{
		"two projects without custom values": {
			[]string{"--version", "my-app=1.0.0", "--version", "my-lib=2.0.0"},
			[]any{versionItem("my-app", "1.0.0"), versionItem("my-lib", "2.0.0")},
		},
		"custom values true for one project": {
			[]string{"--version", "my-app=1.0.0", "--version", "my-lib=2.0.0", "--custom-values", "my-lib=true"},
			[]any{versionItem("my-app", "1.0.0"), versionItem("my-lib", "2.0.0", true)},
		},
		"custom values true and false": {
			[]string{
				"--version", "my-app=1.0.0", "--version", "my-lib=2.0.0",
				"--custom-values", "my-app=false", "--custom-values", "my-lib=true",
			},
			[]any{versionItem("my-app", "1.0.0", false), versionItem("my-lib", "2.0.0", true)},
		},
		"the order of the flags is the order of the items": {
			[]string{"--version", "my-lib=2.0.0", "--version", "my-app=1.0.0"},
			[]any{versionItem("my-lib", "2.0.0"), versionItem("my-app", "1.0.0")},
		},
		"one project": {
			[]string{"--version", "my-app=main-20260102-100000"},
			[]any{versionItem("my-app", "main-20260102-100000")},
		},
		"a dotted project name": {
			[]string{"--version", "my.app=1_0.0-rc1"},
			[]any{versionItem("my.app", "1_0.0-rc1")},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			calls, _, _, err := runDeploy(t, createdBody, tc.args...)
			if err != nil {
				t.Fatalf("Execute: %v", err)
			}

			want := []request{{http.MethodPost, pathDeploy, map[string]any{"namespace": "ns", "versions": tc.items}}}
			if !reflect.DeepEqual(calls, want) {
				t.Errorf("requests = %+v, want %+v", calls, want)
			}
		})
	}
}

const dryRunBody = `{"kind":"dryRun","manifest":{"apiVersion":"tekton.dev/v1","kind":"PipelineRun",` +
	`"metadata":{"generateName":"deploy-my-pipeline-dev-","namespace":"ns"},"spec":{"pipelineRef":{"name":"deploy"}}}}`

func TestDeploy_DryRunSendsTheFlagAndPrintsTheManifest(t *testing.T) {
	t.Parallel()

	calls, _, out, err := runDeploy(t, dryRunBody, "--version", "my-app=1.0.0", "--dry-run")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	want := []request{{http.MethodPost, pathDeploy, map[string]any{
		"namespace": "ns", "dryRun": true, "versions": []any{versionItem("my-app", "1.0.0")},
	}}}
	if !reflect.DeepEqual(calls, want) {
		t.Errorf("requests = %+v, want %+v", calls, want)
	}

	const wantYAML = "apiVersion: tekton.dev/v1\n" +
		"kind: PipelineRun\n" +
		"metadata:\n" +
		"    generateName: deploy-my-pipeline-dev-\n" +
		"    namespace: ns\n" +
		"spec:\n" +
		"    pipelineRef:\n" +
		"        name: deploy\n"
	if out != wantYAML {
		t.Errorf("manifest mismatch:\ngot:\n%s\nwant:\n%s", out, wantYAML)
	}
}

func TestDeploy_DryRunPrintsTheManifestInTheJSONEnvelope(t *testing.T) {
	t.Parallel()

	_, _, out, err := runDeploy(t, dryRunBody, "--version", "my-app=1.0.0", "--dry-run", "-o", "json")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	var envelope struct {
		SchemaVersion string         `json:"schemaVersion"`
		Data          map[string]any `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &envelope); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, out)
	}

	if envelope.SchemaVersion != "1" || envelope.Data["kind"] != "PipelineRun" {
		t.Errorf("envelope = %+v", envelope)
	}
}

func TestDeploy_UsageErrorsSendNoCall(t *testing.T) {
	t.Parallel()

	tooLongVersion := "v" + strings.Repeat("1", 128)

	manyVersions := make([]string, 0, 2*501)
	for range 501 {
		manyVersions = append(manyVersions, "--version", "my-app=1")
	}

	cases := map[string]struct {
		argv []string
		want string
	}{
		"no arguments":             {nil, "requires a deployment and an env"},
		"one argument":             {[]string{deployment, "--version", "a=1"}, "requires a deployment and an env"},
		"three arguments":          {[]string{deployment, env, "extra", "--version", "a=1"}, "requires a deployment and an env"},
		"invalid deployment":       {[]string{"My_Pipeline", env, "--version", "a=1"}, "<deployment>"},
		"invalid environment":      {[]string{deployment, "Dev", "--version", "a=1"}, "<env>"},
		"no version":               {[]string{deployment, env}, "--version is required"},
		"version without equals":   {[]string{deployment, env, "--version", "my-app"}, `--version "my-app" must be <project>=<version>`},
		"version empty":            {[]string{deployment, env, "--version", ""}, `--version "" must be <project>=<version>`},
		"version empty project":    {[]string{deployment, env, "--version", "=1.0.0"}, "--version project must not be empty"},
		"version empty value":      {[]string{deployment, env, "--version", "my-app="}, `--version "my-app=": the version must not be empty`},
		"version invalid project":  {[]string{deployment, env, "--version", "My_App=1"}, "--version project must be a valid DNS-1123 name"},
		"version leading dash":     {[]string{deployment, env, "--version", "my-app=-1"}, `--version "my-app=-1": the version "-1" is not valid`},
		"version with a space":     {[]string{deployment, env, "--version", "my-app=1 2"}, `the version "1 2" is not valid`},
		"version with a slash":     {[]string{deployment, env, "--version", "my-app=feature/x"}, `the version "feature/x" is not valid`},
		"version with an equals":   {[]string{deployment, env, "--version", "my-app=a=b"}, `the version "a=b" is not valid`},
		"version too long":         {[]string{deployment, env, "--version", "my-app=" + tooLongVersion}, "at most 128 characters"},
		"project twice":            {[]string{deployment, env, "--version", "my-app=1", "--version", "my-app=2"}, "--version names the project my-app twice"},
		"project twice same value": {[]string{deployment, env, "--version", "my-app=1", "--version", "my-app=1"}, "--version names the project my-app twice"},
		"too many versions":        {append([]string{deployment, env}, manyVersions...), "at most 500 --version"},
		"custom values not boolean": {
			[]string{deployment, env, "--version", "my-app=1", "--custom-values", "my-app=yes"},
			`--custom-values "my-app=yes": the value must be true or false`,
		},
		"custom values 1":    {[]string{deployment, env, "--version", "my-app=1", "--custom-values", "my-app=1"}, "the value must be true or false"},
		"custom values TRUE": {[]string{deployment, env, "--version", "my-app=1", "--custom-values", "my-app=TRUE"}, "the value must be true or false"},
		"custom values empty": {
			[]string{deployment, env, "--version", "my-app=1", "--custom-values", "my-app="},
			"the value must be true or false",
		},
		"custom values without equals": {
			[]string{deployment, env, "--version", "my-app=1", "--custom-values", "my-app"},
			`--custom-values "my-app" must be <project>=true or <project>=false`,
		},
		"custom values empty project": {
			[]string{deployment, env, "--version", "my-app=1", "--custom-values", "=true"},
			"--custom-values project must not be empty",
		},
		"custom values twice": {
			[]string{
				deployment, env, "--version", "my-app=1", "--custom-values", "my-app=true", "--custom-values", "my-app=false",
			},
			"--custom-values names the project my-app twice",
		},
		"custom values for a project without a version": {
			[]string{deployment, env, "--version", "my-app=1", "--custom-values", "my-lib=true"},
			"--custom-values names the project my-lib, which has no --version",
		},
		"unknown format":    {[]string{deployment, env, "--version", "a=1", "-o", "xml"}, "unknown output format"},
		"dry run and table": {[]string{deployment, env, "--version", "a=1", "--dry-run", "-o", "table"}, "--dry-run cannot use -o table"},
		"yaml without dry":  {[]string{deployment, env, "--version", "a=1", "-o", "yaml"}, "-o yaml requires --dry-run"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			portal := &portalCalls{}
			f, out := cmdtest.NewPortalFactory(t, portal.handler(http.StatusCreated, createdBody))

			err := cmdtest.Execute(NewCmdDeploy, f, tc.argv)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want an error with %q, got %v", tc.want, err)
			}

			if calls := portal.calls(); len(calls) != 0 {
				t.Errorf("a usage error must send no call, got %+v", calls)
			}

			if out.Len() != 0 {
				t.Errorf("stdout = %q, want empty", out.String())
			}
		})
	}
}

func TestDeploy_TablePrintsTheCreatedRunAndTheFollowHint(t *testing.T) {
	t.Parallel()

	_, f, out, err := runDeploy(t, createdBody, "--version", "my-app=1.0.0", "--version", "my-lib=2.0.0")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	const want = "NAME                          STATUS    PROJECT   CHANGE   AUTHOR   TYPE     STARTED   DURATION\n" +
		"deploy-my-pipeline-dev-a1b2   Pending   -         -        dev      deploy   -         -\n"
	if out != want {
		t.Errorf("table mismatch:\ngot:\n%s\nwant:\n%s", out, want)
	}

	const wantHint = "follow the run: krci pipelinerun get deploy-my-pipeline-dev-a1b2 --wait"
	if got := cmdtest.Stderr(f); !strings.Contains(got, wantHint) {
		t.Errorf("stderr = %q, want it to hold %q", got, wantHint)
	}
}

func TestDeploy_JSONPrintsTheCreatedRunInTheEnvelope(t *testing.T) {
	t.Parallel()

	_, f, out, err := runDeploy(t, createdBody, "--version", "my-app=1.0.0", "-o", "json")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	var envelope struct {
		SchemaVersion string `json:"schemaVersion"`
		Data          struct {
			Name        string `json:"name"`
			Status      string `json:"status"`
			Type        string `json:"type"`
			Deployment  string `json:"deployment"`
			Environment string `json:"environment"`
			Versions    []struct {
				Project      string `json:"project"`
				Version      string `json:"version"`
				CustomValues *bool  `json:"customValues"`
			} `json:"versions"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &envelope); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, out)
	}

	got := envelope.Data
	if envelope.SchemaVersion != "1" || got.Name != "deploy-my-pipeline-dev-a1b2" || got.Status != "Pending" ||
		got.Type != "deploy" || got.Deployment != deployment || got.Environment != env || len(got.Versions) != 2 ||
		got.Versions[0].CustomValues != nil || got.Versions[1].CustomValues == nil || !*got.Versions[1].CustomValues {
		t.Errorf("envelope = %+v", envelope)
	}

	if got := cmdtest.Stderr(f); got != "" {
		t.Errorf("stderr = %q, want empty under -o json", got)
	}
}

func TestDeploy_ErrorOutput(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		status int
		body   string
		want   string
	}{
		"permission_denied": {
			http.StatusForbidden,
			`{"error":{"code":"FORBIDDEN","reason":"permission_denied","message":` +
				`"The Caller has no permission to create PipelineRuns in the namespace ns. ` +
				`A platform administrator gives this permission. A call with the same token fails."}}`,
			"The Caller has no permission to create PipelineRuns in the namespace ns. " +
				"A platform administrator gives this permission. A call with the same token fails.",
		},
		"deployment_not_found": {
			http.StatusNotFound,
			`{"error":{"code":"NOT_FOUND","reason":"deployment_not_found","message":` +
				`"The namespace ns has no Deployment my-pipeline."}}`,
			"The namespace ns has no Deployment my-pipeline.",
		},
		"environment_not_found": {
			http.StatusNotFound,
			`{"error":{"code":"NOT_FOUND","reason":"environment_not_found","message":` +
				`"The Deployment my-pipeline has no Environment dev."}}`,
			"The Deployment my-pipeline has no Environment dev.",
		},
		"version_not_found": {
			http.StatusBadRequest,
			`{"error":{"code":"BAD_REQUEST","reason":"version_not_found","message":` +
				`"The Project my-app has no Version 1.0.0 in this Environment: the Version source is the Branch main. ` +
				`The projects read of the Environment gives the Version source and the Latest version."}}`,
			"The Project my-app has no Version 1.0.0 in this Environment: the Version source is the Branch main. " +
				"The projects read of the Environment gives the Version source and the Latest version.",
		},
		"deploy_in_progress": {
			http.StatusConflict,
			`{"error":{"code":"CONFLICT","reason":"deploy_in_progress","message":` +
				`"A Deploy run or a Clean run of this Environment is in progress: the PipelineRun deploy-my-pipeline-dev-k3m4 ` +
				`in the namespace ns. Call again after this PipelineRun ends."}}`,
			"A Deploy run or a Clean run of this Environment is in progress: the PipelineRun deploy-my-pipeline-dev-k3m4 " +
				"in the namespace ns. Call again after this PipelineRun ends.",
		},
		"deploy_template_not_found": {
			http.StatusConflict,
			`{"error":{"code":"CONFLICT","reason":"deploy_template_not_found","message":` +
				`"The Environment dev of the Deployment my-pipeline names the TriggerTemplate deploy-tt, and the namespace ns ` +
				`has no TriggerTemplate with this name. A platform administrator adds the TriggerTemplate or corrects the Environment."}}`,
			"The Environment dev of the Deployment my-pipeline names the TriggerTemplate deploy-tt, and the namespace ns " +
				"has no TriggerTemplate with this name. A platform administrator adds the TriggerTemplate or corrects the Environment.",
		},
		"deploy_template_misconfigured": {
			http.StatusConflict,
			`{"error":{"code":"CONFLICT","reason":"deploy_template_misconfigured","message":` +
				`"The deploy TriggerTemplate deploy-tt has no resource template with metadata and spec. ` +
				`A platform administrator corrects the TriggerTemplate."}}`,
			"The deploy TriggerTemplate deploy-tt has no resource template with metadata and spec. " +
				"A platform administrator corrects the TriggerTemplate.",
		},
		"project_version_missing": {
			http.StatusBadRequest,
			`{"error":{"code":"BAD_REQUEST","reason":"project_version_missing","message":` +
				`"The request has no Version for the Project my-lib of the Deployment my-pipeline. ` +
				`Give one item in ` + "`versions`" + ` for each Project of the Deployment."}}`,
			"The request has no Version for the Project my-lib of the Deployment my-pipeline. " +
				"Give one item in `versions` for each Project of the Deployment.",
		},
		"project_not_in_deployment": {
			http.StatusBadRequest,
			`{"error":{"code":"BAD_REQUEST","reason":"project_not_in_deployment","message":` +
				`"The Deployment my-pipeline does not deploy the Project other-app. ` +
				`Give one item in ` + "`versions`" + ` for each Project of the Deployment, and no other item."}}`,
			"The Deployment my-pipeline does not deploy the Project other-app. " +
				"Give one item in `versions` for each Project of the Deployment, and no other item.",
		},
		"route missing": {
			http.StatusNotFound,
			`{"message":"Route POST:/rest/v1/deployments/my-pipeline/environments/dev/deploys not found",` +
				`"error":"Not Found","statusCode":404}`,
			"portal has no endpoint for this command " +
				"(Route POST:/rest/v1/deployments/my-pipeline/environments/dev/deploys not found); upgrade the portal",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cmdtest.CheckErrorOutput(t, NewCmdDeploy, cmdtest.PortalReply(tc.status, tc.body),
				[]string{deployment, env, "--version", "my-app=1.0.0"}, tc.want)
		})
	}
}

func TestDeploy_HelpNamesWhereToFindTheVersionsAndHowToFollowTheRun(t *testing.T) {
	t.Parallel()

	cmd := NewCmdDeploy(cmdtest.NewFactory(), nil)
	help := cmd.Long + "\n" + cmd.Example

	for _, fragment := range []string{
		"--version", "--custom-values", "--dry-run", "-o json", "--namespace",
		"krci env projects", "krci project versions", "krci pipelinerun get",
	} {
		if !strings.Contains(help, fragment) {
			t.Errorf("help text missing %q", fragment)
		}
	}

	for _, name := range []string{"version", "custom-values", "dry-run", "output"} {
		if cmd.Flags().Lookup(name) == nil {
			t.Errorf("--%s flag is missing", name)
		}
	}

	for _, name := range []string{"wait", "follow", "timeout", "label", "param", "branch"} {
		if cmd.Flags().Lookup(name) != nil {
			t.Errorf("--%s flag must NOT be exposed", name)
		}
	}
}

func TestDeploy_OptionsReachTheRunFunction(t *testing.T) {
	t.Parallel()

	opts, err := cmdtest.RunCmd(t, NewCmdDeploy, []string{
		deployment, env, "--version", "my-app=1.0.0", "--custom-values", "my-app=true", "--dry-run", "-o", "json",
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if opts.Deployment != deployment || opts.Env != env || !opts.DryRun || opts.OutputFormat != "json" ||
		!reflect.DeepEqual(opts.Versions, []string{"my-app=1.0.0"}) ||
		!reflect.DeepEqual(opts.CustomValues, []string{"my-app=true"}) {
		t.Errorf("options = %+v", opts)
	}
}

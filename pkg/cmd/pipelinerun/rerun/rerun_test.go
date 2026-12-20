package rerun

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
	sourceRun = "build-my-app-main-f9x8y"
	pathRerun = "/v1/pipelineruns/" + sourceRun + "/reruns"

	createdBody = `{"kind":"created","pipelineRun":{"name":"build-my-app-main-r9e5t","namespace":"ns",` +
		`"project":"my-app","branch":"main","sourceBranch":null,"changeNumber":null,"changeUrl":null,"author":null,` +
		`"type":"build","pipeline":"my-app-build","deployment":null,"environment":null,"status":"Pending",` +
		`"message":null,"startTime":"2026-01-02T10:00:00Z","completionTime":null,"commitSha":null,` +
		`"rerunOf":"` + sourceRun + `","autoDeploy":false,"versions":null,"origin":"live","portalUrl":null}}`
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

func runRerun(t *testing.T, body string, argv ...string) ([]request, *cmdutil.Factory, string, error) {
	t.Helper()

	portal := &portalCalls{}
	f, out := cmdtest.NewPortalFactory(t, portal.handler(http.StatusCreated, body))

	err := cmdtest.Execute(NewCmdRerun, f, argv)

	return portal.calls(), f, out.String(), err
}

func TestRerun_SendsOneCallWithTheNamespaceOfTheCommand(t *testing.T) {
	t.Parallel()

	calls, _, _, err := runRerun(t, createdBody, sourceRun)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	want := []request{{http.MethodPost, pathRerun, map[string]any{"namespace": "ns"}}}
	if !reflect.DeepEqual(calls, want) {
		t.Errorf("requests = %+v, want %+v", calls, want)
	}
}

func TestRerun_SendsTheParams(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		args   []string
		params map[string]any
	}{
		"one param":  {[]string{"--param", "git-revision=main"}, map[string]any{"git-revision": "main"}},
		"two params": {[]string{"--param", "a=1", "--param", "b=2"}, map[string]any{"a": "1", "b": "2"}},
		"value with equals sign and comma": {
			[]string{"--param", "token=abc=def==", "--param", "items=v1,v2"},
			map[string]any{"token": "abc=def==", "items": "v1,v2"},
		},
		"empty value": {[]string{"--param", "k="}, map[string]any{"k": ""}},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			calls, _, _, err := runRerun(t, createdBody, append([]string{sourceRun}, tc.args...)...)
			if err != nil {
				t.Fatalf("Execute: %v", err)
			}

			want := []request{{http.MethodPost, pathRerun, map[string]any{"namespace": "ns", "params": tc.params}}}
			if !reflect.DeepEqual(calls, want) {
				t.Errorf("requests = %+v, want %+v", calls, want)
			}
		})
	}
}

const dryRunBody = `{"kind":"dryRun","manifest":{"apiVersion":"tekton.dev/v1","kind":"PipelineRun",` +
	`"metadata":{"generateName":"build-my-app-main-","namespace":"ns"},"spec":{"pipelineRef":{"name":"my-app-build"}}}}`

func TestRerun_DryRunSendsTheFlagAndPrintsTheManifest(t *testing.T) {
	t.Parallel()

	calls, _, out, err := runRerun(t, dryRunBody, sourceRun, "--dry-run", "--param", "a=1")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	want := []request{{http.MethodPost, pathRerun, map[string]any{
		"namespace": "ns", "params": map[string]any{"a": "1"}, "dryRun": true,
	}}}
	if !reflect.DeepEqual(calls, want) {
		t.Errorf("requests = %+v, want %+v", calls, want)
	}

	const wantYAML = "apiVersion: tekton.dev/v1\n" +
		"kind: PipelineRun\n" +
		"metadata:\n" +
		"    generateName: build-my-app-main-\n" +
		"    namespace: ns\n" +
		"spec:\n" +
		"    pipelineRef:\n" +
		"        name: my-app-build\n"
	if out != wantYAML {
		t.Errorf("manifest mismatch:\ngot:\n%s\nwant:\n%s", out, wantYAML)
	}
}

func TestRerun_DryRunPrintsTheManifestInTheJSONEnvelope(t *testing.T) {
	t.Parallel()

	_, _, out, err := runRerun(t, dryRunBody, sourceRun, "--dry-run", "-o", "json")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	var env struct {
		SchemaVersion string         `json:"schemaVersion"`
		Data          map[string]any `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, out)
	}

	if env.SchemaVersion != "1" || env.Data["kind"] != "PipelineRun" {
		t.Errorf("envelope = %+v", env)
	}
}

func TestRerun_UsageErrorsSendNoCall(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		args []string
		want string
	}{
		"no name":             {nil, "requires a pipeline run name"},
		"two names":           {[]string{sourceRun, "other-run"}, "requires a pipeline run name"},
		"empty name":          {[]string{""}, "<name> must not be empty"},
		"invalid name":        {[]string{"Build_Run"}, "DNS-1123"},
		"param without equal": {[]string{sourceRun, "--param", "keywithoutvalue"}, "parameter must be key=value"},
		"param empty key":     {[]string{sourceRun, "--param", "=value"}, "parameter key must not be empty"},
		"param twice":         {[]string{sourceRun, "--param", "k=v1", "--param", "k=v2"}, "duplicate parameter"},
		"unknown format":      {[]string{sourceRun, "-o", "xml"}, "unknown output format"},
		"dry run and table":   {[]string{sourceRun, "--dry-run", "-o", "table"}, "--dry-run cannot use -o table"},
		"yaml without dry":    {[]string{sourceRun, "-o", "yaml"}, "-o yaml requires --dry-run"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			calls, _, out, err := runRerun(t, createdBody, tc.args...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want an error with %q, got %v", tc.want, err)
			}

			if len(calls) != 0 {
				t.Errorf("a usage error must send no call, got %+v", calls)
			}

			if out != "" {
				t.Errorf("stdout = %q, want empty", out)
			}
		})
	}
}

const pendingBody = `{"kind":"created","pipelineRun":{"name":"build-my-app-main-r9e5t","namespace":"ns",` +
	`"project":"my-app","branch":"main","type":"build","pipeline":"my-app-build","status":"Pending",` +
	`"startTime":null,"completionTime":null,"rerunOf":"` + sourceRun + `","origin":"live"}}`

func TestRerun_TablePrintsTheCreatedRunAndTheFollowHint(t *testing.T) {
	t.Parallel()

	_, f, out, err := runRerun(t, pendingBody, sourceRun)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	const want = "NAME                      STATUS    PROJECT   CHANGE   AUTHOR   TYPE    STARTED   DURATION\n" +
		"build-my-app-main-r9e5t   Pending   my-app    -        -        build   -         -\n"
	if out != want {
		t.Errorf("table mismatch:\ngot:\n%s\nwant:\n%s", out, want)
	}

	const wantHint = "follow the run: krci pipelinerun get build-my-app-main-r9e5t --wait"
	if got := cmdtest.Stderr(f); !strings.Contains(got, wantHint) {
		t.Errorf("stderr = %q, want it to hold %q", got, wantHint)
	}
}

func TestRerun_JSONPrintsTheCreatedRunInTheEnvelope(t *testing.T) {
	t.Parallel()

	_, f, out, err := runRerun(t, createdBody, sourceRun, "-o", "json")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	var env struct {
		SchemaVersion string `json:"schemaVersion"`
		Data          struct {
			Name     string `json:"name"`
			Status   string `json:"status"`
			RerunOf  string `json:"rerunOf"`
			Type     string `json:"type"`
			Pipeline string `json:"pipeline"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, out)
	}

	if env.SchemaVersion != "1" || env.Data.Name != "build-my-app-main-r9e5t" || env.Data.Status != "Pending" ||
		env.Data.RerunOf != sourceRun || env.Data.Type != "build" || env.Data.Pipeline != "my-app-build" {
		t.Errorf("envelope = %+v", env)
	}

	if got := cmdtest.Stderr(f); got != "" {
		t.Errorf("stderr = %q, want empty under -o json", got)
	}
}

func TestRerun_JSONOfADeployRunPassesAutoDeployAndVersions(t *testing.T) {
	t.Parallel()

	const deployRun = "deploy-demo-dev-k4m2p"

	body := `{"kind":"created","pipelineRun":{"name":"deploy-demo-dev-w7x8y","namespace":"ns","type":"deploy",` +
		`"pipeline":"deploy","deployment":"demo","environment":"dev","status":"Pending","rerunOf":"` + deployRun + `",` +
		`"autoDeploy":true,"versions":[{"project":"payments-api","version":"1.4.0-SNAPSHOT.8","customValues":null}],` +
		`"origin":"live"}}`

	portal := &portalCalls{}
	f, out := cmdtest.NewPortalFactory(t, portal.handler(http.StatusCreated, body))

	if err := cmdtest.Execute(NewCmdRerun, f, []string{deployRun, "-o", "json"}); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	var env struct {
		Data struct {
			AutoDeploy bool `json:"autoDeploy"`
			Versions   []struct {
				Project      string `json:"project"`
				Version      string `json:"version"`
				CustomValues *bool  `json:"customValues"`
			} `json:"versions"`
		} `json:"data"`
	}
	if err := json.Unmarshal(out.Bytes(), &env); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, out)
	}

	if !env.Data.AutoDeploy || len(env.Data.Versions) != 1 || env.Data.Versions[0].Project != "payments-api" ||
		env.Data.Versions[0].Version != "1.4.0-SNAPSHOT.8" || env.Data.Versions[0].CustomValues != nil {
		t.Errorf("envelope = %+v", env)
	}
}

func TestRerun_ErrorOutput(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		status int
		body   string
		want   string
	}{
		"managed_param_override": {
			http.StatusBadRequest,
			`{"error":{"code":"BAD_REQUEST","reason":"managed_param_override","message":` +
				`"The Portal manages the parameter git-source-url for this run type. Remove it from the request."}}`,
			"The Portal manages the parameter git-source-url for this run type. Remove it from the request. " +
				"krci pipelinerun start sets any parameter.",
		},
		"param_not_declared": {
			http.StatusBadRequest,
			`{"error":{"code":"BAD_REQUEST","reason":"param_not_declared","message":` +
				`"The Pipeline my-app-build does not declare the parameter nope as a text parameter. ` +
				`Remove it from the request or choose a declared text parameter."}}`,
			"The Pipeline my-app-build does not declare the parameter nope as a text parameter. " +
				"Remove it from the request or choose a declared text parameter.",
		},
		"pipelinerun_not_found": {
			http.StatusNotFound,
			`{"error":{"code":"NOT_FOUND","reason":"pipelinerun_not_found","message":` +
				`"The namespace ns has no PipelineRun build-my-app-main-f9x8y. The list call gives the PipelineRun names."}}`,
			"The namespace ns has no PipelineRun build-my-app-main-f9x8y. The list call gives the PipelineRun names.",
		},
		"build_in_progress": {
			http.StatusConflict,
			`{"error":{"code":"CONFLICT","reason":"build_in_progress","message":` +
				`"A build of this Branch is in progress: the PipelineRun build-my-app-main-k3m4n in the namespace ns. ` +
				`Start a new build after this PipelineRun ends."}}`,
			"A build of this Branch is in progress: the PipelineRun build-my-app-main-k3m4n in the namespace ns. " +
				"Start a new build after this PipelineRun ends.",
		},
		"permission_denied": {
			http.StatusForbidden,
			`{"error":{"code":"FORBIDDEN","reason":"permission_denied","message":` +
				`"The Caller has no permission to create pipelineruns in the namespace ns. ` +
				`A platform administrator gives this permission. A call with the same token fails."}}`,
			"The Caller has no permission to create pipelineruns in the namespace ns. " +
				"A platform administrator gives this permission. A call with the same token fails.",
		},
		"route missing": {
			http.StatusNotFound,
			`{"message":"Route POST:/rest/v1/pipelineruns/build-my-app-main-f9x8y/reruns not found","error":"Not Found",` +
				`"statusCode":404}`,
			"portal has no endpoint for this command " +
				"(Route POST:/rest/v1/pipelineruns/build-my-app-main-f9x8y/reruns not found); upgrade the portal",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			cmdtest.CheckErrorOutput(t, NewCmdRerun, cmdtest.PortalReply(tc.status, tc.body), []string{sourceRun}, tc.want)
		})
	}
}

func TestRerun_HelpHasFlagsAndRevisionRules(t *testing.T) {
	t.Parallel()

	cmd := NewCmdRerun(cmdtest.NewFactory(), nil)
	help := cmd.Long + "\n" + cmd.Example

	for _, fragment := range []string{
		"--param", "--dry-run", "-o json", "--namespace",
		"GitLab", "same commit", "current head", "/recheck",
		"krci pipelinerun start", "krci project build", "krci pipelinerun get",
	} {
		if !strings.Contains(help, fragment) {
			t.Errorf("help text missing %q", fragment)
		}
	}

	for _, name := range []string{"param", "dry-run", "output"} {
		if cmd.Flags().Lookup(name) == nil {
			t.Errorf("--%s flag is missing", name)
		}
	}

	for _, name := range []string{"wait", "follow", "timeout", "label", "rerun-of"} {
		if cmd.Flags().Lookup(name) != nil {
			t.Errorf("--%s flag must NOT be exposed", name)
		}
	}
}

func TestRerun_HelpSaysADryRunSkipsTheRefusals(t *testing.T) {
	t.Parallel()

	cmd := NewCmdRerun(cmdtest.NewFactory(), nil)

	if !strings.Contains(cmd.Long, "--dry-run is not refused") {
		t.Errorf("help text does not say that --dry-run skips the refusals:\n%s", cmd.Long)
	}
}

func TestRerun_SupersededBuildRunGetsTheBuildHint(t *testing.T) {
	t.Parallel()

	const message = "A newer Build run of this Branch exists: the PipelineRun build-my-app-main-r9e5t in the namespace ns. " +
		"A Rerun of the PipelineRun build-my-app-main-f9x8y can build an old commit again. " +
		"Start a new build of the Branch, or Rerun the newer PipelineRun."

	for runType, want := range map[string]string{
		"build":  message + " Start a new Build run with krci project build.",
		"deploy": message,
	} {
		t.Run(runType, func(t *testing.T) {
			t.Parallel()

			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")

				if r.Method == http.MethodGet {
					_, _ = w.Write([]byte(`{"name":"` + sourceRun + `","namespace":"ns","type":"` + runType + `",` +
						`"status":"Succeeded","origin":"live","results":[],"tasks":[],"failureCause":null}`))

					return
				}

				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(`{"error":{"code":"CONFLICT","reason":"rerun_superseded","message":"` + message + `"}}`))
			})

			cmdtest.CheckErrorOutput(t, NewCmdRerun, handler, []string{sourceRun}, want)
		})
	}
}

package list

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/KubeRocketCI/cli/pkg/cmd/internal/cmdtest"
)

func TestList_FlagValidation(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		args []string
		want string
	}{
		"unknown status": {
			[]string{"--status", "bogus"},
			"invalid --status=bogus; must be one of Pending, Running, Cancelling, Succeeded, Failed, Timeout, " +
				"Cancelled, Unknown",
		},
		"empty status":           {[]string{"--status", ""}, "invalid --status=; must be one of Pending"},
		"pr without project":     {[]string{"--pr", "42"}, "--pr requires --project"},
		"zero pr":                {[]string{"--project", "my-app", "--pr", "0"}, "--pr must be a positive number"},
		"branch without project": {[]string{"--branch", "main"}, "--branch requires --project"},
		"source branch without project": {
			[]string{"--source-branch", "feature-x"}, "--source-branch requires --project",
		},
		"empty source branch": {
			[]string{"--project", "my-app", "--source-branch", ""}, "--source-branch requires a non-empty value",
		},
		"env without deployment": {[]string{"--env", "dev"}, "--env requires --deployment"},
		"empty project":          {[]string{"--project", ""}, "--project requires a non-empty value"},
		"empty project with pr":  {[]string{"--project", "", "--pr", "5"}, "--project requires a non-empty value"},
		"empty author":           {[]string{"--author", ""}, "--author requires a non-empty value"},
		"empty branch": {
			[]string{"--project", "my-app", "--branch", ""}, "--branch requires a non-empty value",
		},
		"empty type":         {[]string{"--type", ""}, "--type requires a non-empty value"},
		"empty cursor":       {[]string{"--cursor", ""}, "--cursor requires a non-empty value"},
		"empty deployment":   {[]string{"--deployment", ""}, "--deployment must not be empty"},
		"empty env":          {[]string{"--deployment", "demo", "--env", ""}, "--env must not be empty"},
		"invalid deployment": {[]string{"--deployment", "Demo_1"}, "--deployment is not a valid deployment name: use lowercase"},
		"invalid env":        {[]string{"--deployment", "demo", "--env", "dev.eu"}, "--env is not a valid environment name: use lowercase"},
		"invalid project":    {[]string{"--project", "My_App"}, "--project is not a valid project name: use lowercase"},
		"64-char project": {
			[]string{"--project", strings.Repeat("a", 64)}, "--project is not a valid project name: use at most 63 characters",
		},
		"invalid type": {[]string{"--type", "Build"}, "--type is not a valid pipeline type: use lowercase"},
		"64-char type": {
			[]string{"--type", strings.Repeat("a", 64)}, "--type is not a valid pipeline type: use at most 63 characters",
		},
		"64-char deployment": {
			[]string{"--deployment", strings.Repeat("a", 64)},
			"--deployment is not a valid deployment name: use at most 63 characters",
		},
		"64-char env": {
			[]string{"--deployment", "demo", "--env", strings.Repeat("a", 64)},
			"--env is not a valid environment name: use at most 63 characters",
		},
		"positional arguments":   {[]string{"demo", "dev"}, `unknown command "demo"`},
		"zero limit":             {[]string{"--limit", "0"}, "--limit must be 1 to 50"},
		"limit over the maximum": {[]string{"--limit", "51"}, "--limit must be 1 to 50"},
		"project with type deploy": {
			[]string{"--project", "my-app", "--type", "deploy"},
			"--type deploy does not work with --project: deploy runs carry no project; use --deployment and --env, " +
				"and find them with: krci project deployments my-app",
		},
		"project with type clean": {
			[]string{"--project", "my-app", "--type", "clean"}, "--type clean does not work with --project",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			opts, err := cmdtest.RunCmd(t, NewCmdList, tc.args)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error %q, got %v", tc.want, err)
			}

			if opts != nil {
				t.Error("runF must not be reached on invalid input")
			}
		})
	}
}

func TestList_Accepts63CharDeploymentAndEnv(t *testing.T) {
	t.Parallel()

	name := strings.Repeat("a", 63)

	opts, err := cmdtest.RunCmd(t, NewCmdList, []string{"--deployment", name, "--env", name})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if opts.Deployment != name || opts.Env != name {
		t.Fatalf("Deployment, Env = %q, %q, want the 63-char name", opts.Deployment, opts.Env)
	}
}

func TestList_StatusTakesTheContractSpelling(t *testing.T) {
	t.Parallel()

	opts, err := cmdtest.RunCmd(t, NewCmdList, []string{"--status", "running"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if opts.Status != "Running" {
		t.Fatalf("Status = %q, want Running", opts.Status)
	}
}

func TestList_FlagsReachTheListCall(t *testing.T) {
	t.Parallel()

	var (
		calls int
		query url.Values
	)

	f, out := cmdtest.NewPortalFactory(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		query = r.URL.Query()

		if r.URL.Path != "/v1/pipelineruns" {
			t.Errorf("path = %s", r.URL.Path)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[],"nextCursor":null,"archive":"ready"}`))
	}))

	err := cmdtest.Execute(NewCmdList, f, []string{
		"--project", "my-app", "--pr", "42", "--author", "dev", "--branch", "main", "--source-branch", "feature/x",
		"--type", "review", "--status", "failed", "--deployment", "demo", "--env", "dev", "--limit", "5",
		"--cursor", "c1", "-o", "json",
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	want := url.Values{
		"project": {"my-app"}, "changeNumber": {"42"}, "author": {"dev"}, "branch": {"main"},
		"sourceBranch": {"feature/x"}, "type": {"review"}, "status": {"Failed"}, "deployment": {"demo"},
		"environment": {"dev"}, "limit": {"5"}, "cursor": {"c1"}, "namespace": {"ns"},
	}

	if calls != 1 || query.Encode() != want.Encode() {
		t.Errorf("calls = %d, query = %s; want 1 call with %s", calls, query.Encode(), want.Encode())
	}

	if want := `"items": []`; !strings.Contains(out.String(), want) {
		t.Errorf("want %s in:\n%s", want, out.String())
	}
}

func TestList_TableMeasuresARunInProgressToTheFactoryClock(t *testing.T) {
	t.Parallel()

	f, out := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusOK, `{"items":[{
		"name":"build-my-app-live1","namespace":"ns","project":"my-app","branch":"main","changeNumber":null,
		"changeUrl":null,"author":null,"type":"build","pipeline":"p","status":"Running","message":null,
		"startTime":"2024-01-01T10:10:00Z","completionTime":null,"commitSha":null,"origin":"live","portalUrl":null
	}],"nextCursor":"c2","archive":"unreachable"}`))
	f.Now = func() time.Time { return time.Date(2024, time.January, 1, 10, 12, 3, 0, time.UTC) }

	if err := cmdtest.Execute(NewCmdList, f, nil); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if want := "2m 3s"; !strings.Contains(out.String(), want) {
		t.Errorf("want %s, got:\n%s", want, out.String())
	}

	stderr := cmdtest.Stderr(f)
	for _, want := range []string{"the run history does not answer", "Showing 1 run, newest first; more exist."} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr misses %q:\n%s", want, stderr)
		}
	}
}

// deployPage holds a manual Deploy run, an AutoDeploy run and a Build run.
const deployPage = `{"items":[
	{"name":"deploy-demo-dev-m1n2o","namespace":"ns","project":null,"type":"deploy","pipeline":"deploy",
	 "deployment":"demo","environment":"dev","status":"Succeeded","startTime":"2024-01-01T10:00:00Z",
	 "completionTime":"2024-01-01T10:01:00Z","rerunOf":null,"autoDeploy":false,
	 "versions":[{"project":"payments-api","version":"1.4.0-SNAPSHOT.8","customValues":true}],
	 "origin":"live","portalUrl":null},
	{"name":"deploy-demo-dev-p3q4r","namespace":"ns","project":null,"type":"deploy","pipeline":"deploy",
	 "deployment":"demo","environment":"dev","status":"Succeeded","startTime":"2024-01-01T11:00:00Z",
	 "completionTime":"2024-01-01T11:01:00Z","rerunOf":null,"autoDeploy":true,
	 "versions":[{"project":"payments-api","version":"1.4.0-SNAPSHOT.9","customValues":null}],
	 "origin":"live","portalUrl":null},
	{"name":"build-my-app-main-s5t6u","namespace":"ns","project":"my-app","type":"build","pipeline":"my-app-build",
	 "status":"Succeeded","startTime":"2024-01-01T12:00:00Z","completionTime":"2024-01-01T12:01:00Z","rerunOf":null,
	 "autoDeploy":false,"versions":null,"origin":"live","portalUrl":null}
],"nextCursor":null,"archive":"ready"}`

func TestList_JSONPassesAutoDeployAndVersionsAsTheAPIAnswers(t *testing.T) {
	t.Parallel()

	f, out := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusOK, deployPage))

	if err := cmdtest.Execute(NewCmdList, f, []string{"-o", "json"}); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	var got struct {
		Items []struct {
			Name       string          `json:"name"`
			AutoDeploy bool            `json:"autoDeploy"`
			Versions   json.RawMessage `json:"versions"`
		} `json:"items"`
	}

	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("decode %s: %v", out.String(), err)
	}

	want := []struct {
		name       string
		autoDeploy bool
		versions   string
	}{
		{"deploy-demo-dev-m1n2o", false,
			`[{"project":"payments-api","version":"1.4.0-SNAPSHOT.8","customValues":true}]`},
		{"deploy-demo-dev-p3q4r", true,
			`[{"project":"payments-api","version":"1.4.0-SNAPSHOT.9","customValues":null}]`},
		{"build-my-app-main-s5t6u", false, `null`},
	}

	if len(got.Items) != len(want) {
		t.Fatalf("want %d items, got:\n%s", len(want), out.String())
	}

	for i, w := range want {
		var versions bytes.Buffer
		if err := json.Compact(&versions, got.Items[i].Versions); err != nil {
			t.Fatalf("versions of %s: %v", w.name, err)
		}

		if got.Items[i].Name != w.name || got.Items[i].AutoDeploy != w.autoDeploy || versions.String() != w.versions {
			t.Errorf("item %d: want %s autoDeploy=%v versions=%s, got %s autoDeploy=%v versions=%s",
				i, w.name, w.autoDeploy, w.versions, got.Items[i].Name, got.Items[i].AutoDeploy, versions.String())
		}
	}
}

func TestList_TableHasNoAutoDeployAndNoVersions(t *testing.T) {
	t.Parallel()

	f, out := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusOK, deployPage))

	if err := cmdtest.Execute(NewCmdList, f, nil); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	header, _, _ := strings.Cut(out.String(), "\n")
	if got, want := strings.Fields(header), []string{
		"NAME", "STATUS", "PROJECT", "CHANGE", "AUTHOR", "TYPE", "STARTED", "DURATION",
	}; !slices.Equal(got, want) {
		t.Errorf("header = %v, want %v", got, want)
	}

	for _, unwanted := range []string{"AutoDeploy", "autoDeploy", "1.4.0-SNAPSHOT"} {
		if strings.Contains(out.String(), unwanted) {
			t.Errorf("table has %q:\n%s", unwanted, out.String())
		}
	}
}

func TestList_EmptyListNamesBothCauses(t *testing.T) {
	t.Parallel()

	f, out := cmdtest.NewPortalFactory(t,
		cmdtest.PortalReply(http.StatusOK, `{"items":[],"nextCursor":null,"archive":"ready"}`))

	if err := cmdtest.Execute(NewCmdList, f, nil); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if want := "the run does not exist yet, or a filter value is wrong"; !strings.Contains(out.String(), want) {
		t.Errorf("want %q, got:\n%s", want, out.String())
	}
}

func TestList_EmptyPageWithANextPageSaysMoreExist(t *testing.T) {
	t.Parallel()

	f, out := cmdtest.NewPortalFactory(t,
		cmdtest.PortalReply(http.StatusOK, `{"items":[],"nextCursor":"c2","archive":"ready"}`))

	if err := cmdtest.Execute(NewCmdList, f, nil); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if want := "No pipeline runs on this page"; !strings.Contains(out.String(), want) ||
		strings.Contains(out.String(), "the run does not exist yet") {
		t.Errorf("want %q and no empty-list causes, got:\n%s", want, out.String())
	}

	if want := "More runs exist. Show up to 50: add --limit 50"; !strings.Contains(cmdtest.Stderr(f), want) {
		t.Errorf("stderr misses %q:\n%s", want, cmdtest.Stderr(f))
	}
}

func TestList_TableKeepsTheFullRunName(t *testing.T) {
	t.Parallel()

	const name = "build-keycloak-operator-master-m8z4m"

	f, out := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusOK, `{"items":[{"name":"`+name+
		`","namespace":"ns","status":"Succeeded","origin":"archived"}],"nextCursor":null,"archive":"ready"}`))

	if err := cmdtest.Execute(NewCmdList, f, nil); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if !strings.Contains(out.String(), name) {
		t.Errorf("the NAME column cut %s:\n%s", name, out.String())
	}
}

func TestMoreRunsNote_NeverShowsTheCursor(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		shown, limit int
		want         string
	}{
		"default page": {10, 0, "Showing 10 runs, newest first; more exist. Show up to 50: add --limit 50"},
		"largest page": {50, 50, "Showing 50 runs, newest first; more exist. " +
			"Narrow the list: --type, --status, --branch or --author"},
		"empty page": {0, 10, "More runs exist. Show up to 50: add --limit 50"},
	}

	for name, tc := range cases {
		if got := moreRunsNote(tc.shown, tc.limit); got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}

func TestList_TableFooterHasNoCursor(t *testing.T) {
	t.Parallel()

	f, _ := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusOK,
		`{"items":[{"name":"run-a","namespace":"ns","status":"Succeeded","origin":"live"}],`+
			`"nextCursor":"eyJ2IjoxfQ","archive":"ready"}`))

	if err := cmdtest.Execute(NewCmdList, f, nil); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if stderr := cmdtest.Stderr(f); strings.Contains(stderr, "eyJ2IjoxfQ") || strings.Contains(stderr, "--cursor") {
		t.Errorf("the table footer shows the cursor:\n%s", stderr)
	}
}

func TestList_AFlagTakenAsTheAuthorIsRejected(t *testing.T) {
	t.Parallel()

	_, err := cmdtest.RunInTree(t, NewCmdList, []string{"--author", "--project", "my-app"})
	if err == nil || err.Error() != "flag needs an argument: --author" {
		t.Fatalf("want the flag guard error, got %v", err)
	}
}

const (
	emptyPage = `{"items":[],"nextCursor":null,"archive":"ready"}`
	notFound  = `{"error":{"code":"NOT_FOUND","message":"Not Found"}}`
)

// portalByPath answers a path of replies with its status and body, and any
// other path with 500. It records the paths in calls.
func portalByPath(calls *[]string, replies map[string]struct {
	status int
	body   string
}) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*calls = append(*calls, r.URL.Path)

		reply, ok := replies[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusInternalServerError)

			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(reply.status)
		_, _ = w.Write([]byte(reply.body))
	})
}

func TestList_EmptyListChecksTheTarget(t *testing.T) {
	t.Parallel()

	type reply = struct {
		status int
		body   string
	}

	const (
		runsPath       = "/v1/pipelineruns"
		deploymentPath = "/v1/deployments/demo"
		envPath        = "/v1/deployments/demo/environments/dev"
	)

	cases := map[string]struct {
		args      []string
		page      string
		target    reply
		wantCalls []string
		wantErr   string
	}{
		"unknown deployment": {
			args: []string{"--deployment", "demo"}, page: emptyPage, target: reply{http.StatusNotFound, notFound},
			wantCalls: []string{runsPath, deploymentPath}, wantErr: `deployment "demo" not found`,
		},
		"unknown env": {
			args: []string{"--deployment", "demo", "--env", "dev"}, page: emptyPage,
			target:    reply{http.StatusNotFound, notFound},
			wantCalls: []string{runsPath, envPath}, wantErr: `environment "dev" not found in deployment "demo"`,
		},
		"portal message is kept": {
			args: []string{"--deployment", "demo"}, page: emptyPage,
			target: reply{http.StatusNotFound, `{"error":{"code":"NOT_FOUND","reason":"deployment_not_found",` +
				`"message":"The namespace ns has no Deployment demo."}}`},
			wantCalls: []string{runsPath, deploymentPath}, wantErr: "The namespace ns has no Deployment demo.",
		},
		"known deployment without runs": {
			args: []string{"--deployment", "demo"}, page: emptyPage, target: reply{http.StatusOK, `{"name":"demo"}`},
			wantCalls: []string{runsPath, deploymentPath},
		},
		"known env without runs": {
			args: []string{"--deployment", "demo", "--env", "dev"}, page: emptyPage,
			target: reply{http.StatusOK, `{"name":"dev"}`}, wantCalls: []string{runsPath, envPath},
		},
		"runs of a deleted deployment": {
			args:      []string{"--deployment", "demo"},
			page:      `{"items":[{"name":"deploy-demo-dev-a1b2c","status":"Succeeded"}],"nextCursor":null,"archive":"ready"}`,
			target:    reply{http.StatusNotFound, notFound},
			wantCalls: []string{runsPath},
		},
		"empty page with a next page": {
			args: []string{"--deployment", "demo"}, page: `{"items":[],"nextCursor":"c2","archive":"ready"}`,
			target: reply{http.StatusNotFound, notFound}, wantCalls: []string{runsPath},
		},
		"later page": {
			args: []string{"--deployment", "demo", "--cursor", "c2"}, page: emptyPage,
			target: reply{http.StatusNotFound, notFound}, wantCalls: []string{runsPath},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var calls []string

			f, out := cmdtest.NewPortalFactory(t, portalByPath(&calls, map[string]reply{
				runsPath: {http.StatusOK, tc.page}, deploymentPath: tc.target, envPath: tc.target,
			}))

			err := cmdtest.Execute(NewCmdList, f, append(tc.args, "-o", "json"))

			if tc.wantErr == "" && err != nil {
				t.Fatalf("Execute: %v", err)
			}

			if tc.wantErr != "" && (err == nil || err.Error() != tc.wantErr) {
				t.Fatalf("want error %q, got %v", tc.wantErr, err)
			}

			if tc.wantErr != "" && out.Len() != 0 {
				t.Errorf("stdout must stay empty on an error, got %s", out)
			}

			if !slices.Equal(calls, tc.wantCalls) {
				t.Errorf("calls = %v, want %v", calls, tc.wantCalls)
			}
		})
	}
}

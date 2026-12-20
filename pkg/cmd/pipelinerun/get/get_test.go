package get

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/KubeRocketCI/cli/internal/cmdutil"
	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/cmdtest"
)

func newFactory(t *testing.T, body string) (*cmdutil.Factory, *bytes.Buffer) {
	t.Helper()

	return cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusOK, body))
}

// runJSON is the read of run-x with status, started at 10:00:00Z; an ended
// run completed at 10:05:00Z.
func runJSON(status string) string {
	completion := `"2024-01-01T10:05:00Z"`
	if portal.InProgress(status) {
		completion = "null"
	}

	return `{"name":"run-x","namespace":"ns","project":"my-app","branch":"main","changeNumber":null,
		"changeUrl":null,"author":null,"type":"build","pipeline":"my-app-build","status":"` + status + `",
		"message":null,"startTime":"2024-01-01T10:00:00Z","completionTime":` + completion + `,"commitSha":null,
		"origin":"live","portalUrl":null,"results":[{"name":"VCS_TAG","value":"build/1.0.0"}],
		"tasks":[{"name":"compile","status":"` + status + `","startTime":"2024-01-01T10:00:01Z",
		"completionTime":null,"retries":0,"steps":[{"name":"build","status":"` + status + `","exitCode":2,
		"startTime":null,"completionTime":null}]}],
		"failureCause":{"task":"compile","step":"build","excerpt":null}}`
}

// execute runs `pipelinerun get` with args; the run polls every millisecond.
func execute(f *cmdutil.Factory, args ...string) error {
	cmd := NewCmdGet(f, func(opts *GetOptions) error {
		opts.pollInterval = time.Millisecond
		return getRun(context.Background(), opts)
	})
	cmd.SetArgs(args)
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})

	return cmd.Execute()
}

func TestGet_WaitFlagValidation(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		args []string
		want string
	}{
		"timeout without wait": {[]string{"run-x", "--timeout", "5m"}, "--timeout requires --wait"},
		"zero timeout":         {[]string{"run-x", "--wait", "--timeout", "0s"}, "--timeout must be greater than 0"},
		"negative timeout":     {[]string{"run-x", "--wait", "--timeout", "-1m"}, "--timeout must be greater than 0"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := cmdtest.RunCmd(t, NewCmdGet, tc.args)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error %q, got %v", tc.want, err)
			}
		})
	}
}

func TestGet_WaitDefaults(t *testing.T) {
	t.Parallel()

	got, err := cmdtest.RunCmd(t, NewCmdGet, []string{"run-x", "--wait"})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if !got.Wait || got.Timeout != time.Hour {
		t.Fatalf("want --wait with a 1h timeout, got wait=%v timeout=%s", got.Wait, got.Timeout)
	}
}

func TestGet_RejectsAnEmptyName(t *testing.T) {
	t.Parallel()

	_, err := cmdtest.RunCmd(t, NewCmdGet, []string{""})
	if err == nil || !strings.Contains(err.Error(), "<name> must not be empty") {
		t.Fatalf("want a usage error, got %v", err)
	}
}

func TestGet_WaitSucceededExitsZero(t *testing.T) {
	t.Parallel()

	f, out := newFactory(t, runJSON("Succeeded"))

	if err := execute(f, "run-x", "--wait", "-o", "json"); err != nil {
		t.Fatalf("a succeeded run must exit 0, got %v", err)
	}

	if !strings.Contains(out.String(), `"value": "build/1.0.0"`) {
		t.Fatalf("JSON must carry the pipeline results, got:\n%s", out.String())
	}
}

func TestGet_WaitFailedRunExitsNonZero(t *testing.T) {
	t.Parallel()

	f, out := newFactory(t, runJSON("Failed"))

	err := execute(f, "run-x", "--wait")
	if err == nil || err.Error() != `pipeline run "run-x" ended with status Failed` {
		t.Fatalf("want the end status error, got %v", err)
	}

	for _, want := range []string{"run-x", "Failure cause", "krci pipelinerun logs run-x --task compile --step build"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the ended run must still be printed with %q, got:\n%s", want, out.String())
		}
	}
}

func TestGet_WaitTimesOut(t *testing.T) {
	t.Parallel()

	f, _ := newFactory(t, runJSON("Running"))

	err := execute(f, "run-x", "--wait", "--timeout", "50ms")
	if err == nil || !strings.Contains(err.Error(), `timed out after 50ms waiting for pipeline run "run-x" to end`) {
		t.Fatalf("want a timeout error, got %v", err)
	}
}

func TestGet_WithoutWaitAFailedRunExitsZero(t *testing.T) {
	t.Parallel()

	f, _ := newFactory(t, runJSON("Failed"))

	if err := execute(f, "run-x"); err != nil {
		t.Fatalf("plain get reports the run, it does not judge it: %v", err)
	}
}

func TestGet_TableMeasuresARunInProgressToTheFactoryClock(t *testing.T) {
	t.Parallel()

	f, out := newFactory(t, runJSON("Running"))
	f.Now = func() time.Time { return time.Date(2024, time.January, 1, 10, 2, 3, 0, time.UTC) }

	if err := execute(f, "run-x"); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if want := "2m 3s"; !strings.Contains(out.String(), want) {
		t.Errorf("want %s, got:\n%s", want, out.String())
	}
}

func rerunJSON(rerunOf string) string {
	return `{"name":"build-my-app-main-r9e5t","namespace":"ns","project":"my-app","branch":"main","type":"build",
		"pipeline":"my-app-build","status":"Succeeded","rerunOf":` + rerunOf + `,"autoDeploy":false,"versions":null,
		"origin":"live","results":[],"tasks":[],"failureCause":null}`
}

func TestGet_TableShowsTheSourceRunOfARerun(t *testing.T) {
	t.Parallel()

	f, out := newFactory(t, rerunJSON(`"build-my-app-main-f9x8y"`))

	if err := execute(f, "build-my-app-main-r9e5t"); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	const want = "Name:         build-my-app-main-r9e5t\n" +
		"Status:       Succeeded\n" +
		"Pipeline:     my-app-build\n" +
		"Project:      my-app\n" +
		"Branch:       main\n" +
		"Type:         build\n" +
		"Rerun of:     build-my-app-main-f9x8y\n"

	if out.String() != want {
		t.Errorf("table mismatch:\ngot:\n%s\nwant:\n%s", out.String(), want)
	}
}

func gitTagJSON(gitTag string) string {
	return `{"name":"build-my-app-main-a1b2c","namespace":"ns","project":"my-app","branch":"main","type":"build",
		"pipeline":"my-app-build","status":"Succeeded","commitSha":"0123456789abcdef0123456789abcdef01234567",
		"gitTag":` + gitTag + `,"autoDeploy":false,"versions":null,"origin":"live","results":[],"tasks":[],
		"failureCause":null}`
}

func TestGet_TableShowsTheGitTagOfABuildRunAfterTheCommit(t *testing.T) {
	t.Parallel()

	f, out := newFactory(t, gitTagJSON(`"main-20260102-100000"`))

	if err := execute(f, "build-my-app-main-a1b2c"); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	const want = "Name:         build-my-app-main-a1b2c\n" +
		"Status:       Succeeded\n" +
		"Pipeline:     my-app-build\n" +
		"Project:      my-app\n" +
		"Branch:       main\n" +
		"Type:         build\n" +
		"Commit:       0123456789abcdef0123456789abcdef01234567\n" +
		"Git tag:      main-20260102-100000\n"

	if out.String() != want {
		t.Errorf("table mismatch:\ngot:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestGet_TableHasNoGitTagLineForARunWithNoTag(t *testing.T) {
	t.Parallel()

	for name, body := range map[string]string{
		"gitTag null":   gitTagJSON("null"),
		"gitTag empty":  gitTagJSON(`""`),
		"gitTag absent": runJSON("Succeeded"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f, out := newFactory(t, body)

			if err := execute(f, "run-x"); err != nil {
				t.Fatalf("Execute: %v", err)
			}

			if strings.Contains(out.String(), "Git tag") {
				t.Errorf("table has a Git tag line:\n%s", out.String())
			}
		})
	}
}

func TestGet_JSONPassesTheGitTagAsTheAPIAnswers(t *testing.T) {
	t.Parallel()

	for gitTag, want := range map[string]string{`"main-20260102-100000"`: `"main-20260102-100000"`, "null": "null"} {
		f, out := newFactory(t, gitTagJSON(gitTag))

		if err := execute(f, "build-my-app-main-a1b2c", "-o", "json"); err != nil {
			t.Fatalf("Execute: %v", err)
		}

		var got struct {
			GitTag json.RawMessage `json:"gitTag"`
		}

		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatalf("decode %s: %v", out.String(), err)
		}

		if string(got.GitTag) != want {
			t.Errorf("gitTag = %s, want %s", got.GitTag, want)
		}
	}
}

func TestGet_TableHasNoRerunOfLineForARunThatIsNotARerun(t *testing.T) {
	t.Parallel()

	for name, body := range map[string]string{
		"rerunOf null":   rerunJSON("null"),
		"rerunOf empty":  rerunJSON(`""`),
		"rerunOf absent": runJSON("Succeeded"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f, out := newFactory(t, body)

			if err := execute(f, "run-x"); err != nil {
				t.Fatalf("Execute: %v", err)
			}

			if strings.Contains(out.String(), "Rerun of") {
				t.Errorf("table has a Rerun of line:\n%s", out.String())
			}
		})
	}
}

func deployJSON(autoDeploy bool, versions string) string {
	return `{"name":"deploy-demo-dev-k4m2p","namespace":"ns","project":null,"type":"deploy","pipeline":"deploy",
		"deployment":"demo","environment":"dev","status":"Succeeded","rerunOf":null,"autoDeploy":` +
		strconv.FormatBool(autoDeploy) + `,"versions":` + versions + `,
		"origin":"live","results":[],"tasks":[],"failureCause":null}`
}

const manualVersions = `[{"project":"payments-api","version":"1.4.0-SNAPSHOT.8","customValues":true},
	{"project":"web","version":"2.0.1","customValues":false}]`

func TestGet_TableShowsAManualDeployRunAndItsVersions(t *testing.T) {
	t.Parallel()

	f, out := newFactory(t, deployJSON(false, manualVersions))

	if err := execute(f, "deploy-demo-dev-k4m2p"); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	const want = "Name:         deploy-demo-dev-k4m2p\n" +
		"Status:       Succeeded\n" +
		"Pipeline:     deploy\n" +
		"Type:         deploy\n" +
		"Deployment:   demo\n" +
		"Environment:  dev\n" +
		"AutoDeploy:   no\n" +
		"\n" +
		"Versions:\n" +
		"PROJECT        VERSION            CUSTOM VALUES\n" +
		"payments-api   1.4.0-SNAPSHOT.8   yes\n" +
		"web            2.0.1              no\n"

	if out.String() != want {
		t.Errorf("table mismatch:\ngot:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestGet_TableShowsAnAutoDeployRunWithNoCustomValuesFlag(t *testing.T) {
	t.Parallel()

	f, out := newFactory(t, deployJSON(true, `[{"project":"payments-api","version":"1.4.0-SNAPSHOT.8","customValues":null}]`))

	if err := execute(f, "deploy-demo-dev-k4m2p"); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	for _, want := range []string{
		"AutoDeploy:   yes\n",
		"Versions:\nPROJECT        VERSION            CUSTOM VALUES\npayments-api   1.4.0-SNAPSHOT.8   -\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("want %q in:\n%s", want, out.String())
		}
	}
}

func TestGet_TableOfADeployRunWithUnreadableVersionsHasNoVersionsBlock(t *testing.T) {
	t.Parallel()

	f, out := newFactory(t, deployJSON(false, "null"))

	if err := execute(f, "deploy-demo-dev-k4m2p"); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if !strings.Contains(out.String(), "AutoDeploy:   no\n") || strings.Contains(out.String(), "Versions") {
		t.Errorf("want the AutoDeploy line and no Versions block, got:\n%s", out.String())
	}
}

func TestGet_TableOfADeployRunWithAnEmptyVersionListSaysNone(t *testing.T) {
	t.Parallel()

	f, out := newFactory(t, deployJSON(false, "[]"))

	if err := execute(f, "deploy-demo-dev-k4m2p"); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if want := "Versions:\n  (none)\n"; !strings.Contains(out.String(), want) {
		t.Errorf("want %q in:\n%s", want, out.String())
	}
}

func TestGet_TableShowsADashForAnEmptyVersion(t *testing.T) {
	t.Parallel()

	f, out := newFactory(t, deployJSON(false, `[{"project":"payments-api","version":"","customValues":false}]`))

	if err := execute(f, "deploy-demo-dev-k4m2p"); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if want := "payments-api   -         no\n"; !strings.Contains(out.String(), want) {
		t.Errorf("want %q in:\n%s", want, out.String())
	}
}

func TestGet_TableOfABuildRunHasNoAutoDeployLineAndNoVersionsBlock(t *testing.T) {
	t.Parallel()

	f, out := newFactory(t, rerunJSON("null"))

	if err := execute(f, "build-my-app-main-r9e5t"); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	for _, unwanted := range []string{"AutoDeploy", "Versions"} {
		if strings.Contains(out.String(), unwanted) {
			t.Errorf("table has %q for a Build run:\n%s", unwanted, out.String())
		}
	}
}

func TestGet_JSONPassesAutoDeployAndVersionsAsTheAPIAnswers(t *testing.T) {
	t.Parallel()

	f, out := newFactory(t, deployJSON(true, manualVersions))

	if err := execute(f, "deploy-demo-dev-k4m2p", "-o", "json"); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	var got struct {
		AutoDeploy bool            `json:"autoDeploy"`
		Versions   json.RawMessage `json:"versions"`
	}

	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("decode %s: %v", out.String(), err)
	}

	var want, versions bytes.Buffer
	if err := json.Compact(&want, []byte(manualVersions)); err != nil {
		t.Fatal(err)
	}

	if err := json.Compact(&versions, got.Versions); err != nil {
		t.Fatalf("versions %q: %v", got.Versions, err)
	}

	if !got.AutoDeploy || versions.String() != want.String() {
		t.Errorf("want autoDeploy true and versions %s, got:\n%s", want.String(), out.String())
	}
}

func TestGet_NotFoundKeepsTheAPIMessageAndSentinel(t *testing.T) {
	t.Parallel()

	const message = "The namespace ns has no PipelineRun run-x. The list call gives the PipelineRun names."

	f, _ := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusNotFound,
		`{"error":{"code":"NOT_FOUND","reason":"pipelinerun_not_found","message":"`+message+`"}}`))

	err := execute(f, "run-x")
	if err == nil || err.Error() != message {
		t.Fatalf("error = %v, want %q", err, message)
	}

	if !errors.Is(err, portal.ErrNotFound) {
		t.Errorf("errors.Is(%q, portal.ErrNotFound) = false, want true", err)
	}
}

func TestGet_TableShowsTheMessageOfATaskThatFailedWithNoStep(t *testing.T) {
	t.Parallel()

	f, out := newFactory(t, `{"name":"deploy-demo-dev-n0p0d","namespace":"ns","type":"deploy","deployment":"demo",
		"environment":"dev","status":"Failed","origin":"archived","results":[],
		"tasks":[{"name":"deploy-app","status":"Failed","message":"failed to create task run pod: no service account",
		"retries":0,"steps":[{"name":"deploy","status":"Unknown","exitCode":null}]}],
		"failureCause":{"task":"deploy-app","step":null,"excerpt":null}}`)

	if err := execute(f, "deploy-demo-dev-n0p0d"); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	for _, want := range []string{
		"Deployment:   demo\n",
		"Environment:  dev\n",
		"  deploy-app   Failed\n               failed to create task run pod: no service account\n    deploy     Unknown\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("want %q in:\n%s", want, out.String())
		}
	}
}

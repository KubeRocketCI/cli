package pipelinerun

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/KubeRocketCI/cli/internal/iostreams"
	"github.com/KubeRocketCI/cli/internal/output"
	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/internal/ptr"
)

func TestStatusColor(t *testing.T) {
	t.Parallel()

	cases := map[string]output.Cell{
		"Succeeded":  output.Green("Succeeded"),
		"Failed":     output.Red("Failed"),
		"Timeout":    output.Red("Timeout"),
		"Cancelled":  output.Red("Cancelled"),
		"Pending":    output.Blue("Pending"),
		"Running":    output.Blue("Running"),
		"Cancelling": output.Blue("Cancelling"),
		"Unknown":    output.Text("Unknown"),
		"Queued":     output.Text("Queued"),
	}

	for status, want := range cases {
		if got := StatusColor(status); got.Render(true) != want.Render(true) {
			t.Errorf("StatusColor(%q) = %q, want %q", status, got.Render(true), want.Render(true))
		}
	}
}

func TestDuration(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 1, 2, 10, 10, 0, 0, time.UTC)
	start, end := "2026-01-02T10:00:00Z", "2026-01-02T10:05:30Z"

	cases := map[string]struct {
		run  portal.PipelineRun
		want string
	}{
		"ended":                       {portal.PipelineRun{Status: "Failed", StartTime: &start, CompletionTime: &end}, "5m 30s"},
		"in progress ends at now":     {portal.PipelineRun{Status: "Running", StartTime: &start}, "10m 0s"},
		"ended with no completion":    {portal.PipelineRun{Status: "Failed", StartTime: &start}, ""},
		"no start":                    {portal.PipelineRun{Status: "Pending"}, ""},
		"unknown status is not ended": {portal.PipelineRun{Status: "Queued", StartTime: &start}, ""},
	}

	for name, tc := range cases {
		if got := Duration(&tc.run, now); got != tc.want {
			t.Errorf("%s: Duration = %q, want %q", name, got, tc.want)
		}
	}
}

func TestRenderRun_PlainOutput(t *testing.T) {
	t.Parallel()

	run := &portal.PipelineRunDetail{
		PipelineRun: portal.PipelineRun{
			Name: "review-my-app-main-a1b2c", Namespace: "ns", Project: ptr.To("my-app"), Branch: ptr.To("main"),
			SourceBranch: ptr.To("feature-x"), ChangeNumber: ptr.To("42"), ChangeURL: ptr.To("https://git.example.com/mr/42"), Type: ptr.To("review"),
			Pipeline: ptr.To("review-pipeline"), Status: "Failed",
			CommitSHA: ptr.To("0123456789abcdef0123456789abcdef01234567"),
			StartTime: ptr.To("2026-01-02T10:00:00Z"), CompletionTime: ptr.To("2026-01-02T10:05:00Z"), Origin: "archived",
		},
		Results: []portal.PipelineRunResult{{Name: "VCS_TAG", Value: "build/1.2.3"}},
		Tasks: []portal.PipelineRunTask{
			{Name: "fetch", Status: "Succeeded", Message: ptr.To("All Steps have completed executing"),
				StartTime: ptr.To("2026-01-02T10:00:00Z"), CompletionTime: ptr.To("2026-01-02T10:00:10Z"),
				Steps: []portal.PipelineRunStep{{Name: "clone", Status: "Succeeded", ExitCode: ptr.To(0)}}},
			{Name: "compile", Status: "Failed", Message: ptr.To("\"step-build\" exited with code 2\n"), Retries: 1,
				StartTime: ptr.To("2026-01-02T10:00:10Z"), CompletionTime: ptr.To("2026-01-02T10:04:10Z"),
				Steps: []portal.PipelineRunStep{
					{Name: "build", Status: "Failed", ExitCode: ptr.To(2)},
					{Name: "push", Status: "Cancelled"},
				}},
		},
		FailureCause: &portal.FailureCause{Task: "compile", Step: ptr.To("build"), Excerpt: ptr.To("error: one\nerror: two")},
	}

	var out bytes.Buffer
	if err := RenderRun(&out, false, run, time.Time{}); err != nil {
		t.Fatal(err)
	}

	const want = "Name:          review-my-app-main-a1b2c\n" +
		"Status:        Failed\n" +
		"Pipeline:      review-pipeline\n" +
		"Project:       my-app\n" +
		"Branch:        main\n" +
		"Source branch: feature-x\n" +
		"Change:        42\n" +
		"Type:          review\n" +
		"Commit:        0123456789abcdef0123456789abcdef01234567\n" +
		"Started:       2026-01-02T10:00:00Z\n" +
		"Duration:      5m 0s\n" +
		"Result:        VCS_TAG=build/1.2.3\n" +
		"\n" +
		"Tasks:\n" +
		"  fetch     Succeeded  10s\n" +
		"  compile   Failed  4m 0s  1 retry\n" +
		"            \"step-build\" exited with code 2\n" +
		"    build   Failed  exit code 2\n" +
		"    push    Cancelled\n" +
		"\n" +
		"Failure cause:\n" +
		"  Task   compile\n" +
		"  Step   build\n" +
		"\n" +
		"error: one\n" +
		"error: two\n"

	if out.String() != want {
		t.Errorf("RenderRun mismatch:\ngot:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestRenderRun_DeployRunWithATaskThatFailedWithNoStep(t *testing.T) {
	t.Parallel()

	run := &portal.PipelineRunDetail{
		PipelineRun: portal.PipelineRun{
			Name: "deploy-demo-dev-d4e5f", Namespace: "ns", Type: ptr.To("deploy"), Pipeline: ptr.To("deploy"),
			Deployment: ptr.To("demo"), Environment: ptr.To("dev"), Status: "Failed", Origin: "live",
		},
		Tasks: []portal.PipelineRunTask{
			{Name: "deploy-app", Status: "Failed",
				Message: ptr.To("failed to create task run pod \"deploy-app\":\n\tpods is forbidden\x1b[31m: exceeded quota")},
			{Name: "notify", Status: "Cancelled"},
			{Name: "report", Status: "Cancelled", Message: ptr.To(" \n")},
		},
		FailureCause: &portal.FailureCause{Task: "deploy-app"},
	}

	var out bytes.Buffer
	if err := RenderRun(&out, false, run, time.Time{}); err != nil {
		t.Fatal(err)
	}

	const want = "Name:         deploy-demo-dev-d4e5f\n" +
		"Status:       Failed\n" +
		"Pipeline:     deploy\n" +
		"Type:         deploy\n" +
		"Deployment:   demo\n" +
		"Environment:  dev\n" +
		"AutoDeploy:   no\n" +
		"\n" +
		"Tasks:\n" +
		"  deploy-app   Failed\n" +
		"               failed to create task run pod \"deploy-app\": pods is forbidden^[[31m: exceeded quota\n" +
		"  notify       Cancelled\n" +
		"  report       Cancelled\n" +
		"\n" +
		"Failure cause:\n" +
		"  Task   deploy-app\n" +
		"No log excerpt yet. Read the log: krci pipelinerun logs deploy-demo-dev-d4e5f --task deploy-app\n"

	if out.String() != want {
		t.Errorf("RenderRun mismatch:\ngot:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestRenderRun_TerminalShowsTheControlCharactersOfATaskMessage(t *testing.T) {
	t.Parallel()

	message := "pods is forbidden\x1b[31m\x1b]0;title\x07\nnext line"
	run := &portal.PipelineRunDetail{
		PipelineRun: portal.PipelineRun{Name: "run-x", Status: "Failed"},
		Tasks:       []portal.PipelineRunTask{{Name: "deploy-app", Status: "Failed", Message: &message}},
	}

	var out bytes.Buffer
	if err := RenderRun(&out, true, run, time.Time{}); err != nil {
		t.Fatal(err)
	}

	if want := "pods is forbidden^[[31m^[]0;title^G next line\n"; !strings.Contains(out.String(), want) {
		t.Errorf("want %q in:\n%q", want, out.String())
	}
}

func TestRenderRun_NoExcerptPointsToTheLogsCommand(t *testing.T) {
	t.Parallel()

	step := "build"
	run := &portal.PipelineRunDetail{
		PipelineRun:  portal.PipelineRun{Name: "run-x", Status: "Failed"},
		FailureCause: &portal.FailureCause{Task: "compile", Step: &step},
	}

	var out bytes.Buffer
	if err := RenderRun(&out, false, run, time.Time{}); err != nil {
		t.Fatal(err)
	}

	if want := "No log excerpt yet. Read the log: krci pipelinerun logs run-x --task compile --step build\n"; !bytes.HasSuffix(out.Bytes(), []byte(want)) {
		t.Errorf("want suffix %q, got:\n%s", want, out.String())
	}
}

func TestRunRow_NameLinksOnlyWithAPortalURL(t *testing.T) {
	t.Parallel()

	url := "https://portal.example.com/c/in-cluster/cicd/pipelineruns/ns/build-x"
	withURL := RunRow(&portal.PipelineRun{Name: "build-x", Status: "Running", PortalURL: &url}, time.Time{})
	noURL := RunRow(&portal.PipelineRun{Name: "build-x", Status: "Running"}, time.Time{})

	if got := noURL[0].Render(true); got != "build-x" {
		t.Errorf("no portalUrl: NAME = %q, want the plain name", got)
	}

	if got := withURL[0].Render(true); !strings.Contains(got, "\x1b]8;;"+url) {
		t.Errorf("portalUrl: NAME = %q, want an OSC 8 link to %s", got, url)
	}

	if len(noURL) != len(RunHeaders) {
		t.Errorf("RunRow has %d cells for %d headers", len(noURL), len(RunHeaders))
	}
}

func TestPresentRun_TablePrintsTheRunAndTheFollowHint(t *testing.T) {
	t.Parallel()

	out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
	ios := &iostreams.IOStreams{Out: out, ErrOut: errOut}
	start := "2026-01-02T10:00:00Z"
	result := &portal.RunResult{PipelineRun: &portal.PipelineRun{
		Name: "build-my-app-main-q1w2e", Status: "Pending", StartTime: &start,
	}}

	if err := PresentRun(ios, "", false, time.Date(2026, 1, 2, 10, 0, 5, 0, time.UTC), result); err != nil {
		t.Fatal(err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "NAME") ||
		!strings.HasPrefix(lines[1], "build-my-app-main-q1w2e ") || !strings.Contains(lines[1], "Pending") {
		t.Errorf("want the header and one row of the run, got:\n%s", out.String())
	}

	if want := "follow the run: krci pipelinerun get build-my-app-main-q1w2e --wait"; !strings.Contains(errOut.String(), want) {
		t.Errorf("stderr = %q, want it to hold %q", errOut.String(), want)
	}
}

func TestPresentRun_AnswerOfTheOtherKindIsAnError(t *testing.T) {
	t.Parallel()

	ios := &iostreams.IOStreams{Out: &bytes.Buffer{}, ErrOut: &bytes.Buffer{}}
	created := &portal.RunResult{PipelineRun: &portal.PipelineRun{Name: "build-x"}}
	manifest := &portal.RunResult{DryRunManifest: map[string]any{"kind": "PipelineRun"}}

	if err := PresentRun(ios, "", true, time.Time{}, created); err == nil ||
		err.Error() != "portal created PipelineRun build-x for a --dry-run request" {
		t.Errorf("--dry-run with a created run: got %v", err)
	}

	if err := PresentRun(ios, "json", false, time.Time{}, manifest); err == nil {
		t.Error("a request without --dry-run answered with a manifest must be an error")
	}

	if err := PresentRun(ios, "", true, time.Time{}, manifest); err != nil {
		t.Errorf("--dry-run with a manifest: %v", err)
	}
}

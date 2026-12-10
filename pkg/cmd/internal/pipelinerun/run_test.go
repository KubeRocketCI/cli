package pipelinerun

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/KubeRocketCI/cli/internal/iostreams"
	"github.com/KubeRocketCI/cli/internal/output"
	"github.com/KubeRocketCI/cli/internal/portal"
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

	str := func(s string) *string { return &s }
	code := func(c int) *int { return &c }

	run := &portal.PipelineRunDetail{
		PipelineRun: portal.PipelineRun{
			Name: "review-my-app-main-a1b2c", Namespace: "ns", Project: str("my-app"), Branch: str("main"),
			ChangeNumber: str("42"), ChangeURL: str("https://git.example.com/mr/42"), Type: str("review"),
			Pipeline: str("review-pipeline"), Status: "Failed",
			CommitSHA: str("0123456789abcdef0123456789abcdef01234567"),
			StartTime: str("2026-01-02T10:00:00Z"), CompletionTime: str("2026-01-02T10:05:00Z"), Origin: "archived",
		},
		Results: []portal.PipelineRunResult{{Name: "VCS_TAG", Value: "build/1.2.3"}},
		Tasks: []portal.PipelineRunTask{
			{Name: "fetch", Status: "Succeeded", StartTime: str("2026-01-02T10:00:00Z"),
				CompletionTime: str("2026-01-02T10:00:10Z"),
				Steps:          []portal.PipelineRunStep{{Name: "clone", Status: "Succeeded", ExitCode: code(0)}}},
			{Name: "compile", Status: "Failed", Retries: 1, StartTime: str("2026-01-02T10:00:10Z"),
				CompletionTime: str("2026-01-02T10:04:10Z"),
				Steps: []portal.PipelineRunStep{
					{Name: "build", Status: "Failed", ExitCode: code(2)},
					{Name: "push", Status: "Cancelled"},
				}},
		},
		FailureCause: &portal.FailureCause{Task: "compile", Step: str("build"), Excerpt: str("error: one\nerror: two")},
	}

	var out bytes.Buffer
	if err := RenderRun(&out, false, run, time.Time{}); err != nil {
		t.Fatal(err)
	}

	const want = "Name:         review-my-app-main-a1b2c\n" +
		"Status:       Failed\n" +
		"Pipeline:     review-pipeline\n" +
		"Project:      my-app\n" +
		"Branch:       main\n" +
		"Change:       42\n" +
		"Type:         review\n" +
		"Commit:       0123456789abcdef0123456789abcdef01234567\n" +
		"Started:      2026-01-02T10:00:00Z\n" +
		"Duration:     5m 0s\n" +
		"Result:       VCS_TAG=build/1.2.3\n" +
		"\n" +
		"Tasks:\n" +
		"  fetch     Succeeded  10s\n" +
		"  compile   Failed  4m 0s  1 retry\n" +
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

func TestPresentBuild_TablePrintsTheRunAndTheFollowHint(t *testing.T) {
	t.Parallel()

	out, errOut := &bytes.Buffer{}, &bytes.Buffer{}
	ios := &iostreams.IOStreams{Out: out, ErrOut: errOut}
	start := "2026-01-02T10:00:00Z"
	result := &portal.BuildResult{PipelineRun: &portal.PipelineRun{
		Name: "build-my-app-main-q1w2e", Status: "Pending", StartTime: &start,
	}}

	if err := PresentBuild(ios, "", false, time.Date(2026, 1, 2, 10, 0, 5, 0, time.UTC), result); err != nil {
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

func TestPresentBuild_AnswerOfTheOtherKindIsAnError(t *testing.T) {
	t.Parallel()

	ios := &iostreams.IOStreams{Out: &bytes.Buffer{}, ErrOut: &bytes.Buffer{}}
	created := &portal.BuildResult{PipelineRun: &portal.PipelineRun{Name: "build-x"}}
	manifest := &portal.BuildResult{DryRunManifest: map[string]any{"kind": "PipelineRun"}}

	if err := PresentBuild(ios, "", true, time.Time{}, created); err == nil ||
		err.Error() != "portal created PipelineRun build-x for a --dry-run request" {
		t.Errorf("--dry-run with a created run: got %v", err)
	}

	if err := PresentBuild(ios, "json", false, time.Time{}, manifest); err == nil {
		t.Error("a build request answered with a manifest must be an error")
	}

	if err := PresentBuild(ios, "", true, time.Time{}, manifest); err != nil {
		t.Errorf("--dry-run with a manifest: %v", err)
	}
}

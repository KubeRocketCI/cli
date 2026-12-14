package projects

import (
	"bytes"
	"strings"
	"testing"

	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/pkg/cmd/env/internal/envtestutil"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/cmdtest"
)

var newFactory = cmdtest.NewFactory

func TestProjects_RejectsInvalidInput(t *testing.T) {
	t.Parallel()

	envtestutil.CheckInvalidTarget(t, NewCmdProjects)
}

func TestProjectsRun_NotFound(t *testing.T) {
	t.Parallel()

	envtestutil.CheckNotFound(t, NewCmdProjects, "Application", "")
}

func TestProjects_AcceptsValidArgs(t *testing.T) {
	t.Parallel()

	called := false

	cmd := NewCmdProjects(newFactory(), func(opts *ProjectsOptions) error {
		called = true

		if opts.Deployment != "my-pipeline" {
			t.Errorf("Deployment = %q", opts.Deployment)
		}

		if opts.Env != "prod" {
			t.Errorf("Env = %q", opts.Env)
		}

		return nil
	})

	cmd.SetArgs([]string{"my-pipeline", "prod", "-o", "json"})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute error: %v", err)
	}

	if !called {
		t.Error("runF was not invoked")
	}
}

func TestRenderTable_ConditionsBlock(t *testing.T) {
	t.Parallel()

	opMsg := "cluster unreachable"
	unknown := "unknown"
	healthy := "healthy"

	projects := []portal.EnvProject{
		{Name: "bar", Status: &healthy, Sync: &healthy, IngressURLs: []string{}, Conditions: []portal.AppCondition{}},
		{
			Name: "foo", Status: &unknown, Sync: &unknown, IngressURLs: []string{},
			Conditions: []portal.AppCondition{{Type: "ComparisonError", Message: "Failed to load live state"}},
			Operation:  &portal.AppOperation{Phase: "Error", Message: &opMsg},
		},
	}

	var buf bytes.Buffer
	if err := renderTable(&buf, false, projects); err != nil {
		t.Fatalf("renderTable error: %v", err)
	}

	out := buf.String()
	for _, want := range []string{
		"Conditions (2):",
		"  - foo: ComparisonError: Failed to load live state",
		"  - foo: operation Error: cluster unreachable",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestRenderTable_NoConditionsBlock(t *testing.T) {
	t.Parallel()

	healthy := "healthy"
	projects := []portal.EnvProject{
		{Name: "bar", Status: &healthy, Sync: &healthy, IngressURLs: []string{}, Conditions: []portal.AppCondition{}},
	}

	var buf bytes.Buffer
	if err := renderTable(&buf, false, projects); err != nil {
		t.Fatalf("renderTable error: %v", err)
	}

	if out := buf.String(); strings.Contains(out, "Conditions") {
		t.Errorf("output should not contain Conditions without diagnostics:\n%s", out)
	}
}

func TestRenderTable_NoProjects(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	if err := renderTable(&buf, false, []portal.EnvProject{}); err != nil {
		t.Fatalf("renderTable error: %v", err)
	}

	if got, want := buf.String(), "Projects (0):\n  (none)\n"; got != want {
		t.Errorf("renderTable = %q, want %q", got, want)
	}
}

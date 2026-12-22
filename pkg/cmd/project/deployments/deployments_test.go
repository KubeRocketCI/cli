package deployments

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/KubeRocketCI/cli/pkg/cmd/internal/cmdtest"
)

var newFactory = cmdtest.NewFactory

func TestDeployments_RequiresExactlyOnePositional(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{{}, {"a", "b"}} {
		cmd := NewCmdDeployments(newFactory(), nil)
		cmd.SetArgs(args)
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetErr(&bytes.Buffer{})

		if err := cmd.Execute(); err == nil {
			t.Errorf("expected error for args=%v", args)
		}
	}
}

func TestDeployments_RejectsInvalidProject(t *testing.T) {
	t.Parallel()

	cases := []string{"Bad_Name", "UPPER", strings.Repeat("a", 256)}

	for _, p := range cases {
		cmd := NewCmdDeployments(newFactory(), nil)
		cmd.SetArgs([]string{p})
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetErr(&bytes.Buffer{})

		err := cmd.Execute()
		if err == nil {
			t.Errorf("expected error for project=%q", p)
			continue
		}

		if !strings.Contains(err.Error(), "DNS-1123") {
			t.Errorf("project=%q: expected DNS-1123 message, got %v", p, err)
		}
	}
}

func TestDeployments_AcceptsValidArgs(t *testing.T) {
	t.Parallel()

	called := false

	cmd := NewCmdDeployments(newFactory(), func(opts *ListOptions) error {
		called = true

		if opts.Project != "my-app" {
			t.Errorf("Project = %q, want my-app", opts.Project)
		}

		return nil
	})

	cmd.SetArgs([]string{"my-app", "-o", "json"})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute error: %v", err)
	}

	if !called {
		t.Error("runF was not invoked")
	}
}

func TestDeployments_RejectsUnknownOutputFormat(t *testing.T) {
	t.Parallel()

	cmd := NewCmdDeployments(newFactory(), nil)
	cmd.SetArgs([]string{"my-app", "-o", "yaml"})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error for -o yaml")
	}

	if !strings.Contains(err.Error(), "unknown output format") {
		t.Errorf("unexpected error: %v", err)
	}
}

// portalWithoutRows answers each resource list with no items and the project
// read with status and body.
func portalWithoutRows(status int, body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		if r.URL.Path == "/v1/projects/my-app" {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))

			return
		}

		_, _ = w.Write([]byte(`{"items":[]}`))
	})
}

func TestDeployments_UnknownProjectIsAnError(t *testing.T) {
	t.Parallel()

	cmdtest.CheckErrorOutput(t, NewCmdDeployments,
		portalWithoutRows(http.StatusNotFound, `{"error":{"code":"NOT_FOUND","message":"Not Found"}}`),
		[]string{"my-app"}, `project "my-app" not found`)
}

func TestDeployments_ProjectWithoutDeploymentIsSuccess(t *testing.T) {
	t.Parallel()

	f, out := cmdtest.NewPortalFactory(t, portalWithoutRows(http.StatusOK, `{"name":"my-app"}`))

	if err := cmdtest.Execute(NewCmdDeployments, f, []string{"my-app", "-o", "json"}); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if want := `"rows": []`; !strings.Contains(out.String(), want) {
		t.Errorf("want %s in:\n%s", want, out)
	}
}

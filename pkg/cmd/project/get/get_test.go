package get

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/cmdtest"
)

func TestGet_NotFoundKeepsTheSentinel(t *testing.T) {
	t.Parallel()

	f, _ := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusNotFound, `{"error":{"code":"NOT_FOUND","message":"Not Found"}}`))

	err := cmdtest.Execute(NewCmdGet, f, []string{"my-app"})
	if err == nil {
		t.Fatal("expected an error for a missing project")
	}

	if want := `project "my-app" not found`; err.Error() != want {
		t.Errorf("error = %q, want %q", err, want)
	}

	if !errors.Is(err, portal.ErrNotFound) {
		t.Errorf("errors.Is(%q, portal.ErrNotFound) = false, want true", err)
	}
}

func TestGet_DetailShowsTheProjectFields(t *testing.T) {
	t.Parallel()

	f, out := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusOK, `{"name":"my-lib","namespace":"ns",
		"type":"library","language":"python","buildTool":"python","framework":null,"gitServer":"gitlab",
		"gitUrl":null,"defaultBranch":"master","ciTool":"tekton","versioningType":"semver","status":"failed",
		"message":"push failed","available":false,
		"portalUrl":"https://portal.example.com/c/in-cluster/projects/ns/my-lib"}`))

	if err := cmdtest.Execute(NewCmdGet, f, []string{"my-lib"}); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	var got []string
	for line := range strings.Lines(out.String()) {
		got = append(got, strings.Join(strings.Fields(line), " "))
	}

	want := []string{
		"Name: my-lib",
		"Namespace: ns",
		"Type: library",
		"Language: python",
		"Build Tool: python",
		"Git Server: gitlab",
		"Default Branch: master",
		"CI Tool: tekton",
		"Versioning: semver",
		"Status: failed",
		"Message: push failed",
		"Available: false",
		"Portal URL: https://portal.example.com/c/in-cluster/projects/ns/my-lib",
	}

	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("detail lines:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestGet_NameIsCheckedBeforeTheCall(t *testing.T) {
	t.Parallel()

	const shape = "<name> must be a valid DNS-1123 name: lowercase alphanumeric and '-', no dots"

	for name, want := range map[string]string{
		"": "<name> must not be empty", ".": shape, "..": shape, "My_App": shape, "my.app": shape,
		strings.Repeat("a", 254): "<name> must be at most 253 characters (DNS-1123)",
	} {
		opts, err := cmdtest.RunInTree(t, NewCmdGet, []string{name})
		if err == nil || err.Error() != want {
			t.Errorf("%q: err = %v, want %q", name, err, want)
		}

		if opts != nil {
			t.Errorf("%q: the run started", name)
		}
	}
}

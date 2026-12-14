package list

import (
	"net/http"
	"strings"
	"testing"

	"github.com/KubeRocketCI/cli/pkg/cmd/internal/cmdtest"
)

const libraryItem = `{"name":"my-lib","namespace":"ns","type":"library","language":"python","buildTool":"python",
	"framework":null,"gitServer":"gitlab","gitUrl":null,"defaultBranch":"master","ciTool":"tekton",
	"versioningType":null,"status":"failed","message":"push failed","available":false,"portalUrl":null}`

func TestList_TableShowsTheBuildFieldsAndADashForNull(t *testing.T) {
	t.Parallel()

	f, out := cmdtest.NewPortalFactory(t,
		cmdtest.PortalReply(http.StatusOK, `{"items":[`+libraryItem+`],"nextCursor":null}`))

	if err := cmdtest.Execute(NewCmdList, f, nil); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("want a header and one row, got:\n%s", out.String())
	}

	if got, want := strings.Fields(lines[0]), []string{
		"NAME", "TYPE", "LANGUAGE", "BUILD", "TOOL", "DEFAULT", "BRANCH", "CI", "TOOL", "VERSIONING", "STATUS",
	}; strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("header = %q, want %q", got, want)
	}

	if got, want := strings.Fields(lines[1]), []string{
		"my-lib", "library", "python", "python", "master", "tekton", "-", "failed",
	}; strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("row = %q, want %q", got, want)
	}

	if stderr := cmdtest.Stderr(f); stderr != "" {
		t.Errorf("a last page writes no note, got %q", stderr)
	}
}

func TestList_TableSaysWhenMoreProjectsExist(t *testing.T) {
	t.Parallel()

	f, _ := cmdtest.NewPortalFactory(t,
		cmdtest.PortalReply(http.StatusOK, `{"items":[`+libraryItem+`],"nextCursor":"c2"}`))

	if err := cmdtest.Execute(NewCmdList, f, nil); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if want := "Showing 1 project; more exist."; !strings.Contains(cmdtest.Stderr(f), want) {
		t.Errorf("stderr misses %q:\n%s", want, cmdtest.Stderr(f))
	}
}

func TestList_TableOfAnEmptyPage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, cursor, want string
	}{
		{"last page", "null", "No projects found"},
		{"more pages", `"c2"`, "No projects on this page"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f, out := cmdtest.NewPortalFactory(t,
				cmdtest.PortalReply(http.StatusOK, `{"items":[],"nextCursor":`+tt.cursor+`}`))

			if err := cmdtest.Execute(NewCmdList, f, nil); err != nil {
				t.Fatalf("Execute: %v", err)
			}

			if !strings.Contains(out.String(), tt.want) || strings.Count(out.String(), "\n") != 1 {
				t.Errorf("stdout = %q, want one line %q", out.String(), tt.want)
			}
		})
	}
}

func TestList_EmptyFilterIsRejectedBeforeTheCall(t *testing.T) {
	t.Parallel()

	for _, flag := range []string{"--type", "--search", "--cursor"} {
		opts, err := cmdtest.RunInTree(t, NewCmdList, []string{flag + "="})
		if want := flag + " requires a non-empty value"; err == nil || err.Error() != want {
			t.Errorf("%s: err = %v, want %q", flag, err, want)
		}

		if opts != nil {
			t.Errorf("%s: the run started", flag)
		}
	}
}

func TestList_LimitIsSentOnlyWhenSet(t *testing.T) {
	t.Parallel()

	opts, err := cmdtest.RunCmd(t, NewCmdList, nil)
	if err != nil || opts.Page.Limit != nil {
		t.Fatalf("no --limit: err = %v, Limit = %v; want no limit", err, opts.Page.Limit)
	}

	opts, err = cmdtest.RunCmd(t, NewCmdList, []string{"--limit", "0"})
	if err != nil || opts.Page.Limit == nil || *opts.Page.Limit != 0 {
		t.Fatalf("--limit 0: err = %v, Limit = %v; want 0 as given", err, opts.Page.Limit)
	}
}

func TestList_SearchTakesALeadingHyphen(t *testing.T) {
	t.Parallel()

	opts, err := cmdtest.RunInTree(t, NewCmdList, []string{"--search", "-service"})
	if err != nil || opts == nil || opts.Search != "-service" {
		t.Fatalf("err = %v, opts = %+v; want Search -service", err, opts)
	}
}

package logs

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/KubeRocketCI/cli/pkg/cmd/internal/cmdtest"
)

func TestLogs_FlagValidation(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		args []string
		want string
	}{
		"no task":        {[]string{"run-x"}, `required flag(s) "task" not set`},
		"no run":         {[]string{"--task", "compile"}, "a pipeline run name"},
		"unknown format": {[]string{"run-x", "--task", "compile", "-o", "yaml"}, "unknown output format: yaml"},
		"empty run":      {[]string{"", "--task", "compile"}, "<name> must not be empty"},
		"empty task":     {[]string{"run-x", "--task", ""}, "--task must not be empty"},
		"empty step": {
			[]string{"run-x", "--task", "compile", "--step", ""}, "--step requires a non-empty value",
		},
		"empty contains": {
			[]string{"run-x", "--task", "compile", "--contains", ""}, "--contains requires a non-empty value",
		},
		"zero lines":     {[]string{"run-x", "--task", "compile", "--lines", "0"}, "--lines must be 1 to 1000"},
		"too many lines": {[]string{"run-x", "--task", "compile", "--lines", "1001"}, "--lines must be 1 to 1000"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			opts, err := cmdtest.RunCmd(t, NewCmdLogs, tc.args)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error %q, got %v", tc.want, err)
			}

			if opts != nil {
				t.Error("runF must not be reached on invalid input")
			}
		})
	}
}

func TestLogs_OneCallWithTheContractNames(t *testing.T) {
	t.Parallel()

	const body = `{"state":"available","text":"ERROR one\nerror two","totalLines":400,"returnedLines":2,` +
		`"truncated":false,"stepFiltered":true,"matchedLines":2,"addedLater":true}`

	var (
		calls int
		path  string
		query url.Values
	)

	f, out := cmdtest.NewPortalFactory(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		path, query = r.URL.Path, r.URL.Query()

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))

	err := cmdtest.Execute(NewCmdLogs, f, []string{
		"run-x", "--task", "compile", "--step", "build", "--lines", "25", "--contains", "error", "-o", "json",
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}

	want := url.Values{
		"namespace": {"ns"}, "task": {"compile"}, "step": {"build"}, "lines": {"25"}, "contains": {"error"},
	}

	if calls != 1 || path != "/v1/pipelineruns/run-x/logs" || query.Encode() != want.Encode() {
		t.Errorf("calls = %d, path = %s, query = %s; want 1 call with %s", calls, path, query.Encode(), want.Encode())
	}

	var got, api any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, out.String())
	}

	_ = json.Unmarshal([]byte(body), &api)

	gotJSON, _ := json.Marshal(got)
	apiJSON, _ := json.Marshal(api)

	if string(gotJSON) != string(apiJSON) {
		t.Errorf("JSON output differs from the API answer:\ngot  %s\nwant %s", gotJSON, apiJSON)
	}
}

func TestLogs_TableShowsTextOrState(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		body       string
		args       []string
		wantOut    string
		wantStderr string
	}{
		"available, cut": {
			body: `{"state":"available","text":"line 99\nline 100","totalLines":100,"returnedLines":2,` +
				`"truncated":true,"stepFiltered":false}`,
			args:       []string{"--step", "push"},
			wantOut:    "line 99\nline 100\n",
			wantStderr: "showing the newest 2 of 100 lines",
		},
		"in progress": {
			body:    `{"state":"notReady","reason":"runInProgress"}`,
			wantOut: "krci pipelinerun get run-x --wait",
		},
		"not archived yet": {
			body:    `{"state":"notReady","reason":"notArchivedYet","retryAfterSeconds":2}`,
			wantOut: "retry in 2s",
		},
		"skipped task": {
			body:    `{"state":"unavailable","reason":"taskNotRun"}`,
			wantOut: "Task compile did not run",
		},
		"not stored": {
			body:    `{"state":"unavailable","reason":"logNotStored"}`,
			wantOut: "a later call does not help",
		},
		"empty": {
			body:    `{"state":"empty","totalLines":0}`,
			wantOut: "is empty",
		},
		"no match": {
			body:    `{"state":"noMatch","searchedLines":120}`,
			args:    []string{"--contains", "panic"},
			wantOut: `No line of 120 holds "panic"`,
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f, out := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusOK, tc.body))

			if err := cmdtest.Execute(NewCmdLogs, f, append([]string{"run-x", "--task", "compile"}, tc.args...)); err != nil {
				t.Fatalf("a log state is a result, not an error: %v", err)
			}

			if !strings.Contains(out.String(), tc.wantOut) {
				t.Errorf("stdout misses %q:\n%s", tc.wantOut, out.String())
			}

			if !strings.Contains(cmdtest.Stderr(f), tc.wantStderr) {
				t.Errorf("stderr misses %q:\n%s", tc.wantStderr, cmdtest.Stderr(f))
			}
		})
	}
}

func TestLogs_ContainsCanStartWithADash(t *testing.T) {
	t.Parallel()

	opts, err := cmdtest.RunInTree(t, NewCmdLogs, []string{"run-x", "--task", "compile", "--contains", "--force"})
	if err != nil || opts.Contains != "--force" {
		t.Fatalf("want --contains --force accepted, got %v", err)
	}
}

func TestTruncationNote_NamesTheLimitThatCut(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		returned, total, requested int
		step, contains             bool
		want                       string
	}{
		"a long line, nothing dropped": {40, 40, 100, false, false,
			"a line longer than the line length limit lost its end"},
		"line limit": {100, 400, 100, false, false,
			"showing the newest 100 of 400 lines; raise --lines or add --contains"},
		"line limit with --contains": {100, 250, 100, false, true,
			"showing the newest 100 of 250 lines; raise --lines"},
		"line limit at the maximum": {1000, 4000, 1000, false, false,
			"showing the newest 1000 of 4000 lines, the most --lines allows; narrow it with --step or --contains"},
		"size limit": {320, 900, 500, false, false, "showing the newest 320 of 900 lines; the size limit of " +
			"the answer cut the text, narrow it with --step or --contains"},
		"size limit with --step": {320, 900, 500, true, false, "showing the newest 320 of 900 lines; the " +
			"size limit of the answer cut the text, narrow it with --contains"},
		"size limit with --step and --contains": {320, 900, 500, true, true, "showing the newest 320 of 900 " +
			"lines; the size limit of the answer cut the text, narrow it with a more specific --contains"},
	}

	for name, tc := range cases {
		if got := truncationNote(tc.returned, tc.total, tc.requested, tc.step, tc.contains); got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}

func TestLogs_TruncationNoteUsesTheMatchedLinesAndDefaultLimit(t *testing.T) {
	t.Parallel()

	f, _ := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusOK,
		`{"state":"available","text":"x","totalLines":900,"returnedLines":100,"truncated":true,`+
			`"stepFiltered":false,"matchedLines":250}`))

	if err := cmdtest.Execute(NewCmdLogs, f, []string{"run-x", "--task", "compile", "--contains", "err"}); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	stderr := cmdtest.Stderr(f)
	if !strings.Contains(stderr, "showing the newest 100 of 250 lines; raise --lines") ||
		strings.Contains(stderr, "add --contains") {
		t.Errorf("want the line-limit note without --contains advice, got:\n%s", stderr)
	}
}

package stop

import (
	"net/http"
	"path"
	"strconv"
	"strings"
	"testing"

	"github.com/KubeRocketCI/cli/pkg/cmd/internal/cmdtest"
)

func TestStop_InputValidation(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		args []string
		want string
	}{
		"no name":        {nil, "requires at least one pipeline run name"},
		"empty name":     {[]string{"run-a", ""}, `<name> "" must not be empty`},
		"uppercase name": {[]string{"run-a", "Run_B"}, `<name> "Run_B" must be a valid DNS-1123 name: lowercase alphanumeric, '-' and '.'`},
		"long name":      {[]string{strings.Repeat("r", 254)}, "must be at most 253 characters"},
		"too many names": {manyNames(101), "at most 100 pipeline run names, got 101"},
		"unknown format": {[]string{"run-a", "-o", "yaml"}, "unknown output format: yaml"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			opts, err := cmdtest.RunCmd(t, NewCmdStop, tc.args)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error %q, got %v", tc.want, err)
			}

			if opts != nil {
				t.Error("runF must not be reached on invalid input")
			}
		})
	}
}

func manyNames(n int) []string {
	names := make([]string, n)
	for i := range names {
		names[i] = "run-" + strconv.Itoa(i)
	}

	return names
}

func TestStop_TakesDottedNamesAndAHundredNames(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{{"run.a"}, manyNames(100)} {
		if _, err := cmdtest.RunCmd(t, NewCmdStop, args); err != nil {
			t.Errorf("%d names: %v", len(args), err)
		}
	}
}

func TestStop_TakesEachNameInOrder(t *testing.T) {
	t.Parallel()

	opts, err := cmdtest.RunCmd(t, NewCmdStop, []string{"run-b", "run-a", "run-b"})
	if err != nil {
		t.Fatalf("RunCmd: %v", err)
	}

	if got := strings.Join(opts.Names, " "); got != "run-b run-a run-b" {
		t.Errorf("Names = %q", got)
	}
}

// stopReplies answers the PATCH of each run with the result results gives; a
// result that starts with a digit is that HTTP status with no body.
func stopReplies(results map[string]string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := path.Base(r.URL.Path)

		if status, err := strconv.Atoi(results[name]); err == nil {
			w.WriteHeader(status)

			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"namespace":"ns","name":"` + name + `",` + results[name] + `}`))
	})
}

func TestStop_TableHasOneRowForEachRunAndFailsWhenARunFailed(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		names   []string
		results map[string]string
		wantOut []string
		wantErr string
	}{
		"stopping and skipped": {
			results: map[string]string{
				"run-a": `"result":"stopping"`,
				"run-b": `"result":"skipped","reason":"already_done"`,
			},
			wantOut: []string{"NAME", "REASON", "run-a", "stopping", "run-b", "skipped", "already_done"},
		},
		"failed": {
			results: map[string]string{
				"run-a": `"result":"failed","reason":"forbidden"`,
				"run-b": `"result":"stopping"`,
			},
			wantOut: []string{"run-a", "failed", "forbidden", "run-b", "stopping"},
			wantErr: "1 of 2 pipeline runs failed to stop",
		},
		"second of three failed": {
			names: []string{"run-a", "run-b", "run-c"},
			results: map[string]string{
				"run-a": `"result":"stopping"`,
				"run-b": `"result":"failed","reason":"error"`,
				"run-c": `"result":"skipped","reason":"already_done"`,
			},
			wantOut: []string{"run-a", "stopping", "run-b", "failed", "error", "run-c", "skipped", "already_done"},
			wantErr: "1 of 3 pipeline runs failed to stop",
		},
		"second of three answers 500": {
			names: []string{"run-a", "run-b", "run-c"},
			results: map[string]string{
				"run-a": `"result":"stopping"`,
				"run-b": "500",
				"run-c": `"result":"stopping"`,
			},
			wantOut: []string{"run-a", "stopping", "run-b", "failed", "error", "run-c"},
			wantErr: "1 of 3 pipeline runs failed to stop",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			names := tc.names
			if names == nil {
				names = []string{"run-a", "run-b"}
			}

			f, out := cmdtest.NewPortalFactory(t, stopReplies(tc.results))

			err := cmdtest.Execute(NewCmdStop, f, names)
			if tc.wantErr == "" && err != nil {
				t.Fatalf("Execute: %v", err)
			}

			if tc.wantErr != "" && (err == nil || err.Error() != tc.wantErr) {
				t.Fatalf("want error %q, got %v", tc.wantErr, err)
			}

			lines := strings.Split(strings.TrimSpace(out.String()), "\n")
			if len(lines) != len(names)+1 {
				t.Fatalf("want a header and %d rows, got:\n%s", len(names), out.String())
			}

			for i, name := range names {
				if !strings.HasPrefix(lines[i+1], name+" ") {
					t.Errorf("row %d is not %s:\n%s", i+1, name, out.String())
				}
			}

			for _, want := range tc.wantOut {
				if !strings.Contains(out.String(), want) {
					t.Errorf("table misses %q:\n%s", want, out.String())
				}
			}
		})
	}
}

func TestStop_MissingRouteOnTheSecondNameEndsTheCommandWithTheUpgradeHint(t *testing.T) {
	t.Parallel()

	var paths []string

	f, out := cmdtest.NewPortalFactory(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)

		w.Header().Set("Content-Type", "application/json")

		if path.Base(r.URL.Path) == "run-b" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"Route PATCH:/rest/v1/pipelineruns/run-b not found",` +
				`"error":"Not Found","statusCode":404}`))

			return
		}

		_, _ = w.Write([]byte(`{"namespace":"ns","name":"` + path.Base(r.URL.Path) + `","result":"stopping"}`))
	}))

	err := cmdtest.Execute(NewCmdStop, f, []string{"run-a", "run-b", "run-c"})
	if err == nil || !strings.Contains(err.Error(),
		"portal has no endpoint for this command (Route PATCH:/rest/v1/pipelineruns/run-b not found); upgrade the portal") {
		t.Fatalf("want the upgrade hint, got %v", err)
	}

	if out.Len() != 0 {
		t.Errorf("want no output, got:\n%s", out.String())
	}

	if len(paths) != 2 {
		t.Errorf("want 2 calls, got %v", paths)
	}
}

func TestStop_UnauthorizedOnTheSecondNameEndsTheCommand(t *testing.T) {
	t.Parallel()

	f, out := cmdtest.NewPortalFactory(t, stopReplies(map[string]string{
		"run-a": `"result":"stopping"`,
		"run-b": "401",
		"run-c": `"result":"stopping"`,
	}))

	err := cmdtest.Execute(NewCmdStop, f, []string{"run-a", "run-b", "run-c"})
	if err == nil || !strings.Contains(err.Error(), "krci auth login") {
		t.Fatalf("want the auth error, got %v", err)
	}

	if out.Len() != 0 {
		t.Errorf("want no output, got:\n%s", out.String())
	}
}

package stop

import (
	"net/http"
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
		"name with dot":  {[]string{"run-a", "run.b"}, `<name> "run.b" must be a valid DNS-1123 name`},
		"long name":      {[]string{strings.Repeat("r", 254)}, "must be at most 253 characters"},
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

func TestStop_TableHasOneRowForEachRunAndFailsWhenARunFailed(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		body    string
		wantOut []string
		wantErr string
	}{
		"stopping and skipped": {
			body: `{"results":[{"namespace":"ns","name":"run-a","result":"stopping"},` +
				`{"namespace":"ns","name":"run-b","result":"skipped","reason":"already_done"}],` +
				`"summary":{"stopping":1,"skipped":1,"failed":0}}`,
			wantOut: []string{"NAME", "REASON", "run-a", "stopping", "run-b", "skipped", "already_done"},
		},
		"failed": {
			body: `{"results":[{"namespace":"ns","name":"run-a","result":"failed","reason":"forbidden"},` +
				`{"namespace":"ns","name":"run-b","result":"stopping"}],` +
				`"summary":{"stopping":1,"skipped":0,"failed":1}}`,
			wantOut: []string{"run-a", "failed", "forbidden", "run-b", "stopping"},
			wantErr: "1 of 2 pipeline runs failed to stop",
		},
		"failed result, no summary": {
			body: `{"results":[{"namespace":"ns","name":"run-a","result":"failed","reason":"error"},` +
				`{"namespace":"ns","name":"run-b","result":"skipped","reason":"not_found"}]}`,
			wantOut: []string{"run-a", "failed", "error", "run-b", "skipped", "not_found"},
			wantErr: "1 of 2 pipeline runs failed to stop",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			f, out := cmdtest.NewPortalFactory(t, cmdtest.PortalReply(http.StatusOK, tc.body))

			err := cmdtest.Execute(NewCmdStop, f, []string{"run-a", "run-b"})
			if tc.wantErr == "" && err != nil {
				t.Fatalf("Execute: %v", err)
			}

			if tc.wantErr != "" && (err == nil || err.Error() != tc.wantErr) {
				t.Fatalf("want error %q, got %v", tc.wantErr, err)
			}

			lines := strings.Split(strings.TrimSpace(out.String()), "\n")
			if len(lines) != 3 {
				t.Errorf("want a header and 2 rows, got:\n%s", out.String())
			}

			for _, want := range tc.wantOut {
				if !strings.Contains(out.String(), want) {
					t.Errorf("table misses %q:\n%s", want, out.String())
				}
			}
		})
	}
}

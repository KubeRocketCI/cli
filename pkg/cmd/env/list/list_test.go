package list

import (
	"bytes"
	"strings"
	"testing"

	"github.com/KubeRocketCI/cli/pkg/cmd/internal/cmdtest"
)

var newFactory = cmdtest.NewFactory

func TestList_RejectsUnknownOutputFormat(t *testing.T) {
	t.Parallel()

	cmd := NewCmdList(newFactory(), nil)
	cmd.SetArgs([]string{"-o", "yaml"})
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

func TestList_RejectsInvalidCluster(t *testing.T) {
	t.Parallel()

	cmd := NewCmdList(newFactory(), nil)
	cmd.SetArgs([]string{"--cluster", "BAD"})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error for invalid cluster")
	}

	if !strings.Contains(err.Error(), "DNS-1123") {
		t.Errorf("expected DNS-1123 message, got: %v", err)
	}
}

func TestList_AcceptsValidFlags(t *testing.T) {
	t.Parallel()

	called := false

	cmd := NewCmdList(newFactory(), func(opts *ListOptions) error {
		called = true

		if opts.Deployment != "my-pipeline" {
			t.Errorf("Deployment = %q, want my-pipeline", opts.Deployment)
		}

		if opts.Cluster != "in-cluster" {
			t.Errorf("Cluster = %q, want in-cluster", opts.Cluster)
		}

		if opts.OutputFormat != "json" {
			t.Errorf("OutputFormat = %q, want json", opts.OutputFormat)
		}

		return nil
	})

	cmd.SetArgs([]string{"--deployment", "my-pipeline", "--cluster", "in-cluster", "-o", "json"})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute error: %v", err)
	}

	if !called {
		t.Error("runF was not invoked")
	}
}

func TestList_FilterValues(t *testing.T) {
	t.Parallel()

	name63, name64 := strings.Repeat("a", 63), strings.Repeat("a", 64)

	cases := map[string]struct {
		args []string
		want string
	}{
		"63-char deployment": {args: []string{"--deployment", name63}},
		"64-char deployment": {args: []string{"--deployment", name64}, want: "--deployment is not a valid deployment name: use at most 63 characters"},
		"invalid deployment": {args: []string{"--deployment", "Bad_Name"}, want: "--deployment is not a valid deployment name: use lowercase"},
		"empty deployment":   {args: []string{"--deployment", ""}, want: "--deployment must not be empty"},
		"64-char cluster":    {args: []string{"--cluster", name64}},
		"empty cluster":      {args: []string{"--cluster", ""}, want: "--cluster must not be empty"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			opts, err := cmdtest.RunCmd(t, NewCmdList, tc.args)
			if tc.want == "" {
				if err != nil || opts == nil {
					t.Fatalf("expected the run function to be reached, got error %v", err)
				}

				return
			}

			if err == nil || !strings.Contains(err.Error(), tc.want) || opts != nil {
				t.Errorf("error = %v, want it to contain %q before the run function", err, tc.want)
			}
		})
	}
}

func TestList_RejectsPositionalArgs(t *testing.T) {
	t.Parallel()

	cmd := NewCmdList(newFactory(), nil)
	cmd.SetArgs([]string{"frobnicate"})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})

	if err := cmd.Execute(); err == nil {
		t.Fatal("expected error for stray positional arg")
	}
}

package list

import (
	"bytes"
	"strings"
	"testing"

	"github.com/KubeRocketCI/cli/pkg/cmd/internal/cmdtest"
)

func TestList_RejectsPositionalArgs(t *testing.T) {
	t.Parallel()

	cmd := NewCmdList(cmdtest.NewFactory(), nil)
	cmd.SetArgs([]string{"frobnicate"})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error for stray positional arg")
	}
}

func TestList_RejectsUnknownOutputFormat(t *testing.T) {
	t.Parallel()

	cmd := NewCmdList(cmdtest.NewFactory(), nil)
	cmd.SetArgs([]string{"-o", "yaml"})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})

	err := cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "unknown output format") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestList_PageBounds(t *testing.T) {
	t.Parallel()

	cases := []struct {
		args []string
		want string
	}{
		{[]string{"--page", "0"}, "--page must be >= 1"},
		{[]string{"--page-size", "0"}, "--page-size must be between 1 and 100"},
		{[]string{"--page-size", "101"}, "--page-size must be between 1 and 100"},
		{[]string{"--page-size", "500"}, "--page-size must be between 1 and 100"},
	}
	for _, tc := range cases {
		cmd := NewCmdList(cmdtest.NewFactory(), nil)
		cmd.SetArgs(tc.args)
		cmd.SetOut(&bytes.Buffer{})
		cmd.SetErr(&bytes.Buffer{})

		err := cmd.Execute()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("args %v: got %v, want substr %q", tc.args, err, tc.want)
		}
	}
}

// TestList_OutputFormats pins the -o values list.go passes to render.ValidateOutputFormat.
func TestList_OutputFormats(t *testing.T) {
	t.Parallel()

	for _, format := range []string{"", "json", "table"} {
		t.Run("format="+format, func(t *testing.T) {
			t.Parallel()

			var captured *ListOptions
			cmd := NewCmdList(cmdtest.NewFactory(), func(o *ListOptions) error {
				captured = o
				return nil
			})

			args := []string{}
			if format != "" {
				args = append(args, "-o", format)
			}
			cmd.SetArgs(args)
			cmd.SetOut(&bytes.Buffer{})
			cmd.SetErr(&bytes.Buffer{})

			if err := cmd.Execute(); err != nil {
				t.Fatalf("Execute(-o %q): %v", format, err)
			}
			if captured == nil || captured.OutputFormat != format {
				t.Errorf("captured OutputFormat = %+v, want %q", captured, format)
			}
		})
	}
}

func TestList_RunFInjection(t *testing.T) {
	t.Parallel()

	var captured *ListOptions
	runF := func(o *ListOptions) error {
		captured = o
		return nil
	}

	cmd := NewCmdList(cmdtest.NewFactory(), runF)
	cmd.SetArgs([]string{"--page", "3", "--page-size", "50", "--search", "pay",
		"--include-inactive", "--include-children", "-o", "json"})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute error: %v", err)
	}
	if captured == nil {
		t.Fatal("runF not invoked")
	}
	if captured.Page != 3 || captured.PageSize != 50 || captured.Search != "pay" ||
		!captured.IncludeInactive || !captured.IncludeChildren || captured.OutputFormat != "json" {
		t.Errorf("captured: %+v", captured)
	}
}

func TestFormatLastBom_ZeroIsDash(t *testing.T) {
	t.Parallel()

	if got := formatLastBom(0); got != "—" {
		t.Errorf("formatLastBom(0) = %q; want dash", got)
	}
}

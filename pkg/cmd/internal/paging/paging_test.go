package paging

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/KubeRocketCI/cli/internal/cmdutil"
	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/internal/ptr"
)

// sgr matches the colour sequences of the dim notes.
var sgr = regexp.MustCompile("\x1b\\[[0-9;]*m")

var projects = Noun{One: "project", Many: "projects"}

func run(t *testing.T, args ...string) (portal.PageQuery, error) {
	t.Helper()

	var got portal.PageQuery

	root := &cobra.Command{Use: "krci"}
	cmd := &cobra.Command{Use: "list"}
	flags := AddFlags(cmd, projects)
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		q, err := flags.Query(cmd)
		got = q

		return err
	}

	root.AddCommand(cmd)
	cmdutil.FinalizeTree(root)
	root.SetArgs(append([]string{"list"}, args...))
	root.SetOut(io.Discard)
	root.SetErr(io.Discard)

	return got, root.Execute()
}

func TestAddFlagsInRange_UsageNamesTheRangeOfTheRoute(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		add  func(*cobra.Command) *Flags
		want string
	}{
		"the standard range": {
			add:  func(cmd *cobra.Command) *Flags { return AddFlags(cmd, projects) },
			want: "Maximum number of projects, 1 to 100 (default 50)",
		},
		"a range of the route": {
			add: func(cmd *cobra.Command) *Flags {
				return AddFlagsInRange(cmd, projects, Range{Default: 20, Max: 50})
			},
			want: "Maximum number of projects, 1 to 50 (default 20)",
		},
	} {
		cmd := &cobra.Command{Use: "list"}
		tc.add(cmd)

		assert.Equal(t, tc.want, cmd.Flags().Lookup("limit").Usage, name)
	}
}

func TestQuery(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		args    []string
		want    portal.PageQuery
		wantErr string
	}{
		"no flags":             {},
		"limit sent as given":  {args: []string{"--limit", "0"}, want: portal.PageQuery{Limit: ptr.To(0)}},
		"limit over the range": {args: []string{"--limit", "101"}, want: portal.PageQuery{Limit: ptr.To(101)}},
		"cursor":               {args: []string{"--cursor", "eyJ9"}, want: portal.PageQuery{Cursor: "eyJ9"}},
		"empty cursor":         {args: []string{"--cursor="}, wantErr: "--cursor requires a non-empty value"},
		"cursor swallowed a flag": {
			args: []string{"--cursor", "--limit", "5"}, wantErr: "flag needs an argument: --cursor",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got, err := run(t, tc.args...)
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestPrint(t *testing.T) {
	t.Parallel()

	rowsPrinted := errors.New("rows printed")

	cases := map[string]struct {
		shown          int
		next           *string
		limit          *int
		stdout, stderr string
	}{
		"last page": {
			shown: 2, stdout: "rows\n",
		},
		"no items": {
			stdout: "No projects found\n",
		},
		"empty page, more exist": {
			next: ptr.To("c2"), stdout: "No projects on this page\n",
			stderr: "More projects exist. Read the next page: --cursor with the nextCursor of -o json\n",
		},
		"one item, more exist": {
			shown: 1, next: ptr.To("c2"), stdout: "rows\n",
			stderr: "Showing 1 project; more exist. Show up to 100: add --limit 100\n",
		},
		"more exist under a limit": {
			shown: 2, next: ptr.To("c2"), limit: ptr.To(2), stdout: "rows\n",
			stderr: "Showing 2 projects; more exist. Show up to 100: add --limit 100\n",
		},
		"more exist at the maximum limit": {
			shown: 2, next: ptr.To("c2"), limit: ptr.To(100), stdout: "rows\n",
			stderr: "Showing 2 projects; more exist. Read the next page: --cursor with the nextCursor of -o json\n",
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var stdout, stderr bytes.Buffer

			err := Print(&stdout, &stderr, projects, Page{Shown: tc.shown, NextCursor: tc.next, Limit: tc.limit},
				func() error {
					_, err := fmt.Fprintln(&stdout, "rows")

					return err
				})
			require.NoError(t, err)
			assert.Equal(t, tc.stdout, sgr.ReplaceAllString(stdout.String(), ""))
			assert.Equal(t, tc.stderr, sgr.ReplaceAllString(stderr.String(), ""))
		})
	}

	t.Run("a route with a lower maximum limit", func(t *testing.T) {
		t.Parallel()

		for name, tc := range map[string]struct {
			limit  *int
			stderr string
		}{
			"below the maximum": {
				limit: ptr.To(20), stderr: "Showing 2 projects; more exist. Show up to 50: add --limit 50\n",
			},
			"at the maximum": {
				limit:  ptr.To(50),
				stderr: "Showing 2 projects; more exist. Read the next page: --cursor with the nextCursor of -o json\n",
			},
		} {
			var stdout, stderr bytes.Buffer

			err := Print(&stdout, &stderr, projects, Page{Shown: 2, NextCursor: ptr.To("c2"), Limit: tc.limit, Max: 50},
				func() error { return nil })
			require.NoError(t, err, name)
			assert.Equal(t, tc.stderr, sgr.ReplaceAllString(stderr.String(), ""), name)
		}
	})

	t.Run("an error of the rows is returned", func(t *testing.T) {
		t.Parallel()

		err := Print(io.Discard, io.Discard, projects, Page{Shown: 1}, func() error { return rowsPrinted })
		require.ErrorIs(t, err, rowsPrinted)
	})
}

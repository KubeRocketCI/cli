// Package list implements the "krci branch list" command.
package list

import (
	"context"
	"io"

	"github.com/spf13/cobra"

	"github.com/KubeRocketCI/cli/internal/cmdutil"
	"github.com/KubeRocketCI/cli/internal/iostreams"
	"github.com/KubeRocketCI/cli/internal/output"
	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/branch"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/paging"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/render"
)

type ListOptions struct {
	IO           *iostreams.IOStreams
	Services     func() (*portal.Services, error)
	Project      string
	Page         portal.PageQuery
	OutputFormat string
}

var noun = paging.Noun{One: "branch", Many: "branches"}

// NewCmdList returns the "branch list" cobra.Command.
// runF is the business logic function; pass nil to use the default listRun.
func NewCmdList(f *cmdutil.Factory, runF func(*ListOptions) error) *cobra.Command {
	opts := &ListOptions{
		IO:       f.IOStreams,
		Services: f.Services,
	}

	var page *paging.Flags

	cmd := &cobra.Command{
		Use:     "list <project>",
		Short:   "List the branches of a project",
		Aliases: []string{"ls"},
		Long: `List the branches of a project with one call of the KubeRocketCI API, one
page at a time. The API answers up to 50 branches by default; --limit sets 1
to 100. A next page exists when nextCursor of the JSON output is not null:
pass it to --cursor.

READY is true when the status is created and the branch is not stale. STALE is
true when the codebase operator did not find the Git branch in the Git
repository at its last check; a build of a stale branch does not start.`,
		Example: `  # Branches of a project
  krci branch list my-app

  # The next page
  krci branch list my-app --limit 10 --cursor "$(krci branch list my-app --limit 10 -o json | jq -r .nextCursor)"

  # Names of the branches that can build
  krci branch list my-app -o json | jq -r '.items[] | select(.available) | .name'`,
		Args: cmdutil.ExactArgs(1, "a project name", "to find project names: krci project list"),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.Project = args[0]

			if err := opts.validate(); err != nil {
				return err
			}

			var err error
			if opts.Page, err = page.Query(cmd); err != nil {
				return err
			}

			if runF != nil {
				return runF(opts)
			}

			return listRun(cmd.Context(), opts)
		},
	}

	page = paging.AddFlags(cmd, noun)
	cmd.Flags().StringVarP(&opts.OutputFormat, "output", "o", "", render.OutputFlagUsage)

	return cmd
}

func (opts *ListOptions) validate() error {
	if err := cmdutil.ValidateK8sName("<project>", opts.Project); err != nil {
		return err
	}

	return render.ValidateJSONOrTable(opts.OutputFormat)
}

func listRun(ctx context.Context, opts *ListOptions) error {
	services, err := opts.Services()
	if err != nil {
		return err
	}

	page, err := services.Branch().List(ctx, opts.Project, opts.Page)
	if err != nil {
		if portal.IsUntaggedNotFound(err) {
			return cmdutil.Rewritef(err, "project %q not found", opts.Project)
		}

		return render.HandleAuthError(err)
	}

	return render.RenderBare(opts.IO, opts.OutputFormat, page, func(w io.Writer, isTTY bool) error {
		return paging.Print(w, opts.IO.ErrOut, noun,
			paging.Page{Shown: len(page.Items), NextCursor: page.NextCursor, Limit: opts.Page.Limit},
			func() error { return renderTable(w, isTTY, page) })
	})
}

func renderTable(w io.Writer, isTTY bool, page *portal.BranchPage) error {
	rows := make([][]output.Cell, 0, len(page.Items))
	for i := range page.Items {
		rows = append(rows, branch.Row(&page.Items[i]))
	}

	return output.PrintTable(w, isTTY, branch.Headers, rows)
}

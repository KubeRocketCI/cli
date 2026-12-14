// Package list implements the "krci branch list" command.
package list

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/KubeRocketCI/cli/internal/cmdutil"
	"github.com/KubeRocketCI/cli/internal/iostreams"
	"github.com/KubeRocketCI/cli/internal/output"
	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/branch"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/render"
)

type ListOptions struct {
	IO       *iostreams.IOStreams
	Services func() (*portal.Services, error)
	Project  string
	// Limit is nil when --limit is not set.
	Limit        *int
	Cursor       string
	OutputFormat string
}

// NewCmdList returns the "branch list" cobra.Command.
// runF is the business logic function; pass nil to use the default listRun.
func NewCmdList(f *cmdutil.Factory, runF func(*ListOptions) error) *cobra.Command {
	opts := &ListOptions{
		IO:       f.IOStreams,
		Services: f.Services,
	}

	var limit int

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
			if cmd.Flags().Changed("limit") {
				opts.Limit = &limit
			}

			if err := opts.validate(cmd.Flags().Changed("cursor")); err != nil {
				return err
			}

			if runF != nil {
				return runF(opts)
			}

			return listRun(cmd.Context(), opts)
		},
	}

	cmd.Flags().IntVar(&limit, "limit", 0, "Maximum number of branches, 1 to 100 (default 50)")
	cmd.Flags().StringVar(&opts.Cursor, "cursor", "",
		"The nextCursor of the -o json output, to read the next page")
	// A cursor is opaque base64url and can start with "-".
	cmdutil.MarkFreeText(cmd.Flags(), "cursor")
	cmd.Flags().StringVarP(&opts.OutputFormat, "output", "o", "", render.OutputFlagUsage)

	return cmd
}

func (opts *ListOptions) validate(cursorSet bool) error {
	if err := cmdutil.ValidateK8sName("<project>", opts.Project); err != nil {
		return err
	}

	if err := cmdutil.ValidateNonEmptyFlag("cursor", cursorSet, opts.Cursor); err != nil {
		return err
	}

	return render.ValidateOutputFormat(opts.OutputFormat, render.FormatJSON, render.FormatTable)
}

func listRun(ctx context.Context, opts *ListOptions) error {
	services, err := opts.Services()
	if err != nil {
		return err
	}

	page, err := services.Branch().List(ctx, opts.Project, portal.PageQuery{Limit: opts.Limit, Cursor: opts.Cursor})
	if err != nil {
		return render.HandleAuthError(err)
	}

	return render.RenderBare(opts.IO, opts.OutputFormat, page, func(w io.Writer, isTTY bool) error {
		return renderTable(w, isTTY, opts, page)
	})
}

func renderTable(w io.Writer, isTTY bool, opts *ListOptions, page *portal.BranchPage) error {
	switch {
	case len(page.Items) > 0:
		rows := make([][]output.Cell, 0, len(page.Items))
		for i := range page.Items {
			rows = append(rows, branch.Row(&page.Items[i]))
		}

		if err := output.PrintTable(w, isTTY, branch.Headers, rows); err != nil {
			return err
		}
	case page.NextCursor != nil:
		if _, err := fmt.Fprintln(w, output.DimStyle.Render("No branches on this page")); err != nil {
			return err
		}
	default:
		_, err := fmt.Fprintln(w, output.DimStyle.Render("The project "+opts.Project+" has no branches"))

		return err
	}

	if page.NextCursor != nil {
		_, _ = fmt.Fprintln(opts.IO.ErrOut, output.DimStyle.Render(
			"More branches exist. The nextCursor of the -o json output reads the next page with --cursor"))
	}

	return nil
}

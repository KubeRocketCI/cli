// Package list implements the "krci project list" command.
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
	"github.com/KubeRocketCI/cli/internal/ptr"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/discovery"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/render"
)

// ListOptions holds all inputs for the project list command. Limit is nil
// when --limit is not set.
type ListOptions struct {
	IO           *iostreams.IOStreams
	Services     func() (*portal.Services, error)
	Type         string
	Search       string
	Limit        *int
	Cursor       string
	OutputFormat string
}

// NewCmdList returns the "project list" cobra.Command.
// runF is the business logic function; pass nil to use the default listRun.
func NewCmdList(f *cmdutil.Factory, runF func(*ListOptions) error) *cobra.Command {
	opts := &ListOptions{
		IO:       f.IOStreams,
		Services: f.Services,
	}

	var limit int

	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List projects",
		Aliases: []string{"ls"},
		Long: `List the projects of a namespace, sorted by name, with one call of the
KubeRocketCI API. A page holds at most --limit projects, 50 by default. Scripts
page with the nextCursor of the JSON answer and --cursor. The API checks the
values of --type, --search, --limit and --cursor.`,
		Example: `  # List the projects
  krci project list

  # Only libraries
  krci project list --type library

  # Projects whose name contains "api", any case
  krci project list --search api

  # JSON for scripts and agents; pass nextCursor to --cursor for the next page
  krci project list --limit 20 -o json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			changed := cmd.Flags().Changed
			if changed("limit") {
				opts.Limit = &limit
			}

			for _, f := range []struct{ name, value string }{
				{"type", opts.Type}, {"search", opts.Search}, {"cursor", opts.Cursor},
			} {
				if err := cmdutil.ValidateNonEmptyFlag(f.name, changed(f.name), f.value); err != nil {
					return err
				}
			}

			if err := render.ValidateJSONOrTable(opts.OutputFormat); err != nil {
				return err
			}

			if runF != nil {
				return runF(opts)
			}

			return listRun(cmd.Context(), opts)
		},
	}

	cmd.Flags().StringVar(&opts.Type, "type", "",
		"Filter by project type (application, autotest, library, infrastructure, system)")
	cmd.Flags().StringVar(&opts.Search, "search", "",
		"Filter by a part of the project name: letters, digits, '-' and '.'; any case")
	cmdutil.MarkFreeText(cmd.Flags(), "search")
	cmd.Flags().IntVar(&limit, "limit", 0, "Maximum number of projects, 1 to 100 (default 50)")
	cmd.Flags().StringVar(&opts.Cursor, "cursor", "",
		"For scripts: the nextCursor of the -o json output, to read the next page with the same filters")
	cmd.Flags().StringVarP(&opts.OutputFormat, "output", "o", "", render.OutputFlagUsage)

	return cmd
}

func listRun(ctx context.Context, opts *ListOptions) error {
	services, err := opts.Services()
	if err != nil {
		return err
	}

	page, err := services.Project().List(ctx, portal.ProjectQuery{
		Type:      opts.Type,
		Search:    opts.Search,
		PageQuery: portal.PageQuery{Limit: opts.Limit, Cursor: opts.Cursor},
	})
	if err != nil {
		return render.HandleAuthError(err)
	}

	return render.RenderBare(opts.IO, opts.OutputFormat, page, func(w io.Writer, isTTY bool) error {
		return renderTable(w, opts.IO.ErrOut, isTTY, page)
	})
}

var headers = []string{
	"NAME", "TYPE", "LANGUAGE", "BUILD TOOL", "DEFAULT BRANCH", "CI TOOL", "VERSIONING", "STATUS",
}

// renderTable writes the projects to w and the note of a next page to errOut.
func renderTable(w, errOut io.Writer, isTTY bool, page *portal.ProjectPage) error {
	switch {
	case len(page.Items) > 0:
		rows := make([][]output.Cell, 0, len(page.Items))

		for i := range page.Items {
			rows = append(rows, projectRow(&page.Items[i]))
		}

		if err := output.PrintTable(w, isTTY, headers, rows); err != nil {
			return err
		}
	case page.NextCursor != nil:
		if _, err := fmt.Fprintln(w, output.DimStyle.Render("No projects on this page")); err != nil {
			return err
		}
	default:
		_, err := fmt.Fprintln(w, output.DimStyle.Render("No projects found"))

		return err
	}

	if page.NextCursor != nil {
		_, _ = fmt.Fprintln(errOut, output.DimStyle.Render(
			"More projects exist. Narrow the list: --type or --search; or read the next page: "+
				"--cursor with the nextCursor of -o json"))
	}

	return nil
}

func projectRow(p *portal.Project) []output.Cell {
	return []output.Cell{
		output.Hyperlink(p.Name, ptr.Deref(p.PortalURL, "")),
		output.Text(discovery.OptCell(p.Type)),
		output.Text(discovery.OptCell(p.Language)),
		output.Text(discovery.OptCell(p.BuildTool)),
		output.Text(discovery.OptCell(p.DefaultBranch)),
		output.Text(discovery.OptCell(p.CITool)),
		output.Text(discovery.OptCell(p.VersioningType)),
		output.StatusColor(discovery.OptCell(p.Status)),
	}
}

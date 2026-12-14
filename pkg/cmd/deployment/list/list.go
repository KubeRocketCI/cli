// Package list implements the "krci deployment list" command.
package list

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/KubeRocketCI/cli/internal/cmdutil"
	"github.com/KubeRocketCI/cli/internal/iostreams"
	"github.com/KubeRocketCI/cli/internal/output"
	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/internal/ptr"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/paging"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/render"
)

const maxInlineProjects = 3

// ListOptions holds all inputs for the deployment list command.
type ListOptions struct {
	IO           *iostreams.IOStreams
	Services     func() (*portal.Services, error)
	Page         portal.PageQuery
	OutputFormat string
}

var noun = paging.Noun{One: "deployment", Many: "deployments"}

// NewCmdList returns the "deployment list" cobra.Command.
// runF is the business logic function; pass nil to use the default listRun.
func NewCmdList(f *cmdutil.Factory, runF func(*ListOptions) error) *cobra.Command {
	opts := &ListOptions{
		IO:       f.IOStreams,
		Services: f.Services,
	}

	var page *paging.Flags

	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List deployments, one page",
		Aliases: []string{"ls"},
		Long: `List the deployments of a namespace with one call of the KubeRocketCI API:
their projects, their environments in promotion order, and their status.

A page holds at most --limit deployments, 1 to 100 (default 50). Scripts page
with the nextCursor of the JSON answer and --cursor.`,
		Example: `  # List deployments
  krci deployment list

  # Deployments of another namespace
  krci deployment list -n team-b

  # JSON for scripts and agents
  krci deployment list -o json

  # The next page
  krci deployment list --cursor "$(krci deployment list -o json | jq -r .nextCursor)"`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			var err error
			if opts.Page, err = page.Query(cmd); err != nil {
				return err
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

	page = paging.AddFlags(cmd, noun)
	cmd.Flags().StringVarP(&opts.OutputFormat, "output", "o", "", render.OutputFlagUsage)

	return cmd
}

func listRun(ctx context.Context, opts *ListOptions) error {
	services, err := opts.Services()
	if err != nil {
		return err
	}

	page, err := services.Deployment().List(ctx, opts.Page)
	if err != nil {
		return render.HandleAuthError(err)
	}

	return render.RenderBare(opts.IO, opts.OutputFormat, page, func(w io.Writer, isTTY bool) error {
		return paging.Print(w, opts.IO.ErrOut, noun,
			paging.Page{Shown: len(page.Items), NextCursor: page.NextCursor, Limit: opts.Page.Limit},
			func() error { return renderTable(w, isTTY, page) })
	})
}

func renderTable(w io.Writer, isTTY bool, page *portal.DeploymentPage) error {
	headers := []string{"NAME", "PROJECTS", "ENVIRONMENTS", "STATUS", "AVAILABLE"}
	rows := make([][]output.Cell, 0, len(page.Items))

	for _, d := range page.Items {
		rows = append(rows, []output.Cell{
			output.Hyperlink(d.Name, ptr.Deref(d.PortalURL, "")),
			output.Text(output.OrDash(formatProjects(d.Projects))),
			output.Text(output.OrDash(strings.Join(d.Environments, " → "))),
			output.StatusColor(output.OrDash(ptr.Deref(d.Status, ""))),
			output.AvailableText(d.Available),
		})
	}

	return output.PrintTable(w, isTTY, headers, rows)
}

func formatProjects(projects []string) string {
	if len(projects) <= maxInlineProjects {
		return strings.Join(projects, ", ")
	}

	return strings.Join(projects[:maxInlineProjects], ", ") + fmt.Sprintf(" +%d more", len(projects)-maxInlineProjects)
}

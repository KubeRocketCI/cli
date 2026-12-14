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
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/render"
)

const maxInlineProjects = 3

// maxLimit is the contract maximum of the list call limit.
const maxLimit = 100

// ListOptions holds all inputs for the deployment list command. A nil Limit is
// not sent; the API default applies.
type ListOptions struct {
	IO           *iostreams.IOStreams
	Services     func() (*portal.Services, error)
	Limit        *int
	Cursor       string
	OutputFormat string
}

// NewCmdList returns the "deployment list" cobra.Command.
// runF is the business logic function; pass nil to use the default listRun.
func NewCmdList(f *cmdutil.Factory, runF func(*ListOptions) error) *cobra.Command {
	opts := &ListOptions{
		IO:       f.IOStreams,
		Services: f.Services,
	}

	var limit int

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
			if cmd.Flags().Changed("limit") {
				opts.Limit = &limit
			}

			if err := cmdutil.ValidateNonEmptyFlag("cursor", cmd.Flags().Changed("cursor"), opts.Cursor); err != nil {
				return err
			}

			if err := render.ValidateOutputFormat(opts.OutputFormat, render.FormatJSON, render.FormatTable); err != nil {
				return err
			}

			if runF != nil {
				return runF(opts)
			}

			return listRun(cmd.Context(), opts)
		},
	}

	cmd.Flags().IntVar(&limit, "limit", 0, "Maximum number of deployments, 1 to 100 (default 50)")
	cmd.Flags().StringVar(&opts.Cursor, "cursor", "",
		"For scripts: the nextCursor of the -o json output, to read the next page")
	cmd.Flags().StringVarP(&opts.OutputFormat, "output", "o", "", render.OutputFlagUsage)

	return cmd
}

func listRun(ctx context.Context, opts *ListOptions) error {
	services, err := opts.Services()
	if err != nil {
		return err
	}

	page, err := services.Deployment().List(ctx, portal.DeploymentQuery{Limit: opts.Limit, Cursor: opts.Cursor})
	if err != nil {
		return render.HandleAuthError(err)
	}

	return render.RenderBare(opts.IO, opts.OutputFormat, page, func(w io.Writer, isTTY bool) error {
		return renderTable(w, isTTY, opts, page)
	})
}

func renderTable(w io.Writer, isTTY bool, opts *ListOptions, page *portal.DeploymentPage) error {
	switch {
	case len(page.Items) > 0:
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

		if err := output.PrintTable(w, isTTY, headers, rows); err != nil {
			return err
		}
	case page.NextCursor != nil:
		if _, err := fmt.Fprintln(w, output.DimStyle.Render("No deployments on this page")); err != nil {
			return err
		}
	default:
		_, err := fmt.Fprintln(w, output.DimStyle.Render("No deployments found"))

		return err
	}

	if page.NextCursor != nil {
		_, _ = fmt.Fprintln(opts.IO.ErrOut, output.DimStyle.Render(moreNote(len(page.Items), opts.Limit)))
	}

	return nil
}

// moreNote leaves out the cursor: it is for scripts, in the JSON output.
func moreNote(shown int, limit *int) string {
	next := "Read the next page: --cursor with the nextCursor of -o json"
	if limit == nil || *limit < maxLimit {
		next = fmt.Sprintf("Show up to %d: add --limit %d", maxLimit, maxLimit)
	}

	if shown == 0 {
		return "More deployments exist. " + next
	}

	noun := "deployments"
	if shown == 1 {
		noun = "deployment"
	}

	return fmt.Sprintf("Showing %d %s; more exist. %s", shown, noun, next)
}

func formatProjects(projects []string) string {
	if len(projects) <= maxInlineProjects {
		return strings.Join(projects, ", ")
	}

	return strings.Join(projects[:maxInlineProjects], ", ") + fmt.Sprintf(" +%d more", len(projects)-maxInlineProjects)
}

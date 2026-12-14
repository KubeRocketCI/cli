// Package list implements the "krci env list" command.
package list

import (
	"context"
	"fmt"
	"io"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/KubeRocketCI/cli/internal/cmdutil"
	"github.com/KubeRocketCI/cli/internal/iostreams"
	"github.com/KubeRocketCI/cli/internal/output"
	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/internal/ptr"
	envinternal "github.com/KubeRocketCI/cli/pkg/cmd/env/internal"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/discovery"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/render"
)

// ListOptions holds all inputs for `krci env list <deployment>`. Limit is nil
// when --limit is not set.
type ListOptions struct {
	IO           *iostreams.IOStreams
	Services     func() (*portal.Services, error)
	Deployment   string
	Limit        *int
	Cursor       string
	OutputFormat string
}

// NewCmdList returns the "env list" cobra.Command.
// runF is the business-logic function; pass nil to use the default listRun.
func NewCmdList(f *cmdutil.Factory, runF func(*ListOptions) error) *cobra.Command {
	opts := &ListOptions{
		IO:       f.IOStreams,
		Services: f.Services,
	}

	var limit int

	cmd := &cobra.Command{
		Use:   "list <deployment>",
		Short: "List the environments of one deployment, in order",
		Long: `List the environments of one deployment in their order, with one call of the
KubeRocketCI API: cluster, target namespace, trigger type, Deploy and Clean
pipelines, quality gates and status. The JSON output is the API answer.
Scripts page with the nextCursor of the JSON answer and --cursor.`,
		Aliases: []string{"ls"},
		Args: cmdutil.ExactArgs(1, "a deployment (e.g. krci env list my-pipeline)",
			"to see available deployments: krci deployment list"),
		Example: `  # The environments of one deployment
  krci env list my-pipeline

  # JSON for scripts and agents
  krci env list my-pipeline -o json | jq -r '.items[] | "\(.name): \(.status)"'

  # The next page
  krci env list my-pipeline --limit 10 --cursor <nextCursor>`,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.Deployment = args[0]

			if cmd.Flags().Changed("limit") {
				opts.Limit = &limit
			}

			if err := render.ValidateJSONOrTable(opts.OutputFormat); err != nil {
				return err
			}

			if err := envinternal.ValidateDeployment(opts.Deployment); err != nil {
				return err
			}

			if err := cmdutil.ValidateNonEmptyFlag("cursor", cmd.Flags().Changed("cursor"), opts.Cursor); err != nil {
				return err
			}

			if runF != nil {
				return runF(opts)
			}

			return listRun(cmd.Context(), opts)
		},
	}

	cmd.Flags().IntVar(&limit, "limit", 0, "Maximum number of environments, 1 to 100 (default 50)")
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

	page, err := services.Environment().List(ctx, opts.Deployment, portal.EnvironmentQuery{
		Limit:  opts.Limit,
		Cursor: opts.Cursor,
	})
	if err != nil {
		return render.HandleAuthError(err)
	}

	return render.RenderBare(opts.IO, opts.OutputFormat, page, func(w io.Writer, isTTY bool) error {
		return renderTable(w, opts.IO.ErrOut, isTTY, page)
	})
}

// renderTable writes the table to w and the notes to errOut.
func renderTable(w, errOut io.Writer, isTTY bool, page *portal.EnvironmentPage) error {
	switch {
	case len(page.Items) > 0:
		if err := printEnvironments(w, isTTY, page.Items); err != nil {
			return err
		}
	case page.NextCursor != nil:
		if _, err := fmt.Fprintln(errOut, "No environments on this page."); err != nil {
			return err
		}
	default:
		_, err := fmt.Fprintln(errOut, "No environments found.")

		return err
	}

	if page.NextCursor != nil {
		_, err := fmt.Fprintln(errOut, output.DimStyle.Render(
			"More environments exist: the nextCursor of -o json reads the next page with --cursor."))

		return err
	}

	return nil
}

func printEnvironments(w io.Writer, isTTY bool, items []portal.Environment) error {
	headers := []string{
		"ENV", "ORDER", "CLUSTER", "NAMESPACE", "TRIGGER", "DEPLOY", "CLEAN", "GATES", "STATUS", "AVAILABLE",
	}
	rows := make([][]output.Cell, 0, len(items))

	for i := range items {
		e := &items[i]
		rows = append(rows, []output.Cell{
			output.Hyperlink(e.Name, ptr.Deref(e.PortalURL, "")),
			output.Text(strconv.Itoa(e.Order)),
			output.Text(discovery.OptCell(e.Cluster)),
			output.Text(discovery.OptCell(e.Namespace)),
			output.Text(discovery.OptCell(e.TriggerType)),
			output.Text(discovery.OptCell(e.DeployPipeline)),
			output.Text(discovery.OptCell(e.CleanPipeline)),
			output.Text(strconv.Itoa(len(e.QualityGates))),
			output.StatusColor(discovery.OptCell(e.Status)),
			output.AvailableText(e.Available),
		})
	}

	if err := output.PrintTable(w, isTTY, headers, rows); err != nil {
		return err
	}

	return discovery.PrintSection(w, isTTY, "Messages", messageLines(items))
}

// messageLines: "  - <env>: <message>" for each environment with a message.
func messageLines(items []portal.Environment) []string {
	var lines []string

	for i := range items {
		if m := items[i].Message; m != nil && *m != "" {
			lines = append(lines, discovery.Bullet(items[i].Name+": "+*m))
		}
	}

	return lines
}

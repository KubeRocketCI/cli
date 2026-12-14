// Package list implements the "krci env list" command.
package list

import (
	"context"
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
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/paging"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/render"
)

// ListOptions holds all inputs for `krci env list <deployment>`.
type ListOptions struct {
	IO           *iostreams.IOStreams
	Services     func() (*portal.Services, error)
	Deployment   string
	Page         portal.PageQuery
	OutputFormat string
}

var noun = paging.Noun{One: "environment", Many: "environments"}

// NewCmdList returns the "env list" cobra.Command.
// runF is the business-logic function; pass nil to use the default listRun.
func NewCmdList(f *cmdutil.Factory, runF func(*ListOptions) error) *cobra.Command {
	opts := &ListOptions{
		IO:       f.IOStreams,
		Services: f.Services,
	}

	var page *paging.Flags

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

			if err := render.ValidateJSONOrTable(opts.OutputFormat); err != nil {
				return err
			}

			if err := envinternal.ValidateDeployment(opts.Deployment); err != nil {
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

func listRun(ctx context.Context, opts *ListOptions) error {
	services, err := opts.Services()
	if err != nil {
		return err
	}

	page, err := services.Environment().List(ctx, opts.Deployment, opts.Page)
	if err != nil {
		if portal.IsUntaggedNotFound(err) {
			return cmdutil.Rewritef(err, "deployment %q not found", opts.Deployment)
		}

		return render.HandleAuthError(err)
	}

	return render.RenderBare(opts.IO, opts.OutputFormat, page, func(w io.Writer, isTTY bool) error {
		return paging.Print(w, opts.IO.ErrOut, noun,
			paging.Page{Shown: len(page.Items), NextCursor: page.NextCursor, Limit: opts.Page.Limit},
			func() error { return printEnvironments(w, isTTY, page.Items) })
	})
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

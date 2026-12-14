// Package get implements the "krci deployment get" command.
package get

import (
	"context"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/KubeRocketCI/cli/internal/cmdutil"
	"github.com/KubeRocketCI/cli/internal/iostreams"
	"github.com/KubeRocketCI/cli/internal/output"
	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/internal/ptr"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/render"
)

// GetOptions holds all inputs for the deployment get command.
type GetOptions struct {
	IO           *iostreams.IOStreams
	Services     func() (*portal.Services, error)
	Name         string
	OutputFormat string
}

// NewCmdGet returns the "deployment get" cobra.Command.
// runF is the business logic function; pass nil to use the default getRun.
func NewCmdGet(f *cmdutil.Factory, runF func(*GetOptions) error) *cobra.Command {
	opts := &GetOptions{
		IO:       f.IOStreams,
		Services: f.Services,
	}

	cmd := &cobra.Command{
		Use:   "get <name>",
		Short: "Get a deployment with its projects and environments",
		Long: `Get a deployment with one call of the KubeRocketCI API: its projects, the
names of its environments in promotion order, and its status. The details of
an environment: krci env get.`,
		Args: cmdutil.ExactArgs(1, "a deployment name", "to see available deployments: krci deployment list"),
		Example: `  # Get a deployment
  krci deployment get my-pipeline

  # Output as JSON
  krci deployment get my-pipeline -o json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := cmdutil.ValidateDNSLabel("<name>", "deployment name", args[0]); err != nil {
				return err
			}

			if err := render.ValidateOutputFormat(opts.OutputFormat, render.FormatJSON, render.FormatTable); err != nil {
				return err
			}

			opts.Name = args[0]

			if runF != nil {
				return runF(opts)
			}

			return getRun(cmd.Context(), opts)
		},
	}

	cmd.Flags().StringVarP(&opts.OutputFormat, "output", "o", "", render.OutputFlagUsage)

	return cmd
}

func getRun(ctx context.Context, opts *GetOptions) error {
	services, err := opts.Services()
	if err != nil {
		return err
	}

	d, err := services.Deployment().Get(ctx, opts.Name)
	if err != nil {
		if portal.IsUntaggedNotFound(err) {
			return cmdutil.Rewritef(err, "deployment %q not found", opts.Name)
		}

		return render.HandleAuthError(err)
	}

	return render.RenderBare(opts.IO, opts.OutputFormat, d, func(w io.Writer, isTTY bool) error {
		return output.PrintDetailLines(w, isTTY, detailLines(d))
	})
}

func detailLines(d *portal.Deployment) []output.DetailLine {
	portalURL := ptr.Deref(d.PortalURL, "")
	status := output.OrDash(ptr.Deref(d.Status, ""))

	lines := []output.DetailLine{
		{Label: "Name", Value: d.Name, Styled: output.Hyperlink(d.Name, portalURL)},
		{Label: "Namespace", Value: d.Namespace},
		{Label: "Projects", Value: output.OrDash(strings.Join(d.Projects, ", "))},
		{Label: "Environments", Value: output.OrDash(strings.Join(d.Environments, " → "))},
	}

	if description := ptr.Deref(d.Description, ""); description != "" {
		lines = append(lines, output.DetailLine{Label: "Description", Value: output.SingleLine(description)})
	}

	lines = append(lines,
		output.DetailLine{Label: "Status", Value: status, Styled: output.StatusColor(status)},
		output.DetailLine{
			Label: "Available", Value: strconv.FormatBool(d.Available), Styled: output.AvailableText(d.Available),
		},
	)

	if message := ptr.Deref(d.Message, ""); message != "" {
		lines = append(lines, output.DetailLine{Label: "Message", Value: output.SingleLine(message)})
	}

	if portalURL != "" {
		lines = append(lines, output.DetailLine{Label: "Portal URL", Value: portalURL})
	}

	return lines
}

// Package get implements the "krci env get" command.
package get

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

// GetOptions holds all inputs for `krci env get <deployment> <env>`.
type GetOptions struct {
	IO           *iostreams.IOStreams
	Services     func() (*portal.Services, error)
	Deployment   string
	Env          string
	OutputFormat string
}

// NewCmdGet returns the "env get" cobra.Command.
// runF is the business-logic function; pass nil to use the default getRun.
func NewCmdGet(f *cmdutil.Factory, runF func(*GetOptions) error) *cobra.Command {
	opts := &GetOptions{
		IO:       f.IOStreams,
		Services: f.Services,
	}

	cmd := &cobra.Command{
		Use:   "get <deployment> <env>",
		Short: "Show one environment: target, pipelines and quality gates",
		Long: `Show one environment with one call of the KubeRocketCI API: cluster, target
namespace, trigger type, Deploy and Clean pipelines, quality gates, status
and the Portal link. The JSON output is the API answer. The deployed state of
its projects is in krci env projects.

` + envinternal.TargetHelp,
		Args: envinternal.TargetArgs("get"),
		Example: `  # Default
  krci env get my-pipeline prod

  # JSON for scripts and agents
  krci env get my-pipeline prod -o json

  # Scripting — the autotests gates of this env
  krci env get my-pipeline prod -o json |
    jq -r '.qualityGates[] | select(.type=="autotests") | "\(.autotestProject)@\(.autotestBranch)"'`,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.Deployment = args[0]
			opts.Env = args[1]

			if err := envinternal.ValidateTarget(opts.OutputFormat, opts.Deployment, opts.Env); err != nil {
				return err
			}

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

	env, err := services.Environment().Get(ctx, opts.Deployment, opts.Env)
	if err != nil {
		if portal.IsUntaggedNotFound(err) {
			return cmdutil.Rewritef(err, "environment %q not found in deployment %q", opts.Env, opts.Deployment)
		}

		return render.HandleAuthError(err)
	}

	return render.RenderBare(opts.IO, opts.OutputFormat, env, func(w io.Writer, isTTY bool) error {
		return renderDetail(w, isTTY, env)
	})
}

func renderDetail(w io.Writer, isTTY bool, e *portal.Environment) error {
	if err := output.PrintAligned(w, isTTY, detailLines(e), "", 0); err != nil {
		return err
	}

	if _, err := fmt.Fprintln(w); err != nil {
		return err
	}

	return renderQualityGates(w, isTTY, e.QualityGates)
}

func detailLines(e *portal.Environment) []output.DetailLine {
	status := discovery.OptCell(e.Status)
	lines := []output.DetailLine{
		{Label: "Environment:", Value: e.Name},
		{Label: "Deployment:", Value: e.Deployment},
		{Label: "Order:", Value: strconv.Itoa(e.Order)},
		{Label: "Status:", Value: status, Styled: output.StatusColor(status)},
	}

	if e.Message != nil && *e.Message != "" {
		lines = append(lines, output.DetailLine{Label: "Message:", Value: output.SingleLine(*e.Message)})
	}

	available := output.AvailableText(e.Available)
	portalURL := ptr.Deref(e.PortalURL, "")

	return append(lines,
		output.DetailLine{Label: "Available:", Value: available.Render(false), Styled: available},
		output.DetailLine{Label: "Cluster:", Value: discovery.OptCell(e.Cluster)},
		output.DetailLine{Label: "Namespace:", Value: discovery.OptCell(e.Namespace)},
		output.DetailLine{Label: "Trigger Type:", Value: discovery.OptCell(e.TriggerType)},
		output.DetailLine{Label: "Deploy Pipeline:", Value: discovery.OptCell(e.DeployPipeline)},
		output.DetailLine{Label: "Clean Pipeline:", Value: discovery.OptCell(e.CleanPipeline)},
		output.DetailLine{
			Label: "Portal:", Value: output.OrDash(portalURL), Styled: output.Hyperlink(portalURL, portalURL),
		},
	)
}

func renderQualityGates(w io.Writer, isTTY bool, gates []portal.EnvironmentQualityGate) error {
	if err := output.PrintHeading(w, isTTY, fmt.Sprintf("Quality Gates (%d)", len(gates))); err != nil {
		return err
	}

	if len(gates) == 0 {
		_, err := fmt.Fprintln(w, "  (none)")
		return err
	}

	for _, g := range gates {
		if _, err := fmt.Fprintln(w, discovery.Bullet(qualityGateLine(g))); err != nil {
			return err
		}
	}

	return nil
}

// qualityGateLine: "<type>: <name>[ (autotests: <project>[, branch: <branch>])]".
func qualityGateLine(g portal.EnvironmentQualityGate) string {
	line := g.Type + ": " + g.Name

	if g.AutotestProject == nil || *g.AutotestProject == "" {
		return line
	}

	line += " (autotests: " + *g.AutotestProject
	if g.AutotestBranch != nil && *g.AutotestBranch != "" {
		line += ", branch: " + *g.AutotestBranch
	}

	return line + ")"
}

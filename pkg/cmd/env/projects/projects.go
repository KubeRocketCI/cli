// Package projects implements the "krci env projects" command.
package projects

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/KubeRocketCI/cli/internal/cmdutil"
	"github.com/KubeRocketCI/cli/internal/iostreams"
	"github.com/KubeRocketCI/cli/internal/output"
	"github.com/KubeRocketCI/cli/internal/portal"
	envinternal "github.com/KubeRocketCI/cli/pkg/cmd/env/internal"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/discovery"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/render"
)

// ProjectsOptions holds all inputs for `krci env projects <deployment> <env>`.
type ProjectsOptions struct {
	IO           *iostreams.IOStreams
	Services     func() (*portal.Services, error)
	Deployment   string
	Env          string
	OutputFormat string
}

// NewCmdProjects returns the "env projects" cobra.Command.
// runF is the business-logic function; pass nil to use the default projectsRun.
func NewCmdProjects(f *cmdutil.Factory, runF func(*ProjectsOptions) error) *cobra.Command {
	opts := &ProjectsOptions{
		IO:       f.IOStreams,
		Services: f.Services,
	}

	cmd := &cobra.Command{
		Use:   "projects <deployment> <env>",
		Short: "Show the deployed state of the projects of one environment",
		Long: `Show the projects that a deployment registers, in one environment, with their
Argo CD state: health, sync, version, image digest, ingress URLs, Argo CD link,
last-deployed timestamp, conditions and the last sync operation.

` + envinternal.TargetHelp,
		Args: envinternal.TargetArgs("projects"),
		Example: `  # Default
  krci env projects my-pipeline prod

  # JSON envelope (full image digest, full ingress URLs)
  krci env projects my-pipeline prod -o json

  # Scripting — list all degraded projects in this env
  krci env projects my-pipeline prod -o json |
    jq -r '.data.projects[] | select(.status=="degraded") | .name'`,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.Deployment = args[0]
			opts.Env = args[1]

			if err := envinternal.ValidateTarget(opts.OutputFormat, opts.Deployment, opts.Env); err != nil {
				return err
			}

			if runF != nil {
				return runF(opts)
			}

			return projectsRun(cmd.Context(), opts)
		},
	}

	cmd.Flags().StringVarP(&opts.OutputFormat, "output", "o", "", render.OutputFlagUsage)

	return cmd
}

func projectsRun(ctx context.Context, opts *ProjectsOptions) error {
	services, err := opts.Services()
	if err != nil {
		return render.HandleError(opts.IO, opts.OutputFormat, err)
	}

	payload, err := services.Env().Projects(ctx, opts.Deployment, opts.Env)
	if err != nil {
		return render.HandleError(opts.IO, opts.OutputFormat, envinternal.MapNotFound(err, opts.Deployment, opts.Env))
	}

	return render.Render(opts.IO, opts.OutputFormat, payload, func(w io.Writer, isTTY bool) error {
		return renderTable(w, isTTY, payload.Projects)
	})
}

func renderTable(w io.Writer, isTTY bool, projects []portal.EnvProject) error {
	if err := renderProjects(w, isTTY, projects); err != nil {
		return err
	}

	return renderConditions(w, isTTY, projects)
}

func renderProjects(w io.Writer, isTTY bool, projects []portal.EnvProject) error {
	if err := output.PrintHeading(w, isTTY, fmt.Sprintf("Projects (%d)", len(projects))); err != nil {
		return err
	}

	if len(projects) == 0 {
		_, err := fmt.Fprintln(w, "  (none)")
		return err
	}

	headers := []string{"PROJECT", "STATUS", "SYNC", "VERSION", "IMAGE_SHA", "INGRESS"}
	rows := make([][]output.Cell, 0, len(projects))

	for _, p := range projects {
		cells := []output.Cell{
			output.Text(p.Name),
			discovery.OptStatusCell(p.Status),
			output.Text(discovery.OptCell(p.Sync)),
			output.Text(discovery.OptCell(p.Version)),
			output.Text(discovery.ShortDigestCell(p.ImageDigest)),
		}
		rows = append(rows, discovery.ExpandIngressRows(cells, discovery.IngressLines(p.IngressURLs))...)
	}

	return output.PrintTable(w, isTTY, headers, rows)
}

func renderConditions(w io.Writer, isTTY bool, projects []portal.EnvProject) error {
	return discovery.PrintSection(w, isTTY, "Conditions", conditionLines(projects))
}

// conditionLines flattens the diagnostics of every project into display rows:
//
//	"  - <project>: <condition type>: <message>"
//	"  - <project>: operation <phase>: <message>"
func conditionLines(projects []portal.EnvProject) []string {
	lines := make([]string, 0, len(projects))

	for _, p := range projects {
		for _, c := range p.Conditions {
			lines = append(lines, discovery.Bullet(fmt.Sprintf("%s: %s: %s", p.Name, c.Type, c.Message)))
		}

		op := p.Operation
		if op == nil || op.Phase == "" || op.Phase == "Succeeded" {
			continue
		}

		line := fmt.Sprintf("%s: operation %s", p.Name, op.Phase)
		if op.Message != nil && *op.Message != "" {
			line += ": " + *op.Message
		}

		lines = append(lines, discovery.Bullet(line))
	}

	return lines
}

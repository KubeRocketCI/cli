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
	"github.com/KubeRocketCI/cli/internal/ptr"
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
		Long: `Show the deployed state of the projects of one environment, read from one call
of the KubeRocketCI API. Each project of the deployment has a row: the deployed
version, the health and sync of its Argo CD application, the version source, the
latest and the stable version, the image digest, ingress URLs, Argo CD link,
deploy time, conditions and the last sync operation. A project that was never
deployed has "deployed": false and no version. The JSON rows are the rows of
the API.

` + envinternal.TargetHelp,
		Args: envinternal.TargetArgs("projects"),
		Example: `  # Default
  krci env projects my-pipeline prod

  # JSON envelope (full image digest, full ingress URLs)
  krci env projects my-pipeline prod -o json

  # Scripting — list all degraded projects in this env
  krci env projects my-pipeline prod -o json |
    jq -r '.data.projects[] | select(.health=="Degraded") | .project'`,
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

	payload, err := services.Environment().Projects(ctx, opts.Deployment, opts.Env)
	if err != nil {
		if portal.IsUntaggedNotFound(err) {
			err = cmdutil.Rewritef(err, "environment %q not found in deployment %q", opts.Env, opts.Deployment)
		}

		return render.HandleError(opts.IO, opts.OutputFormat, err)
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

	headers := []string{"PROJECT", "DEPLOYED_VERSION", "HEALTH", "SYNC", "LATEST", "STABLE"}
	rows := make([][]output.Cell, 0, len(projects))

	for _, p := range projects {
		rows = append(rows, []output.Cell{
			output.Text(p.Project),
			output.Text(discovery.OptCell(p.DeployedVersion)),
			discovery.OptStatusCell(p.Health),
			output.Text(discovery.OptCell(p.Sync)),
			output.Text(discovery.OptCell(p.LatestVersion)),
			output.Text(discovery.OptCell(p.StableVersion)),
		})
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
			lines = append(lines, discovery.Bullet(fmt.Sprintf("%s: %s: %s", p.Project, c.Type, c.Message)))
		}

		op := p.Operation
		if op == nil {
			continue
		}

		phase := ptr.Deref(op.Phase, "")
		if phase == "" || phase == "Succeeded" {
			continue
		}

		line := fmt.Sprintf("%s: operation %s", p.Project, phase)
		if message := ptr.Deref(op.Message, ""); message != "" {
			line += ": " + message
		}

		lines = append(lines, discovery.Bullet(line))
	}

	return lines
}

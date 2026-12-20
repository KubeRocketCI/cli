package rerun

import (
	"context"
	"time"

	"github.com/spf13/cobra"

	"github.com/KubeRocketCI/cli/internal/cmdutil"
	"github.com/KubeRocketCI/cli/internal/iostreams"
	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/pipelinerun"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/render"
)

type RerunOptions struct {
	IO           *iostreams.IOStreams
	Services     func() (*portal.Services, error)
	Now          func() time.Time
	Name         string
	Params       []string
	OutputFormat string
	DryRun       bool

	parsedParams map[string]string
}

func NewCmdRerun(f *cmdutil.Factory, runF func(*RerunOptions) error) *cobra.Command {
	opts := &RerunOptions{
		IO:       f.IOStreams,
		Services: f.Services,
		Now:      f.Now,
	}

	cmd := &cobra.Command{
		Use:   "rerun <name>",
		Short: "Run a pipeline run again",
		Long: `Run a pipeline run again. The Portal creates a new run of the same Pipeline,
Project and Branch (or Deployment and Environment) from the Source run <name>.
Every param keeps the value of the Source run; --param overrides a text param
that the Pipeline declares. A param that the Portal manages for the run type
cannot be overridden: krci pipelinerun start sets any param.

The revision the new run builds depends on the trigger of the Source run:
  GitLab Build and Review runs        the same commit as the Source run
  GitHub runs                         the current head of the Branch
  Build runs the Portal started       the current head of the Branch
  Gerrit and Bitbucket runs           not confirmed

A Review run also starts again with a comment that begins with /recheck on
the pull request; the CLI does not post it.

The Portal refuses a Rerun when a newer run of the Branch or Environment
exists, a build or deploy is in progress, or the Branch is not ready or stale.
When a newer Build run exists, start a new Build run with krci project build.
A Rerun with --dry-run is not refused: it prints the manifest and applies none
of these checks.

The output names the new run; follow it with krci pipelinerun get <new name> --wait.`,
		Args: cmdutil.ExactArgs(1, "a pipeline run name", "to find run names: krci pipelinerun list"),
		Example: `  # Run a pipeline run again with the params of the Source run
  krci pipelinerun rerun build-my-app-main-f9x8y

  # Override a text param of the Pipeline
  krci pipelinerun rerun build-my-app-main-f9x8y --param git-revision=main

  # Render the would-be PipelineRun without creating it
  krci pipelinerun rerun build-my-app-main-f9x8y --dry-run

  # The Source run is in another namespace
  krci pipelinerun rerun build-my-app-main-f9x8y --namespace team-b

  # Output as JSON (for AI agents / scripting)
  krci pipelinerun rerun build-my-app-main-f9x8y -o json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.Name = args[0]

			if err := opts.validate(); err != nil {
				return err
			}

			if runF != nil {
				return runF(opts)
			}

			return rerunRun(cmd.Context(), opts)
		},
	}

	cmd.Flags().StringArrayVar(&opts.Params, "param", nil,
		"Pipeline parameter as key=value (repeatable; split on first '=')")
	cmd.Flags().BoolVar(&opts.DryRun, "dry-run", false, pipelinerun.DryRunFlagUsage)
	cmd.Flags().StringVarP(&opts.OutputFormat, "output", "o", "", pipelinerun.OutputFlagUsage)

	return cmd
}

func (opts *RerunOptions) validate() error {
	if err := cmdutil.ValidateK8sSubdomain("<name>", opts.Name); err != nil {
		return err
	}

	if err := pipelinerun.ValidateOutputAndDryRun(opts.OutputFormat, opts.DryRun); err != nil {
		return err
	}

	params, err := pipelinerun.ParseKeyValueList(opts.Params, pipelinerun.KindParameter)
	if err != nil {
		return err
	}

	opts.parsedParams = params

	return nil
}

// Under -o json an error also reaches stdout as the JSON error envelope.
func rerunRun(ctx context.Context, opts *RerunOptions) error {
	if err := rerun(ctx, opts); err != nil {
		return render.HandleError(opts.IO, opts.OutputFormat, err)
	}

	return nil
}

func rerun(ctx context.Context, opts *RerunOptions) error {
	services, err := opts.Services()
	if err != nil {
		return err
	}

	result, err := services.PipelineRunRerun().Rerun(ctx, portal.RerunInput{
		Name:   opts.Name,
		Params: opts.parsedParams,
		DryRun: opts.DryRun,
	})
	if err != nil {
		return err
	}

	return pipelinerun.PresentRun(opts.IO, opts.OutputFormat, opts.DryRun, opts.Now(), result)
}

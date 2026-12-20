// Package get implements the "krci pipelinerun get" command.
package get

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/KubeRocketCI/cli/internal/cmdutil"
	"github.com/KubeRocketCI/cli/internal/iostreams"
	"github.com/KubeRocketCI/cli/internal/output"
	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/pipelinerun"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/render"
)

const (
	defaultWaitTimeout = time.Hour
	waitPollInterval   = 10 * time.Second
)

// GetOptions holds all inputs for the pipelinerun get command.
type GetOptions struct {
	IO           *iostreams.IOStreams
	Services     func() (*portal.Services, error)
	Now          func() time.Time
	Name         string
	OutputFormat string
	Wait         bool
	Timeout      time.Duration

	pollInterval time.Duration // 0 → waitPollInterval
}

// NewCmdGet returns the "pipelinerun get" cobra.Command.
func NewCmdGet(f *cmdutil.Factory, runF func(*GetOptions) error) *cobra.Command {
	opts := &GetOptions{
		IO:       f.IOStreams,
		Services: f.Services,
		Now:      f.Now,
	}

	cmd := &cobra.Command{
		Use:   "get <name>",
		Short: "Get a pipeline run with its tasks, steps, results and failure cause",
		Long: `Get a pipeline run, live or archived, with one call of the KubeRocketCI API:
its fields, pipeline results (such as VCS_TAG of a build), tasks with their
steps and exit codes, and for a failed run the failure cause: the failed task,
the failed step and the last lines of its log.

A Deploy run shows whether AutoDeploy started it and the Versions it requests.

The statuses Pending, Running and Cancelling mean in progress; the other
statuses are end statuses. --wait reads the run every 10 seconds until an end
status. The full log of a task or a step: krci pipelinerun logs.`,
		Args: cmdutil.ExactArgs(1, "a pipeline run name", "to find run names: krci pipelinerun list"),
		Example: `  # Read a run and its failure cause
  krci pipelinerun get review-my-app-main-a1b2c3

  # Wait until the run ends (exit 1 unless it succeeded)
  krci pipelinerun get build-my-app-main-a1b2c3 --wait

  # The Git tag of a build
  krci pipelinerun get build-my-app-main-a1b2c3 -o json | jq -r '.results[] | select(.name == "VCS_TAG") | .value'

  # JSON for scripts and agents
  krci pipelinerun get review-my-app-main-a1b2c3 -o json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.Name = args[0]

			if err := opts.validate(cmd.Flags().Changed("timeout")); err != nil {
				return err
			}

			if runF != nil {
				return runF(opts)
			}

			return getRun(cmd.Context(), opts)
		},
	}

	cmd.Flags().BoolVar(&opts.Wait, "wait", false, "Wait until the run ends; exit 1 unless it succeeded")
	cmd.Flags().DurationVar(&opts.Timeout, "timeout", defaultWaitTimeout, "Maximum time to wait with --wait")
	cmd.Flags().StringVarP(&opts.OutputFormat, "output", "o", "", render.OutputFlagUsage)

	return cmd
}

func (opts *GetOptions) validate(timeoutSet bool) error {
	if err := cmdutil.ValidateK8sSubdomain("<name>", opts.Name); err != nil {
		return err
	}

	if timeoutSet && !opts.Wait {
		return errors.New("--timeout requires --wait")
	}

	if opts.Timeout <= 0 {
		return errors.New("--timeout must be greater than 0")
	}

	return render.ValidateOutputFormat(opts.OutputFormat, render.FormatJSON, render.FormatTable)
}

func getRun(ctx context.Context, opts *GetOptions) error {
	services, err := opts.Services()
	if err != nil {
		return err
	}

	run, err := fetchRun(ctx, services.PipelineRun(), opts)
	if err != nil {
		return err
	}

	err = render.RenderBare(opts.IO, opts.OutputFormat, run, func(w io.Writer, isTTY bool) error {
		return pipelinerun.RenderRun(w, isTTY, run, opts.Now())
	})
	if err != nil {
		return err
	}

	if opts.Wait {
		return endStatusError(run)
	}

	return nil
}

func fetchRun(
	ctx context.Context, svc *portal.PipelineRunService, opts *GetOptions,
) (*portal.PipelineRunDetail, error) {
	if !opts.Wait {
		run, err := svc.Get(ctx, opts.Name)

		return run, render.HandleAuthError(err)
	}

	if opts.IO.IsStdoutTTY() {
		msg := fmt.Sprintf("waiting for pipeline run %s to end (timeout %s)", opts.Name, opts.Timeout)
		_, _ = fmt.Fprintln(opts.IO.ErrOut, output.DimStyle.Render(output.SingleLine(msg)))
	}

	waitCtx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()

	run, err := svc.Wait(waitCtx, opts.Name, cmp.Or(opts.pollInterval, waitPollInterval))
	if err != nil && errors.Is(waitCtx.Err(), context.DeadlineExceeded) {
		return nil, fmt.Errorf("timed out after %s waiting for pipeline run %q to end", opts.Timeout, opts.Name)
	}

	return run, render.HandleAuthError(err)
}

func endStatusError(run *portal.PipelineRunDetail) error {
	if run.Status == portal.StatusSucceeded {
		return nil
	}

	return fmt.Errorf("pipeline run %q ended with status %s", run.Name, run.Status)
}

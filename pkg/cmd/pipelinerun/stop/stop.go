// Package stop implements the "krci pipelinerun stop" command.
package stop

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
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/render"
)

// StopOptions holds all inputs for `krci pipelinerun stop <name>...`.
type StopOptions struct {
	IO           *iostreams.IOStreams
	Services     func() (*portal.Services, error)
	Names        []string
	OutputFormat string
}

// NewCmdStop returns the "pipelinerun stop" cobra.Command.
// runF is the business-logic function; pass nil to use the default run.
func NewCmdStop(f *cmdutil.Factory, runF func(*StopOptions) error) *cobra.Command {
	opts := &StopOptions{
		IO:       f.IOStreams,
		Services: f.Services,
	}

	cmd := &cobra.Command{
		Use:   "stop <name>...",
		Short: "Stop pipeline runs that are in progress",
		Long: `Stop 1 to 100 pipeline runs with one call of the KubeRocketCI API for each
run, one call at a time in the order of the names, a repeated name once. All
runs are in one namespace: --namespace, else KRCI_NAMESPACE, else namespace in
config.yaml.

The answer has one result for each run: stopping (the stop is sent), skipped
(the run already ended, is already stopping, is archived or does not exist) or
failed (for example, no permission), with a reason, and a summary of the
counts. The command exits 1 when one or more runs failed; stopping and skipped
are a success. A wrong name or namespace gives skipped with reason not_found
and exits 0: a script reads the results. Any other error answer of the call of
a run gives that run failed with reason error, and the next call goes on. A
rejected token, a Portal with no endpoint for the command and a call that got no
answer (connection error, timeout) end the command with that error and print no
results; the runs of the calls before it may be stopping.`,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return nil
			}

			return cmdutil.ExactArgs(1, "at least one pipeline run name",
				"to find run names: krci pipelinerun list")(cmd, args)
		},
		Example: `  # Stop one run
  krci pipelinerun stop build-my-app-main-a1b2c3

  # Stop two runs in another namespace
  krci pipelinerun stop build-my-app-main-a1b2c3 review-my-app-main-d4e5f6 -n team-b

  # JSON for scripts and agents; exit 1 when a stop failed
  krci pipelinerun stop build-my-app-main-a1b2c3 -o json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.Names = args

			if err := opts.validate(); err != nil {
				return err
			}

			if runF != nil {
				return runF(opts)
			}

			return stopRun(cmd.Context(), opts)
		},
	}

	cmd.Flags().StringVarP(&opts.OutputFormat, "output", "o", "", render.OutputFlagUsage)

	return cmd
}

func (opts *StopOptions) validate() error {
	if len(opts.Names) > portal.MaxStopRuns {
		return fmt.Errorf("at most %d pipeline run names, got %d", portal.MaxStopRuns, len(opts.Names))
	}

	for _, name := range opts.Names {
		if err := cmdutil.ValidateK8sSubdomain("<name> "+strconv.Quote(name), name); err != nil {
			return err
		}
	}

	return render.ValidateJSONOrTable(opts.OutputFormat)
}

func stopRun(ctx context.Context, opts *StopOptions) error {
	services, err := opts.Services()
	if err != nil {
		return err
	}

	answer, err := services.PipelineRun().Stop(ctx, opts.Names)
	if err != nil {
		return render.HandleAuthError(err)
	}

	err = render.RenderBare(opts.IO, opts.OutputFormat, answer, func(w io.Writer, isTTY bool) error {
		return renderTable(w, isTTY, answer)
	})
	if err != nil {
		return err
	}

	if failed := answer.Summary.Failed; failed > 0 {
		return fmt.Errorf("%d of %d pipeline runs failed to stop", failed, len(answer.Results))
	}

	return nil
}

var headers = []string{"NAME", "NAMESPACE", "RESULT", "REASON"}

func renderTable(w io.Writer, isTTY bool, answer *portal.PipelineRunStop) error {
	rows := make([][]output.Cell, 0, len(answer.Results))

	for _, r := range answer.Results {
		rows = append(rows, []output.Cell{
			output.Text(r.Name),
			output.Text(r.Namespace),
			resultCell(r.Result),
			output.Text(output.OrDash(r.Reason)),
		})
	}

	return output.PrintTable(w, isTTY, headers, rows)
}

func resultCell(result string) output.Cell {
	switch result {
	case portal.StopResultStopping:
		return output.Green(result)
	case portal.StopResultFailed:
		return output.Red(result)
	default:
		return output.Text(result)
	}
}

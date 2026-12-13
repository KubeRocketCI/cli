// Package pipelinerun holds helpers shared by the `krci pipelinerun` verbs and
// `krci project build`: validation, key=value parsing, row, read and dry-run
// rendering, and the status color.
package pipelinerun

import (
	"fmt"
	"io"
	"time"

	"github.com/KubeRocketCI/cli/internal/iostreams"
	"github.com/KubeRocketCI/cli/internal/output"
	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/render"
)

// renderDryRun emits YAML by default for direct use with `kubectl apply -f -`,
// or a schemaVersion-wrapped JSON envelope under -o json. format must already
// be restricted to "", "json", or "yaml" (see ValidateOutputAndDryRun).
func renderDryRun(out io.Writer, format string, manifest map[string]any) error {
	if len(manifest) == 0 {
		return fmt.Errorf("portal returned empty dry-run manifest")
	}

	if format == render.FormatJSON {
		return render.PrintEnvelope(out, manifest)
	}

	return output.PrintYAML(out, manifest)
}

// PresentRun writes the answer of `project build` and `pipelinerun start`.
// dryRun is the request; an answer of the other kind is an error.
func PresentRun(
	ios *iostreams.IOStreams, format string, dryRun bool, now time.Time, result *portal.RunResult,
) error {
	switch {
	case dryRun && result.PipelineRun != nil:
		return fmt.Errorf("portal created PipelineRun %s for a --dry-run request", result.PipelineRun.Name)
	case dryRun:
		return renderDryRun(ios.Out, format, result.DryRunManifest)
	case result.PipelineRun == nil:
		return fmt.Errorf("portal answered a request without --dry-run with a dry-run manifest")
	}

	run := result.PipelineRun

	err := render.Render(ios, format, run, func(w io.Writer, isTTY bool) error {
		return output.PrintTable(w, isTTY, RunHeaders, [][]output.Cell{RunRow(run, now)})
	})
	if err != nil || render.ResolveFormat(format) == render.FormatJSON {
		return err
	}

	msg := "follow the run: krci pipelinerun get " + output.SingleLine(run.Name) + " --wait"
	_, _ = fmt.Fprintln(ios.ErrOut, output.DimStyle.Render(msg))

	return nil
}

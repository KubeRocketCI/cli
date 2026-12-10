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

// renderRow renders the `pipelinerun start` row (NAME/STATUS/PROJECT/PR/
// AUTHOR/TYPE/STARTED/DURATION):
// -o json emits the schemaVersion envelope, -o table (default) colours
// STATUS via StatusColor.
func renderRow(ios *iostreams.IOStreams, format string, result *portal.StartResult) error {
	return render.Render(ios, format, result, func(w io.Writer, isTTY bool) error {
		row := []output.Cell{
			output.Text(output.OrDash(result.Name)),
			StatusColor(output.OrDash(result.Status)),
			output.Text(output.OrDash(result.Project)),
			output.Text(output.OrDash(result.PR)),
			output.Text(output.OrDash(result.Author)),
			output.Text(output.OrDash(result.Type)),
			output.Text(output.OrDash(result.Started)),
			output.Text(output.OrDash(result.Duration)),
		}

		return output.PrintTable(w, isTTY, Headers, [][]output.Cell{row})
	})
}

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

// PresentResult writes a start result: the dry-run manifest, the JSON
// envelope, or the table row followed by a stderr hint that follows the run.
func PresentResult(ios *iostreams.IOStreams, format string, dryRun bool, result *portal.StartResult) error {
	if dryRun {
		return renderDryRun(ios.Out, format, result.DryRunManifest)
	}

	if render.ResolveFormat(format) == render.FormatJSON {
		return render.PrintEnvelope(ios.Out, result)
	}

	if err := renderRow(ios, format, result); err != nil {
		return err
	}

	if result.Name != "" {
		msg := "follow the run: krci pipelinerun get " + output.SingleLine(result.Name) + " --wait"
		_, _ = fmt.Fprintln(ios.ErrOut, output.DimStyle.Render(msg))
	}

	return nil
}

// PresentBuild: dryRun is the request; an answer of the other kind is an error.
func PresentBuild(
	ios *iostreams.IOStreams, format string, dryRun bool, now time.Time, result *portal.BuildResult,
) error {
	switch {
	case dryRun && result.PipelineRun != nil:
		return fmt.Errorf("portal created PipelineRun %s for a --dry-run request", result.PipelineRun.Name)
	case dryRun:
		return renderDryRun(ios.Out, format, result.DryRunManifest)
	case result.PipelineRun == nil:
		return fmt.Errorf("portal answered a build request with a dry-run manifest")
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

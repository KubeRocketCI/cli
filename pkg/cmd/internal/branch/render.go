// Package branch holds the table row and the output of one Branch.
package branch

import (
	"io"

	"github.com/KubeRocketCI/cli/internal/iostreams"
	"github.com/KubeRocketCI/cli/internal/output"
	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/internal/ptr"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/pipelinerun"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/render"
)

var Headers = []string{"NAME", "DEFAULT", "RELEASE", "STATUS", "READY", "STALE"}

// Row is one Branch as a table row. READY is the available field of the API.
func Row(b *portal.Branch) []output.Cell {
	return []output.Cell{
		output.Text(b.Name), yesNoCell(b.Default), yesNoCell(b.Release), statusCell(b.Status),
		output.AvailableText(b.Available), staleCell(b.Stale),
	}
}

// FoundHeaders: every row of the Branch find has the same Git branch name, so
// there is no name column.
var FoundHeaders = []string{"PROJECT", "READY", "STALE", "BUILD RUN", "STATUS", "COMMIT", "GIT TAG"}

const shortCommitLen = 7

func FoundRow(b *portal.FoundBranch) []output.Cell {
	run := b.LastBuildRun
	cells := []output.Cell{
		output.Text(b.Project), output.AvailableText(b.Available), staleCell(b.Stale),
	}

	if run == nil {
		return append(cells, output.Texts(output.EmptyCell, output.EmptyCell, output.EmptyCell, output.EmptyCell)...)
	}

	return append(cells,
		output.Hyperlink(run.Name, ptr.Deref(run.PortalURL, "")),
		pipelinerun.StatusColor(run.Status),
		output.Text(output.OrDash(shortCommit(ptr.Deref(run.CommitSHA, "")))),
		textCell(run.GitTag),
	)
}

func shortCommit(sha string) string {
	runes := []rune(sha)
	if len(runes) > shortCommitLen {
		runes = runes[:shortCommitLen]
	}

	return string(runes)
}

func PresentBranch(ios *iostreams.IOStreams, format string, b *portal.Branch) error {
	return render.RenderBare(ios, format, b, func(w io.Writer, isTTY bool) error {
		return renderDetail(w, isTTY, b)
	})
}

func renderDetail(w io.Writer, isTTY bool, b *portal.Branch) error {
	portalURL := ptr.Deref(b.PortalURL, "")

	return output.PrintDetailLines(w, isTTY, []output.DetailLine{
		detailLine("Name", output.Text(b.Name)),
		detailLine("Project", output.Text(b.Project)),
		detailLine("Default", yesNoCell(b.Default)),
		detailLine("Release", yesNoCell(b.Release)),
		detailLine("Status", statusCell(b.Status)),
		detailLine("Message", textCell(b.Message)),
		detailLine("Ready", output.AvailableText(b.Available)),
		detailLine("Stale", staleCell(b.Stale)),
		detailLine("Version", textCell(b.Version)),
		detailLine("Last successful build", textCell(b.LastSuccessfulBuild)),
		detailLine("Build pipeline", textCell(b.BuildPipeline)),
		detailLine("Review pipeline", textCell(b.ReviewPipeline)),
		detailLine("Security pipeline", textCell(b.SecurityPipeline)),
		detailLine("Portal URL", output.Hyperlink(output.OrDash(portalURL), portalURL)),
	})
}

func detailLine(label string, c output.Cell) output.DetailLine {
	return output.DetailLine{Label: label, Value: c.Render(false), Styled: c}
}

func yesNoCell(v bool) output.Cell {
	if v {
		return output.Text("Yes")
	}

	return output.Text("No")
}

func staleCell(v *bool) output.Cell {
	switch {
	case v == nil:
		return output.Text(output.EmptyCell)
	case *v:
		return output.Yellow("Yes")
	default:
		return output.Text("No")
	}
}

func statusCell(s *string) output.Cell {
	return output.StatusColor(output.OrDash(ptr.Deref(s, "")))
}

func textCell(s *string) output.Cell {
	return output.Text(output.OrDash(ptr.Deref(s, "")))
}

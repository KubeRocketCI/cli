package pipelinerun

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/KubeRocketCI/cli/internal/output"
	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/internal/ptr"
)

var RunHeaders = []string{"NAME", "STATUS", "PROJECT", "CHANGE", "AUTHOR", "TYPE", "STARTED", "DURATION"}

const typeDeploy = "deploy"

// NAME has no width limit: it is the argument of the next command.
const (
	colWidthProject = 14
	colWidthAuthor  = 14
)

func StatusColor(status string) output.Cell {
	switch {
	case status == portal.StatusSucceeded:
		return output.Green(status)
	case status == portal.StatusFailed, status == portal.StatusTimeout, status == portal.StatusCancelled:
		return output.Red(status)
	case portal.InProgress(status):
		return output.Blue(status)
	default:
		return output.Text(status)
	}
}

func RunRow(run *portal.PipelineRun, now time.Time) []output.Cell {
	return []output.Cell{
		output.Hyperlink(run.Name, ptr.Deref(run.PortalURL, "")),
		StatusColor(run.Status),
		output.Text(output.OrDash(output.Truncate(ptr.Deref(run.Project, ""), colWidthProject))),
		output.Hyperlink(output.OrDash(ptr.Deref(run.ChangeNumber, "")), ptr.Deref(run.ChangeURL, "")),
		output.Text(output.OrDash(output.Truncate(ptr.Deref(run.Author, ""), colWidthAuthor))),
		output.Text(output.OrDash(ptr.Deref(run.Type, ""))),
		output.Text(output.OrDash(output.FormatRelativeTime(ptr.Deref(run.StartTime, "")))),
		output.Text(output.OrDash(Duration(run, now))),
	}
}

func Duration(run *portal.PipelineRun, now time.Time) string {
	return span(run.StartTime, run.CompletionTime, run.Status, now)
}

func span(start, completion *string, status string, now time.Time) string {
	from, err := time.Parse(time.RFC3339, ptr.Deref(start, ""))
	if err != nil {
		return ""
	}

	to := now

	if completion != nil {
		if to, err = time.Parse(time.RFC3339, *completion); err != nil {
			return ""
		}
	} else if !portal.InProgress(status) {
		return ""
	}

	d := to.Sub(from)
	if d < 0 {
		return ""
	}

	return formatDuration(d)
}

func formatDuration(d time.Duration) string {
	d = d.Round(time.Second)

	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	s := int(d.Seconds()) % 60

	switch {
	case h > 0:
		return fmt.Sprintf("%dh %dm %ds", h, m, s)
	case m > 0:
		return fmt.Sprintf("%dm %ds", m, s)
	default:
		return fmt.Sprintf("%ds", s)
	}
}

func RenderRun(w io.Writer, isTTY bool, run *portal.PipelineRunDetail, now time.Time) error {
	if err := output.PrintDetailLines(w, isTTY, runLines(run, now)); err != nil {
		return err
	}

	if run.Versions != nil {
		if err := renderVersions(w, isTTY, run.Versions); err != nil {
			return err
		}
	}

	if len(run.Tasks) > 0 {
		if err := renderTasks(w, isTTY, run.Tasks, now); err != nil {
			return err
		}
	}

	if run.FailureCause != nil {
		return renderFailureCause(w, isTTY, run.Name, run.FailureCause)
	}

	return nil
}

func runLines(run *portal.PipelineRunDetail, now time.Time) []output.DetailLine {
	lines := []output.DetailLine{
		{Label: "Name", Value: run.Name, Styled: output.Hyperlink(run.Name, ptr.Deref(run.PortalURL, ""))},
		{Label: "Status", Value: run.Status, Styled: StatusColor(run.Status)},
	}

	optional := []struct {
		label string
		value *string
		link  *string
	}{
		{"Message", run.Message, nil},
		{"Pipeline", run.Pipeline, nil},
		{"Project", run.Project, nil},
		{"Branch", run.Branch, nil},
		{"Source branch", run.SourceBranch, nil},
		{"Change", run.ChangeNumber, run.ChangeURL},
		{"Author", run.Author, nil},
		{"Type", run.Type, nil},
		{"Rerun of", run.RerunOf, nil},
		{"Deployment", run.Deployment, nil},
		{"Environment", run.Environment, nil},
		{"AutoDeploy", autoDeploy(&run.PipelineRun), nil},
		{"Commit", run.CommitSHA, nil},
		{"Git tag", run.GitTag, nil},
		{"Started", run.StartTime, nil},
	}

	for _, f := range optional {
		if ptr.Deref(f.value, "") == "" {
			continue
		}

		line := output.DetailLine{Label: f.label, Value: *f.value}
		if f.link != nil {
			line.Styled = output.Hyperlink(*f.value, *f.link)
		}

		lines = append(lines, line)
	}

	if d := Duration(&run.PipelineRun, now); d != "" {
		lines = append(lines, output.DetailLine{Label: "Duration", Value: d})
	}

	for _, r := range run.Results {
		lines = append(lines, output.DetailLine{Label: "Result", Value: r.Name + "=" + r.Value})
	}

	return lines
}

// autoDeploy is nil for a run that is not a Deploy run.
func autoDeploy(run *portal.PipelineRun) *string {
	if ptr.Deref(run.Type, "") != typeDeploy {
		return nil
	}

	return new(yesNo(run.AutoDeploy))
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}

	return "no"
}

func renderVersions(w io.Writer, isTTY bool, versions []portal.PipelineRunVersion) error {
	if _, err := fmt.Fprintln(w); err != nil {
		return err
	}

	if err := output.PrintHeading(w, isTTY, "Versions"); err != nil {
		return err
	}

	if len(versions) == 0 {
		_, err := fmt.Fprintln(w, "  (none)")
		return err
	}

	rows := make([][]output.Cell, 0, len(versions))

	for _, v := range versions {
		rows = append(rows, []output.Cell{
			output.Text(output.OrDash(v.Project)),
			output.Text(output.OrDash(v.Version)),
			output.Text(customValues(v.CustomValues)),
		})
	}

	return output.PrintTable(w, isTTY, []string{"PROJECT", "VERSION", "CUSTOM VALUES"}, rows)
}

func customValues(b *bool) string {
	if b == nil {
		return output.EmptyCell
	}

	return yesNo(*b)
}

func renderTasks(w io.Writer, isTTY bool, tasks []portal.PipelineRunTask, now time.Time) error {
	if _, err := fmt.Fprintln(w); err != nil {
		return err
	}

	if err := output.PrintHeading(w, isTTY, "Tasks"); err != nil {
		return err
	}

	lines := make([]output.DetailLine, 0, len(tasks))

	for _, t := range tasks {
		value := strings.Join(nonEmpty(t.Status,
			span(t.StartTime, t.CompletionTime, t.Status, now), retries(t.Retries)), "  ")
		lines = append(lines, output.DetailLine{
			Label:  t.Name,
			Value:  value,
			Styled: output.Concat(StatusColor(t.Status), output.Text(strings.TrimPrefix(value, t.Status))),
		})

		if t.Status == portal.StatusSucceeded {
			continue
		}

		if message := output.SingleLine(ptr.Deref(t.Message, "")); message != "" {
			lines = append(lines, output.DetailLine{Value: message})
		}

		for _, s := range t.Steps {
			lines = append(lines, output.DetailLine{
				Label:  "  " + s.Name,
				Value:  strings.Join(nonEmpty(s.Status, exitCode(s.ExitCode)), "  "),
				Styled: output.Concat(StatusColor(s.Status), output.Text(prefixed("  ", exitCode(s.ExitCode)))),
			})
		}
	}

	return output.PrintAligned(w, isTTY, lines, "  ", 0)
}

func renderFailureCause(w io.Writer, isTTY bool, runName string, cause *portal.FailureCause) error {
	if _, err := fmt.Fprintln(w); err != nil {
		return err
	}

	if err := output.PrintHeading(w, isTTY, "Failure cause"); err != nil {
		return err
	}

	lines := []output.DetailLine{{Label: "Task", Value: cause.Task}}
	if step := ptr.Deref(cause.Step, ""); step != "" {
		lines = append(lines, output.DetailLine{Label: "Step", Value: step})
	}

	if err := output.PrintAligned(w, isTTY, lines, "  ", 0); err != nil {
		return err
	}

	if cause.Excerpt == nil {
		hint := output.SingleLine(
			"No log excerpt yet. Read the log: " + LogsCommand(runName, cause.Task, ptr.Deref(cause.Step, "")))
		if isTTY {
			hint = output.DimStyle.Render(hint)
		}

		_, err := fmt.Fprintln(w, hint)

		return err
	}

	if _, err := fmt.Fprintln(w); err != nil {
		return err
	}

	_, err := fmt.Fprintln(w, *cause.Excerpt)

	return err
}

func LogsCommand(run, task, step string) string {
	cmd := "krci pipelinerun logs " + run + " --task " + task
	if step != "" {
		cmd += " --step " + step
	}

	return cmd
}

func retries(n int) string {
	switch n {
	case 0:
		return ""
	case 1:
		return "1 retry"
	default:
		return strconv.Itoa(n) + " retries"
	}
}

func exitCode(code *int) string {
	if code == nil {
		return ""
	}

	return "exit code " + strconv.Itoa(*code)
}

func prefixed(prefix, s string) string {
	if s == "" {
		return ""
	}

	return prefix + s
}

func nonEmpty(ss ...string) []string {
	out := make([]string, 0, len(ss))

	for _, s := range ss {
		if s != "" {
			out = append(out, s)
		}
	}

	return out
}

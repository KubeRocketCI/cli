// Package list implements the "krci pipelinerun list" command.
package list

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/KubeRocketCI/cli/internal/cmdutil"
	"github.com/KubeRocketCI/cli/internal/iostreams"
	"github.com/KubeRocketCI/cli/internal/output"
	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/pipelinerun"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/render"
)

type ListOptions struct {
	IO           *iostreams.IOStreams
	Services     func() (*portal.Services, error)
	Now          func() time.Time
	Project      string
	PRNumber     int
	Author       string
	Branch       string
	SourceBranch string
	Type         string
	Status       string
	Deployment   string
	Env          string
	Limit        int
	Cursor       string
	OutputFormat string
}

// NewCmdList returns the "pipelinerun list" cobra.Command.
// runF is the business logic function; pass nil to use the default listRun.
func NewCmdList(f *cmdutil.Factory, runF func(*ListOptions) error) *cobra.Command {
	opts := &ListOptions{
		IO:       f.IOStreams,
		Services: f.Services,
		Now:      f.Now,
	}

	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List pipeline runs, live and archived, newest first",
		Aliases: []string{"ls"},
		Long: `List pipeline runs, live and archived, newest first, with one call of the
KubeRocketCI API. The table shows the 10 newest runs by default (--limit, at
most 50) and says when more exist. Scripts page with the nextCursor of the
JSON answer and --cursor.

With --project, --pr and --type review, the first run is the Review run of the
current revision of the change; its commitSha is the head commit it ran on.
--branch of a review run is the target branch of the change; --source-branch
selects the runs of the changes that come from a branch, and its name is not
checked. A project, --branch, --deployment or --env that does not exist is an
error. An empty list has two causes: the run does not exist yet, or a filter
value is wrong. A page can hold fewer runs than --limit, or none, and still
have a next page.

Deploy and clean runs carry no project: --project with --type deploy or --type
clean is an error. An empty first page with --deployment makes a second call,
which checks the deployment or the environment.`,
		Example: `  # Last 10 pipeline runs
  krci pipelinerun list

  # Review runs of a change; the first one is for the current revision
  krci pipelinerun list --project my-app --pr 42 --type review

  # Review runs of the changes that come from a feature branch
  krci pipelinerun list --project my-app --source-branch feature-x --type review

  # Build runs of a branch
  krci pipelinerun list --project my-app --branch main --type build

  # Deploy runs of one environment: deployment demo, env dev
  krci pipelinerun list --deployment demo --env dev --type deploy

  # The 50 newest runs
  krci pipelinerun list --project my-app --limit 50

  # JSON for scripts and agents
  krci pipelinerun list --project my-app --pr 42 -o json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := opts.validate(cmd.Flags().Changed); err != nil {
				return err
			}

			if runF != nil {
				return runF(opts)
			}

			return listRun(cmd.Context(), opts)
		},
	}

	cmd.Flags().StringVar(&opts.Project, flagProject, "",
		"Filter by project name (deploy runs: use --deployment and --env)")
	cmd.Flags().IntVar(&opts.PRNumber, "pr", 0,
		"Filter by the change number: pull request or merge request (needs --project)")
	cmd.Flags().StringVar(&opts.Author, "author", "", "Filter by the Git author of the change")
	cmd.Flags().StringVar(&opts.Branch, "branch", "",
		"Filter by Git branch (needs --project); for a review run, the target branch: "+
			"--source-branch takes the branch of the change")
	cmd.Flags().StringVar(&opts.SourceBranch, "source-branch", "",
		"Filter by the Git branch that a change comes from (needs --project)")
	cmd.Flags().StringVar(&opts.Type, "type", "", "Filter by pipeline type (review, build, deploy, clean, ...)")
	cmd.Flags().StringVar(&opts.Status, "status", "",
		"Filter by status, any case ("+strings.Join(portal.PipelineRunStatuses(), ", ")+")")
	cmd.Flags().StringVar(&opts.Deployment, "deployment", "", "Filter runs of a deployment (deploy and clean runs)")
	cmd.Flags().StringVar(&opts.Env, "env", "", "Filter runs of one environment of --deployment")
	cmd.Flags().IntVar(&opts.Limit, "limit", 0, "Maximum number of runs, 1 to 50 (default 10)")
	cmd.Flags().StringVar(&opts.Cursor, "cursor", "",
		"For scripts: the nextCursor of the -o json output, to read the next page with the same filters")
	cmd.Flags().StringVarP(&opts.OutputFormat, "output", "o", "", render.OutputFlagUsage)

	return cmd
}

// validate also sets Status to the contract spelling.
func (opts *ListOptions) validate(changed func(string) bool) error {
	if changed("status") {
		status, err := portal.PipelineRunStatus("--status", opts.Status)
		if err != nil {
			return err
		}

		opts.Status = status
	}

	if changed("pr") && opts.PRNumber <= 0 {
		return errors.New("--pr must be a positive number")
	}

	if changed("limit") && (opts.Limit < 1 || opts.Limit > maxLimit) {
		return fmt.Errorf("--limit must be 1 to %d", maxLimit)
	}

	for _, f := range []struct{ name, value string }{
		{flagProject, opts.Project},
		{"author", opts.Author},
		{"branch", opts.Branch},
		{"source-branch", opts.SourceBranch},
		{"type", opts.Type},
		{"cursor", opts.Cursor},
	} {
		if err := cmdutil.ValidateNonEmptyFlag(f.name, changed(f.name), f.value); err != nil {
			return err
		}
	}

	for _, needs := range []struct{ flag, required, why string }{
		{"pr", flagProject, "a change number is unique within a project"},
		{"branch", flagProject, "a branch name is unique within a project"},
		{"source-branch", flagProject, "the runs of a source branch are found within one project"},
		{"env", "deployment", "an env is a stage of a deployment"},
	} {
		if changed(needs.flag) && !changed(needs.required) {
			return fmt.Errorf("--%s requires --%s: %s", needs.flag, needs.required, needs.why)
		}
	}

	for _, f := range []struct{ name, noun, value string }{
		{flagProject, "project name", opts.Project},
		{"type", "pipeline type", opts.Type},
		{"deployment", "deployment name", opts.Deployment},
		{"env", "environment name", opts.Env},
	} {
		if changed(f.name) {
			if err := cmdutil.ValidateDNSLabel("--"+f.name, f.noun, f.value); err != nil {
				return err
			}
		}
	}

	if opts.Project != "" && (opts.Type == typeDeploy || opts.Type == typeClean) {
		return fmt.Errorf("--type %s does not work with --%s: %s runs carry no project; use --deployment and --env, "+
			"and find them with: krci project deployments %s", opts.Type, flagProject, opts.Type, opts.Project)
	}

	return render.ValidateOutputFormat(opts.OutputFormat, render.FormatJSON, render.FormatTable)
}

func (opts *ListOptions) query() portal.PipelineRunQuery {
	q := portal.PipelineRunQuery{
		Project:      opts.Project,
		Author:       opts.Author,
		Branch:       opts.Branch,
		SourceBranch: opts.SourceBranch,
		Type:         opts.Type,
		Status:       opts.Status,
		Deployment:   opts.Deployment,
		Environment:  opts.Env,
		Limit:        opts.Limit,
		Cursor:       opts.Cursor,
	}

	if opts.PRNumber > 0 {
		q.ChangeNumber = strconv.Itoa(opts.PRNumber)
	}

	return q
}

func listRun(ctx context.Context, opts *ListOptions) error {
	services, err := opts.Services()
	if err != nil {
		return err
	}

	page, err := services.PipelineRun().List(ctx, opts.query())
	if err != nil {
		return render.HandleAuthError(err)
	}

	if opts.Deployment != "" && opts.Cursor == "" && len(page.Items) == 0 && page.NextCursor == nil {
		if err := checkTarget(ctx, services, opts.Deployment, opts.Env); err != nil {
			return render.HandleAuthError(err)
		}
	}

	return render.RenderBare(opts.IO, opts.OutputFormat, page, func(w io.Writer, isTTY bool) error {
		return renderTable(w, isTTY, opts, page)
	})
}

// checkTarget: the list call answers an unknown deployment or environment with
// an empty page.
func checkTarget(ctx context.Context, services *portal.Services, deployment, env string) error {
	if env == "" {
		_, err := services.Deployment().Get(ctx, deployment)
		if portal.IsUntaggedNotFound(err) {
			return cmdutil.Rewritef(err, "deployment %q not found", deployment)
		}

		return err
	}

	_, err := services.Environment().Get(ctx, deployment, env)
	if portal.IsUntaggedNotFound(err) {
		return cmdutil.Rewritef(err, "environment %q not found in deployment %q", env, deployment)
	}

	return err
}

func renderTable(w io.Writer, isTTY bool, opts *ListOptions, page *portal.PipelineRunPage) error {
	if note := archiveNote(page.Archive); note != "" {
		_, _ = fmt.Fprintln(opts.IO.ErrOut, output.DimStyle.Render(note))
	}

	switch {
	case len(page.Items) > 0:
		now := opts.Now()
		rows := make([][]output.Cell, 0, len(page.Items))

		for i := range page.Items {
			rows = append(rows, pipelinerun.RunRow(&page.Items[i], now))
		}

		if err := output.PrintTable(w, isTTY, pipelinerun.RunHeaders, rows); err != nil {
			return err
		}
	case page.NextCursor != nil:
		if _, err := fmt.Fprintln(w, output.DimStyle.Render("No pipeline runs on this page")); err != nil {
			return err
		}
	default:
		_, err := fmt.Fprintln(w, output.DimStyle.Render(
			"No pipeline runs found: the run does not exist yet, or a filter value is wrong"))

		return err
	}

	if page.NextCursor != nil {
		_, _ = fmt.Fprintln(opts.IO.ErrOut, output.DimStyle.Render(moreRunsNote(len(page.Items), opts.Limit)))
	}

	return nil
}

// maxLimit is the contract maximum of the list call limit.
const maxLimit = 50

const flagProject = "project"

// Pipeline types whose runs carry no project.
const (
	typeDeploy = "deploy"
	typeClean  = "clean"
)

// moreRunsNote leaves out the cursor: it is for scripts, in the JSON output.
func moreRunsNote(shown, limit int) string {
	next := "Narrow the list: --type, --status, --branch or --author"
	if limit < maxLimit {
		next = fmt.Sprintf("Show up to %d: add --limit %d", maxLimit, maxLimit)
	}

	if shown == 0 {
		return "More runs exist. " + next
	}

	runs := "runs"
	if shown == 1 {
		runs = "run"
	}

	return fmt.Sprintf("Showing %d %s, newest first; more exist. %s", shown, runs, next)
}

func archiveNote(archive string) string {
	switch archive {
	case portal.ArchiveReady:
		return ""
	case portal.ArchiveNotConfigured:
		return "note: the run history is not configured; the list holds the live runs only"
	case portal.ArchiveUnreachable:
		return "note: the run history does not answer; the list holds the live runs only"
	default:
		return "note: run history state " + output.SingleLine(archive) + "; the list can hold the live runs only"
	}
}

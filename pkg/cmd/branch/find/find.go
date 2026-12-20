// Package find implements the "krci branch find" command.
package find

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/KubeRocketCI/cli/internal/cmdutil"
	"github.com/KubeRocketCI/cli/internal/iostreams"
	"github.com/KubeRocketCI/cli/internal/output"
	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/branch"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/paging"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/render"
)

type FindOptions struct {
	IO           *iostreams.IOStreams
	Services     func() (*portal.Services, error)
	GitBranch    string
	Page         portal.PageQuery
	OutputFormat string
}

var (
	noun = paging.Noun{One: "branch", Many: "branches"}

	limits = paging.Range{Default: 20, Max: 50}
)

// NewCmdFind returns the "branch find" cobra.Command.
// runF is the business logic function; pass nil to use the default findRun.
func NewCmdFind(f *cmdutil.Factory, runF func(*FindOptions) error) *cobra.Command {
	opts := &FindOptions{
		IO:       f.IOStreams,
		Services: f.Services,
	}

	var page *paging.Flags

	cmd := &cobra.Command{
		Use:   "find <git-branch>",
		Short: "Find the branches of every project that have a Git branch name",
		Long: `Find the branches of every project in the namespace that have the Git branch
name, with the newest build run of each, with one call of the KubeRocketCI API.
<git-branch> is an exact match on the Git branch name, such as feature/login,
not a pattern and not the name of the CodebaseBranch resource. The answer is
sorted by project name. The API answers up to 20 branches by default; --limit
sets 1 to 50. A next page exists when nextCursor of the JSON output is not null:
pass it to --cursor.

Each item is the branch, as "krci branch get" gives it, and lastBuildRun: the
newest build run of the branch, live or from the run history, with the fields
of "krci pipelinerun get" that follow a run: status, commitSha, gitTag and the
failure cause of a failed run. lastBuildRun is null when the branch has no
build run, or the run could not be read.

The table shows the project, READY (true when the status is created and the
branch is not stale), STALE, and the build run: name, status, the first 7
characters of the commit and the Git tag.`,
		Example: `  # The projects that have a feature branch, and where its build stands
  krci branch find feature/login

  # The projects whose last build of main failed
  krci branch find main -o json | jq -r '.items[] | select(.lastBuildRun.status == "Failed") | .project'

  # The next page
  krci branch find main --limit 10 --cursor "$(krci branch find main --limit 10 -o json | jq -r .nextCursor)"`,
		Args: cmdutil.ExactArgs(1, "a Git branch name",
			"to read one branch of a project: krci branch get <project> <branch>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.GitBranch = args[0]

			if err := opts.validate(); err != nil {
				return err
			}

			var err error
			if opts.Page, err = page.Query(cmd); err != nil {
				return err
			}

			if runF != nil {
				return runF(opts)
			}

			return findRun(cmd.Context(), opts)
		},
	}

	page = paging.AddFlagsInRange(cmd, noun, limits)
	cmd.Flags().StringVarP(&opts.OutputFormat, "output", "o", "", render.OutputFlagUsage)

	return cmd
}

// validate leaves the length of the name to the API.
func (opts *FindOptions) validate() error {
	if opts.GitBranch == "" {
		return fmt.Errorf("<git-branch> must not be empty")
	}

	return render.ValidateJSONOrTable(opts.OutputFormat)
}

func findRun(ctx context.Context, opts *FindOptions) error {
	services, err := opts.Services()
	if err != nil {
		return err
	}

	page, err := services.Branch().Find(ctx, opts.GitBranch, opts.Page)
	if err != nil {
		return render.HandleAuthError(err)
	}

	return render.RenderBare(opts.IO, opts.OutputFormat, page, func(w io.Writer, isTTY bool) error {
		if note := archiveNote(page.Archive); note != "" && len(page.Items) > 0 {
			_, _ = fmt.Fprintln(opts.IO.ErrOut, output.DimStyle.Render(note))
		}

		return paging.Print(w, opts.IO.ErrOut, noun,
			paging.Page{Shown: len(page.Items), NextCursor: page.NextCursor, Limit: opts.Page.Limit, Max: limits.Max},
			func() error { return renderTable(w, isTTY, page) })
	})
}

func renderTable(w io.Writer, isTTY bool, page *portal.BranchFindPage) error {
	rows := make([][]output.Cell, 0, len(page.Items))
	for i := range page.Items {
		rows = append(rows, branch.FoundRow(&page.Items[i]))
	}

	return output.PrintTable(w, isTTY, branch.FoundHeaders, rows)
}

// archiveNote: an unready run history can leave out a run that the cluster no
// longer holds.
func archiveNote(archive string) string {
	const effect = "a last build run can be missing or not the newest"

	switch archive {
	case portal.ArchiveReady:
		return ""
	case portal.ArchiveNotConfigured:
		return "note: the run history is not configured; " + effect
	case portal.ArchiveUnreachable:
		return "note: the run history does not answer; " + effect
	default:
		return "note: run history state " + output.SingleLine(archive) + "; " + effect
	}
}

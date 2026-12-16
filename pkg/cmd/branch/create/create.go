// Package create implements the "krci branch create" command.
package create

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/KubeRocketCI/cli/internal/cmdutil"
	"github.com/KubeRocketCI/cli/internal/iostreams"
	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/branch"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/render"
)

const (
	flagFromCommit     = "from-commit"
	flagBuildPipeline  = "build-pipeline"
	flagReviewPipeline = "review-pipeline"
)

type CreateOptions struct {
	IO             *iostreams.IOStreams
	Services       func() (*portal.Services, error)
	Project        string
	Name           string
	FromCommit     string
	BuildPipeline  string
	ReviewPipeline string
	OutputFormat   string

	fromCommitSet, buildPipelineSet, reviewPipelineSet bool
}

// NewCmdCreate returns the "branch create" cobra.Command.
// runF is the business logic function; pass nil to use the default createRun.
func NewCmdCreate(f *cmdutil.Factory, runF func(*CreateOptions) error) *cobra.Command {
	opts := &CreateOptions{
		IO:       f.IOStreams,
		Services: f.Services,
	}

	cmd := &cobra.Command{
		Use:   "create <project> <name>",
		Short: "Create a branch of a project",
		Long: `Create a branch of a project with one call of the KubeRocketCI API. <name> is
the Git branch name of the new branch, such as feature/login. The new branch
is never a release branch: release is false.

The platform creates the Git branch in the Git repository of the project. It
starts from --from-commit: a Git branch name, or a full commit hash of 40
hexadecimal characters; a short hash ends with status failed. The default is
the default branch of the project. A Git branch that the repository already
has is kept as it is. The build, review and security pipelines and the
version that the command does not set come from the default branch.

The command does not wait: the new branch is not ready at once. Run
krci branch get <project> <name> until available is true (READY Yes in the
table); a status failed and its message give the cause of a failure.

A second create of one name fails with branch_exists.`,
		Example: `  # A branch from the default branch
  krci branch create my-app feature/login

  # A branch named release/1.0 from a commit
  krci branch create my-app release/1.0 --from-commit 4f2a9c81e7d03b6a5c19f8e2d7b40a3c6e951d28

  # Then read it until available is true
  krci branch get my-app release/1.0 -o json | jq .available`,
		Args: cmdutil.ExactArgs(2, "a project name and a Git branch name",
			"to list projects: krci project list"),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.Project, opts.Name = args[0], args[1]

			flags := cmd.Flags()
			opts.fromCommitSet = flags.Changed(flagFromCommit)
			opts.buildPipelineSet = flags.Changed(flagBuildPipeline)
			opts.reviewPipelineSet = flags.Changed(flagReviewPipeline)

			if err := opts.validate(); err != nil {
				return err
			}

			if runF != nil {
				return runF(opts)
			}

			return createRun(cmd.Context(), opts)
		},
	}

	cmd.Flags().StringVar(&opts.FromCommit, flagFromCommit, "",
		"Git branch name or full commit hash (40 hexadecimal characters) to start from "+
			"(default: the default branch of the project)")
	cmd.Flags().StringVar(&opts.BuildPipeline, flagBuildPipeline, "",
		"Build pipeline of the branch (default: that of the default branch)")
	cmd.Flags().StringVar(&opts.ReviewPipeline, flagReviewPipeline, "",
		"Review pipeline of the branch (default: that of the default branch)")
	cmd.Flags().StringVarP(&opts.OutputFormat, "output", "o", "", render.OutputFlagUsage)

	return cmd
}

// The API checks the Git branch name rules and the length of <name>.
func (opts *CreateOptions) validate() error {
	if err := cmdutil.ValidateK8sName("<project>", opts.Project); err != nil {
		return err
	}

	if err := cmdutil.ValidatePathSegment("<name>", opts.Name); err != nil {
		return err
	}

	if err := cmdutil.ValidateNonEmptyFlag(flagFromCommit, opts.fromCommitSet, opts.FromCommit); err != nil {
		return err
	}

	for _, p := range []struct {
		set         bool
		name, value string
	}{
		{opts.buildPipelineSet, flagBuildPipeline, opts.BuildPipeline},
		{opts.reviewPipelineSet, flagReviewPipeline, opts.ReviewPipeline},
	} {
		if !p.set {
			continue
		}

		if err := cmdutil.ValidateK8sSubdomain("--"+p.name, p.value); err != nil {
			return err
		}
	}

	return render.ValidateJSONOrTable(opts.OutputFormat)
}

// createRun prints the error envelope under -o json, unlike the other bare
// verbs: scripts read error.reason.
func createRun(ctx context.Context, opts *CreateOptions) error {
	services, err := opts.Services()
	if err != nil {
		return render.HandleError(opts.IO, opts.OutputFormat, err)
	}

	b, err := services.Branch().Create(ctx, opts.Project, portal.BranchCreateInput{
		Name:           opts.Name,
		FromCommit:     opts.FromCommit,
		BuildPipeline:  opts.BuildPipeline,
		ReviewPipeline: opts.ReviewPipeline,
	})
	if err != nil {
		return render.HandleError(opts.IO, opts.OutputFormat, err)
	}

	return branch.PresentBranch(opts.IO, opts.OutputFormat, b)
}

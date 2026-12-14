// Package get implements the "krci branch get" command.
package get

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/KubeRocketCI/cli/internal/cmdutil"
	"github.com/KubeRocketCI/cli/internal/iostreams"
	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/branch"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/render"
)

type GetOptions struct {
	IO           *iostreams.IOStreams
	Services     func() (*portal.Services, error)
	Project      string
	Branch       string
	OutputFormat string
}

// NewCmdGet returns the "branch get" cobra.Command.
// runF is the business logic function; pass nil to use the default getRun.
func NewCmdGet(f *cmdutil.Factory, runF func(*GetOptions) error) *cobra.Command {
	opts := &GetOptions{
		IO:       f.IOStreams,
		Services: f.Services,
	}

	cmd := &cobra.Command{
		Use:   "get <project> <branch>",
		Short: "Get a branch of a project by its Git branch name",
		Long: `Get a branch of a project with one call of the KubeRocketCI API. <branch> is
the Git branch name, such as release/1.0, not the name of the CodebaseBranch
resource.

The answer has the build, review and security pipelines, the version, the
last successful build, the status, the ready flag (available) and the stale
flag. A Git branch name that two branches of the project have is an error.`,
		Example: `  # A release branch
  krci branch get my-app release/1.0

  # The build pipeline of a branch
  krci branch get my-app main -o json | jq -r .buildPipeline`,
		Args: cmdutil.ExactArgs(2, "a project name and a Git branch name",
			"to find branch names: krci branch list <project>"),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.Project, opts.Branch = args[0], args[1]

			if err := opts.validate(); err != nil {
				return err
			}

			if runF != nil {
				return runF(opts)
			}

			return getRun(cmd.Context(), opts)
		},
	}

	cmd.Flags().StringVarP(&opts.OutputFormat, "output", "o", "", render.OutputFlagUsage)

	return cmd
}

func (opts *GetOptions) validate() error {
	if err := cmdutil.ValidateK8sName("<project>", opts.Project); err != nil {
		return err
	}

	switch opts.Branch {
	case "":
		return errors.New("<branch> must not be empty")
	// As a path segment, "." and ".." resolve to another route.
	case ".", "..":
		return fmt.Errorf("<branch> %q is not a Git branch name", opts.Branch)
	}

	return render.ValidateOutputFormat(opts.OutputFormat, render.FormatJSON, render.FormatTable)
}

func getRun(ctx context.Context, opts *GetOptions) error {
	services, err := opts.Services()
	if err != nil {
		return err
	}

	b, err := services.Branch().Get(ctx, opts.Project, opts.Branch)
	if err != nil {
		return render.HandleAuthError(err)
	}

	return render.RenderBare(opts.IO, opts.OutputFormat, b, func(w io.Writer, isTTY bool) error {
		return branch.RenderDetail(w, isTTY, b)
	})
}

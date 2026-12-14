// Package branch implements the "krci branch" command group.
package branch

import (
	"github.com/spf13/cobra"

	"github.com/KubeRocketCI/cli/internal/cmdutil"
	"github.com/KubeRocketCI/cli/pkg/cmd/branch/get"
	"github.com/KubeRocketCI/cli/pkg/cmd/branch/list"
)

func NewCmdBranch(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "branch",
		Short: "Read the branches of a project",
	}

	cmd.AddCommand(
		list.NewCmdList(f, nil),
		get.NewCmdGet(f, nil),
	)

	return cmd
}

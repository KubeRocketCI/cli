// Package branch implements the "krci branch" command group.
package branch

import (
	"github.com/spf13/cobra"

	"github.com/KubeRocketCI/cli/internal/cmdutil"
	"github.com/KubeRocketCI/cli/pkg/cmd/branch/create"
	"github.com/KubeRocketCI/cli/pkg/cmd/branch/find"
	"github.com/KubeRocketCI/cli/pkg/cmd/branch/get"
	"github.com/KubeRocketCI/cli/pkg/cmd/branch/list"
)

func NewCmdBranch(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "branch",
		Short: "Read, find and create branches",
	}

	cmd.AddCommand(
		list.NewCmdList(f, nil),
		get.NewCmdGet(f, nil),
		create.NewCmdCreate(f, nil),
		find.NewCmdFind(f, nil),
	)

	return cmd
}

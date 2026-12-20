// Package env implements the "krci env" command group.
package env

import (
	"github.com/spf13/cobra"

	"github.com/KubeRocketCI/cli/internal/cmdutil"
	"github.com/KubeRocketCI/cli/pkg/cmd/env/deploy"
	"github.com/KubeRocketCI/cli/pkg/cmd/env/events"
	"github.com/KubeRocketCI/cli/pkg/cmd/env/get"
	"github.com/KubeRocketCI/cli/pkg/cmd/env/list"
	"github.com/KubeRocketCI/cli/pkg/cmd/env/pods"
	"github.com/KubeRocketCI/cli/pkg/cmd/env/projects"
)

// NewCmdEnv returns the "env" group cobra.Command with all subcommands attached.
func NewCmdEnv(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "env",
		Aliases: []string{"e"},
		Short:   "Inspect and deploy to KRCI environments (Stages)",
		Long: `Inspect KRCI environments — the Stage resources surfaced as
"environments" in the Portal — without leaving the terminal. Lists the
environments of one deployment in order or shows one environment: target
cluster and namespace, trigger type, Deploy and Clean pipelines, and quality
gates. Shows the deployed state of the projects in an environment: version,
health, sync, and the latest and stable version. For an environment on the
cluster the Portal runs on, lists the pods of its namespace and the Kubernetes
events of that namespace. Starts a Deploy run of an environment with one
Version for each Project.`,
	}

	cmd.AddCommand(
		list.NewCmdList(f, nil),
		get.NewCmdGet(f, nil),
		pods.NewCmdPods(f, nil),
		events.NewCmdEvents(f, nil),
		projects.NewCmdProjects(f, nil),
		deploy.NewCmdDeploy(f, nil),
	)

	return cmd
}

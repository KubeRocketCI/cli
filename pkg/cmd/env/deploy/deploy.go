package deploy

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/KubeRocketCI/cli/internal/cmdutil"
	"github.com/KubeRocketCI/cli/internal/iostreams"
	"github.com/KubeRocketCI/cli/internal/portal"
	envinternal "github.com/KubeRocketCI/cli/pkg/cmd/env/internal"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/pipelinerun"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/render"
)

type DeployOptions struct {
	IO           *iostreams.IOStreams
	Services     func() (*portal.Services, error)
	Now          func() time.Time
	Deployment   string
	Env          string
	Versions     []string
	CustomValues []string
	OutputFormat string
	DryRun       bool

	parsedVersions []portal.DeployVersion
}

func NewCmdDeploy(f *cmdutil.Factory, runF func(*DeployOptions) error) *cobra.Command {
	opts := &DeployOptions{
		IO:       f.IOStreams,
		Services: f.Services,
		Now:      f.Now,
	}

	cmd := &cobra.Command{
		Use:   "deploy <deployment> <env>",
		Short: "Start a Deploy run of an environment with one Version for each Project",
		Long: `Start a Deploy run of one environment, the way the Portal's Deploy page does.
The Portal builds the run from the TriggerTemplate of the environment.

Give one --version <project>=<version> for each Project of the deployment, and
no other. The Portal refuses a request that leaves a Project out or names a
Project that the deployment does not deploy. A Version is a tag of the Version
source of the Project in the environment. To find Versions:
  krci env projects <deployment> <env>      the Version source, the Latest and the
                                            Stable version, the deployed Version
  krci project versions <project> --branch <branch>
                                            the Versions of one Branch

--custom-values <project>=true|false sets whether the Project deploys with the
custom values file. A Project that no flag names keeps its current value: the
customValues of the Project in krci env projects.

The Portal refuses a deploy while a Deploy run or a Clean run of the environment
is in progress. --dry-run is not refused: it prints the manifest, creates no run
and applies none of these checks and no create permission check.

The output names the new run; follow it with krci pipelinerun get <new name> --wait.

` + envinternal.TargetHelp,
		Args: envinternal.TargetArgs("deploy"),
		Example: `  # Deploy one Version of each Project of the deployment
  krci env deploy my-pipeline dev --version my-app=main-20260102-100000 --version my-lib=1.2.3

  # Deploy with the custom values of one Project, without those of another
  krci env deploy my-pipeline dev --version my-app=1.0.0 --version my-lib=1.2.3 \
    --custom-values my-app=true --custom-values my-lib=false

  # Render the would-be PipelineRun without creating it
  krci env deploy my-pipeline dev --version my-app=1.0.0 --version my-lib=1.2.3 --dry-run

  # The deployment is in another namespace
  krci env deploy my-pipeline dev --version my-app=1.0.0 --version my-lib=1.2.3 --namespace team-b

  # Deploy, then wait for the run to end; the JSON results carry the run status
  krci pipelinerun get "$(krci env deploy my-pipeline dev --version my-app=1.0.0 --version my-lib=1.2.3 -o json |
    jq -r .data.name)" --wait -o json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.Deployment = args[0]
			opts.Env = args[1]

			if err := opts.validate(); err != nil {
				return err
			}

			if runF != nil {
				return runF(opts)
			}

			return deployRun(cmd.Context(), opts)
		},
	}

	cmd.Flags().StringArrayVar(&opts.Versions, "version", nil,
		"Version to deploy as <project>=<version> (repeatable, one for each Project of the deployment)")
	cmd.Flags().StringArrayVar(&opts.CustomValues, "custom-values", nil,
		"Deploy a Project with its custom values as <project>=true or <project>=false (repeatable; default: "+
			"the current value of the Project)")
	cmd.Flags().BoolVar(&opts.DryRun, "dry-run", false, pipelinerun.DryRunFlagUsage)
	cmd.Flags().StringVarP(&opts.OutputFormat, "output", "o", "", pipelinerun.OutputFlagUsage)

	return cmd
}

func (opts *DeployOptions) validate() error {
	if err := pipelinerun.ValidateOutputAndDryRun(opts.OutputFormat, opts.DryRun); err != nil {
		return err
	}

	if err := envinternal.ValidateDeployment(opts.Deployment); err != nil {
		return err
	}

	if err := envinternal.ValidateEnv(opts.Env); err != nil {
		return err
	}

	versions, err := parseVersions(opts.Versions)
	if err != nil {
		return err
	}

	if err := applyCustomValues(versions, opts.CustomValues); err != nil {
		return err
	}

	opts.parsedVersions = versions

	return nil
}

// The Version pattern of the deploy request in the contract.
var versionPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)

func parseVersions(values []string) ([]portal.DeployVersion, error) {
	switch {
	case len(values) == 0:
		return nil, errors.New("--version is required: give one --version <project>=<version> " +
			"for each Project of the deployment")
	case len(values) > portal.MaxDeployVersions:
		return nil, fmt.Errorf("at most %d --version flags are allowed, got %d", portal.MaxDeployVersions, len(values))
	}

	versions := make([]portal.DeployVersion, 0, len(values))
	seen := make(map[string]bool, len(values))

	for _, raw := range values {
		project, version, ok := strings.Cut(raw, "=")
		if !ok {
			return nil, fmt.Errorf("--version %q must be <project>=<version>", raw)
		}

		if err := cmdutil.ValidateK8sSubdomain("--version project", project); err != nil {
			return nil, err
		}

		if err := validateVersion(raw, version); err != nil {
			return nil, err
		}

		if seen[project] {
			return nil, fmt.Errorf("--version names the project %s twice", project)
		}

		seen[project] = true

		versions = append(versions, portal.DeployVersion{Project: project, Version: version})
	}

	return versions, nil
}

func validateVersion(raw, version string) error {
	switch {
	case version == "":
		return fmt.Errorf("--version %q: the version must not be empty", raw)
	case !versionPattern.MatchString(version):
		return fmt.Errorf("--version %q: the version %q is not valid: use letters, digits, '_', '.' and '-', "+
			"starting with a letter, digit or '_'", raw, version)
	case len(version) > portal.MaxVersionLength:
		return fmt.Errorf("--version %q: the version must be at most %d characters", raw, portal.MaxVersionLength)
	default:
		return nil
	}
}

func applyCustomValues(versions []portal.DeployVersion, values []string) error {
	byProject := make(map[string]*portal.DeployVersion, len(versions))
	for i := range versions {
		byProject[versions[i].Project] = &versions[i]
	}

	seen := make(map[string]bool, len(values))

	for _, raw := range values {
		project, value, ok := strings.Cut(raw, "=")
		if !ok {
			return fmt.Errorf("--custom-values %q must be <project>=true or <project>=false", raw)
		}

		if err := cmdutil.ValidateK8sSubdomain("--custom-values project", project); err != nil {
			return err
		}

		if value != "true" && value != "false" {
			return fmt.Errorf("--custom-values %q: the value must be true or false", raw)
		}

		if seen[project] {
			return fmt.Errorf("--custom-values names the project %s twice", project)
		}

		seen[project] = true

		item, ok := byProject[project]
		if !ok {
			return fmt.Errorf("--custom-values names the project %s, which has no --version", project)
		}

		enabled := value == "true"
		item.CustomValues = &enabled
	}

	return nil
}

func deployRun(ctx context.Context, opts *DeployOptions) error {
	if err := deploy(ctx, opts); err != nil {
		return render.HandleError(opts.IO, opts.OutputFormat, err)
	}

	return nil
}

func deploy(ctx context.Context, opts *DeployOptions) error {
	services, err := opts.Services()
	if err != nil {
		return err
	}

	result, err := services.EnvDeploy().Deploy(ctx, portal.DeployInput{
		Deployment:  opts.Deployment,
		Environment: opts.Env,
		Versions:    opts.parsedVersions,
		DryRun:      opts.DryRun,
	})
	if err != nil {
		return err
	}

	return pipelinerun.PresentRun(opts.IO, opts.OutputFormat, opts.DryRun, opts.Now(), result)
}

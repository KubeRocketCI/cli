// Package get implements the "krci project get" command.
package get

import (
	"context"
	"errors"
	"io"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/KubeRocketCI/cli/internal/cmdutil"
	"github.com/KubeRocketCI/cli/internal/iostreams"
	"github.com/KubeRocketCI/cli/internal/output"
	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/internal/ptr"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/render"
)

// GetOptions holds all inputs for the project get command.
type GetOptions struct {
	IO           *iostreams.IOStreams
	Services     func() (*portal.Services, error)
	Name         string
	OutputFormat string
}

// NewCmdGet returns the "project get" cobra.Command.
// runF is the business logic function; pass nil to use the default getRun.
func NewCmdGet(f *cmdutil.Factory, runF func(*GetOptions) error) *cobra.Command {
	opts := &GetOptions{
		IO:       f.IOStreams,
		Services: f.Services,
	}

	cmd := &cobra.Command{
		Use:   "get <name>",
		Short: "Get project details",
		Long: `Show one project with one call of the KubeRocketCI API: its build settings,
default branch, CI tool, versioning type, status and Portal link.`,
		Args: cmdutil.ExactArgs(1, "a project name", "to see available projects: krci project list"),
		Example: `  # Get details for a project
  krci project get my-app

  # Output as JSON
  krci project get my-app -o json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.Name = args[0]

			// The name is a path segment of the route; the API checks every other value.
			if opts.Name == "" || opts.Name == "." || opts.Name == ".." {
				return errors.New(`<name> must not be empty, "." or ".."`)
			}

			if err := render.ValidateJSONOrTable(opts.OutputFormat); err != nil {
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

func getRun(ctx context.Context, opts *GetOptions) error {
	services, err := opts.Services()
	if err != nil {
		return err
	}

	project, err := services.Project().Get(ctx, opts.Name)
	if err != nil {
		if portal.IsUntaggedNotFound(err) {
			return cmdutil.Rewritef(err, "project %q not found", opts.Name)
		}

		return render.HandleAuthError(err)
	}

	return render.RenderBare(opts.IO, opts.OutputFormat, project, func(w io.Writer, isTTY bool) error {
		return output.PrintDetailLines(w, isTTY, projectDetailLines(project))
	})
}

func projectDetailLines(p *portal.Project) []output.DetailLine {
	lines := []output.DetailLine{
		{Label: "Name", Value: p.Name, Styled: output.Hyperlink(p.Name, ptr.Deref(p.PortalURL, ""))},
		{Label: "Namespace", Value: p.Namespace},
	}

	for _, f := range []struct {
		label string
		value *string
	}{
		{"Type", p.Type},
		{"Language", p.Language},
		{"Build Tool", p.BuildTool},
		{"Framework", p.Framework},
		{"Git Server", p.GitServer},
		{"Git URL", p.GitURL},
		{"Default Branch", p.DefaultBranch},
		{"CI Tool", p.CITool},
		{"Versioning", p.VersioningType},
	} {
		if v := ptr.Deref(f.value, ""); v != "" {
			lines = append(lines, output.DetailLine{Label: f.label, Value: v})
		}
	}

	status := output.OrDash(ptr.Deref(p.Status, ""))
	lines = append(lines, output.DetailLine{Label: "Status", Value: status, Styled: output.StatusColor(status)})

	if m := ptr.Deref(p.Message, ""); m != "" {
		lines = append(lines, output.DetailLine{Label: "Message", Value: m})
	}

	lines = append(lines, output.DetailLine{
		Label: "Available", Value: strconv.FormatBool(p.Available), Styled: output.AvailableText(p.Available),
	})

	if u := ptr.Deref(p.PortalURL, ""); u != "" {
		lines = append(lines, output.DetailLine{Label: "Portal URL", Value: u})
	}

	return lines
}

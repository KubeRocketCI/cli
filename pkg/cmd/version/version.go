// Package version implements the "krci version" command.
package version

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/KubeRocketCI/cli/internal/auth"
	"github.com/KubeRocketCI/cli/internal/cmdutil"
	"github.com/KubeRocketCI/cli/internal/portal"
	"github.com/KubeRocketCI/cli/pkg/cmd/internal/render"
)

// Payload is the envelope `data` block of `krci version -o json`. Exactly one
// of PortalContractVersion and PortalContractError is null.
type Payload struct {
	Version               string  `json:"version"`
	Commit                string  `json:"commit"`
	Built                 string  `json:"built"`
	ContractVersion       string  `json:"contractVersion"`
	PortalContractVersion *string `json:"portalContractVersion"`
	PortalContractError   *string `json:"portalContractError"`
}

// NewCmdVersion returns the "version" cobra.Command.
// version, commit and date are injected from ldflags by main.
func NewCmdVersion(f *cmdutil.Factory, version, commit, date string) *cobra.Command {
	var outputFormat string

	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print the krci version and the API contract versions",
		Long: `Print the krci version, the API contract version of krci and the API contract
version of the Portal.

The Portal is asked only when a portal URL is configured and a token is
present: the stored session or KRCI_TOKEN. Otherwise, and when the Portal does
not answer, the Portal line says why and the command exits 0.`,
		Example: `  krci version

  # JSON (for scripts and AI agents)
  krci version -o json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := render.ValidateJSONOrTable(outputFormat); err != nil {
				return err
			}

			payload := Payload{
				Version:         version,
				Commit:          commit,
				Built:           date,
				ContractVersion: portal.ContractVersion(),
			}

			portalVersion, err := f.PortalContract(cmd.Context())

			switch {
			case errors.Is(err, context.Canceled):
				return err
			case err != nil:
				reason := reasonOf(err)
				payload.PortalContractError = &reason
			default:
				payload.PortalContractVersion = &portalVersion
			}

			return render.Render(f.IOStreams, outputFormat, payload, func(w io.Writer, _ bool) error {
				return printText(w, payload)
			})
		},
	}

	cmd.Flags().StringVarP(&outputFormat, "output", "o", "", render.OutputFlagUsage)

	return cmd
}

func reasonOf(err error) string {
	switch {
	case errors.Is(err, portal.ErrUnauthorized):
		return "the portal rejected the token"
	case errors.Is(err, auth.ErrTokenExpired):
		return "session expired: run 'krci auth login'"
	default:
		return strings.Join(strings.Fields(err.Error()), " ")
	}
}

func printText(w io.Writer, p Payload) error {
	var portalLine string
	if p.PortalContractVersion != nil {
		portalLine = *p.PortalContractVersion
	} else {
		portalLine = "unknown (" + *p.PortalContractError + ")"
	}

	_, err := fmt.Fprintf(w, "krci version %s (commit: %s, built: %s)\nkrci API contract: %s\nportal API contract: %s\n",
		p.Version, p.Commit, p.Built, p.ContractVersion, portalLine)

	return err
}

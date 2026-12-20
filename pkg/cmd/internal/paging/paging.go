// Package paging holds the --limit and --cursor flags and the page notes of the
// list commands.
package paging

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/KubeRocketCI/cli/internal/cmdutil"
	"github.com/KubeRocketCI/cli/internal/output"
	"github.com/KubeRocketCI/cli/internal/portal"
)

// MaxLimit is the contract maximum of the limit of most list routes.
const MaxLimit = 100

type Range struct {
	Default, Max int
}

var standardRange = Range{Default: 50, Max: MaxLimit}

type Noun struct {
	One, Many string
}

type Flags struct {
	limit  int
	cursor string
}

func AddFlags(cmd *cobra.Command, noun Noun) *Flags {
	return AddFlagsInRange(cmd, noun, standardRange)
}

// AddFlagsInRange: give Page the same Max.
func AddFlagsInRange(cmd *cobra.Command, noun Noun, r Range) *Flags {
	f := &Flags{}

	cmd.Flags().IntVar(&f.limit, "limit", 0,
		fmt.Sprintf("Maximum number of %s, 1 to %d (default %d)", noun.Many, r.Max, r.Default))
	// Not MarkFreeText: a Portal cursor starts with "ey"; a value starting with
	// "-" is a swallowed flag.
	cmd.Flags().StringVar(&f.cursor, "cursor", "",
		"For scripts: the nextCursor of the -o json output, to read the next page with the same filters")

	return f
}

// Query leaves the range of --limit to the API.
func (f *Flags) Query(cmd *cobra.Command) (portal.PageQuery, error) {
	var q portal.PageQuery

	if cmd.Flags().Changed("limit") {
		limit := f.limit
		q.Limit = &limit
	}

	if err := cmdutil.ValidateNonEmptyFlag("cursor", cmd.Flags().Changed("cursor"), f.cursor); err != nil {
		return portal.PageQuery{}, err
	}

	q.Cursor = f.cursor

	return q, nil
}

// Page: Max is the maximum limit of the route; zero is MaxLimit.
type Page struct {
	Shown      int
	NextCursor *string
	Limit      *int
	Max        int
}

func (p Page) maxLimit() int {
	if p.Max > 0 {
		return p.Max
	}

	return MaxLimit
}

// Print leaves the cursor out of the next-page note; scripts read it from the
// JSON output.
func Print(stdout, errOut io.Writer, noun Noun, page Page, printRows func() error) error {
	switch {
	case page.Shown > 0:
		if err := printRows(); err != nil {
			return err
		}
	case page.NextCursor != nil:
		if _, err := fmt.Fprintln(stdout, output.DimStyle.Render("No "+noun.Many+" on this page")); err != nil {
			return err
		}
	default:
		_, err := fmt.Fprintln(stdout, output.DimStyle.Render("No "+noun.Many+" found"))

		return err
	}

	if page.NextCursor == nil {
		return nil
	}

	_, err := fmt.Fprintln(errOut, output.DimStyle.Render(moreNote(noun, page)))

	return err
}

func moreNote(noun Noun, page Page) string {
	next := "Read the next page: --cursor with the nextCursor of -o json"
	if top := page.maxLimit(); page.Shown > 0 && (page.Limit == nil || *page.Limit < top) {
		next = fmt.Sprintf("Show up to %d: add --limit %d", top, top)
	}

	if page.Shown == 0 {
		return "More " + noun.Many + " exist. " + next
	}

	name := noun.Many
	if page.Shown == 1 {
		name = noun.One
	}

	return fmt.Sprintf("Showing %d %s; more exist. %s", page.Shown, name, next)
}

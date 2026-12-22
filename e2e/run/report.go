package main

import (
	"fmt"
	"io"
	"slices"
	"strings"
)

// excerptLen caps the problem and stderr text of a failed row, in characters.
const excerptLen = 120

// tally counts verdicts by status.
type tally map[status]int

func (t tally) String() string {
	return fmt.Sprintf("%d PASS · %d FAIL · %d SKIP", t[statusPass], t[statusFail], t[statusSkip])
}

// writeReport writes the totals, the totals by group, the failures, the skips by reason and
// the created objects. It leaves out each empty part.
func writeReport(w io.Writer, verdicts []verdict, runID string) error {
	var (
		b       strings.Builder
		total   = tally{}
		byGroup = map[string]tally{}
		groups  []string
		fails   []verdict
		reasons []string
		skips   = map[string][]string{}
		created []string
	)

	for _, v := range verdicts {
		if byGroup[v.row.group] == nil {
			byGroup[v.row.group] = tally{}
			groups = append(groups, v.row.group)
		}

		total[v.status]++
		byGroup[v.row.group][v.status]++

		switch v.status {
		case statusFail:
			fails = append(fails, v)
		case statusSkip:
			if !slices.Contains(reasons, v.reason) {
				reasons = append(reasons, v.reason)
			}

			skips[v.reason] = append(skips[v.reason], v.row.id)
		}

		if v.created != "" {
			created = append(created, v.row.id+": "+v.created)
		}
	}

	fmt.Fprintln(&b, total)

	if len(groups) > 1 {
		fmt.Fprintln(&b)

		for _, g := range groups {
			fmt.Fprintf(&b, "%s: %s\n", g, byGroup[g])
		}
	}

	for _, v := range fails {
		fmt.Fprintf(&b, "\nFAIL %s (%s/%s:%d)\n  predicate: %s\n  problem:   %s\n",
			v.row.id, v.row.group, tableFile, v.row.line, v.predicate, excerpt(v.problem))

		if v.stderr != "" {
			fmt.Fprintf(&b, "  stderr:    %s\n", excerpt(v.stderr))
		}
	}

	if len(reasons) > 0 {
		fmt.Fprintln(&b)
	}

	for _, reason := range reasons {
		fmt.Fprintf(&b, "SKIP %s: %s\n", reason, strings.Join(skips[reason], " "))
	}

	if len(created) > 0 {
		fmt.Fprintf(&b, "\nCreated objects (RUN_ID %s):\n  %s\n", runID, strings.Join(created, "\n  "))
	}

	_, err := io.WriteString(w, b.String())

	return err
}

// excerpt is s on one line, cut to excerptLen characters.
func excerpt(s string) string {
	runes := []rune(strings.Join(strings.Fields(s), " "))
	if len(runes) > excerptLen {
		return string(runes[:excerptLen]) + "…"
	}

	return string(runes)
}

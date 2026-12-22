package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Env classes of a row.
const (
	envOffline     = "offline"
	envAuth        = "auth"
	envPortal      = "portal"
	envPortalWrite = "portal-write"
)

const (
	tableFile    = "test-cases.md"
	fixturesFile = "fixtures.env"
	// createsRun in Setup marks a row that creates a PipelineRun with a generated name.
	createsRun = "creates a PipelineRun"
)

var (
	envClasses  = []string{envOffline, envAuth, envPortal, envPortalWrite}
	rowColumns  = []string{"ID", "Command", "Env", "Setup", "Expect"}
	rowIDRe     = regexp.MustCompile(`^[A-Z]+(-[A-Z0-9]+)+$`)
	cellSplitRe = regexp.MustCompile(`(?:[^|\\]|\\.)*`)
	noteRe      = regexp.MustCompile(`^_\(.*\)_$`)
	fixtureRe   = regexp.MustCompile(`\{\{([A-Z0-9_]+)\}\}`)

	setupAfterRe   = regexp.MustCompile(`\bafter ([A-Z]+(?:-[A-Z0-9]+)+)\b`)
	setupCaptureRe = regexp.MustCompile("`\\{\\{([A-Z0-9_]+)\\}\\}` is `(\\.[^`]+)` of ([A-Z]+(?:-[A-Z0-9]+)+)\\b")
	setupFirstRe   = regexp.MustCompile("with `([^`]+)` first")
	setupCreatesRe = regexp.MustCompile("^creates `([^`]+)`")
)

// capture fills a placeholder from the JSON stdout of the row that runs before.
type capture struct {
	name string
	path string
}

// row is one test case.
type row struct {
	id      string
	group   string
	line    int
	command string
	env     string
	expect  string
	// after is the row that must pass right before this one; empty for none.
	after   string
	capture *capture
	// first is a command that must exit 0 before the row command; empty for none.
	first string
	// creates is the object name in Setup, or createsRun.
	creates string
}

// listGroups returns the folders under root that hold a table file, sorted.
func listGroups(root string) ([]string, error) {
	files, err := filepath.Glob(filepath.Join(root, "*", tableFile))
	if err != nil {
		return nil, fmt.Errorf("listing groups: %w", err)
	}

	groups := make([]string, 0, len(files))
	for _, f := range files {
		groups = append(groups, filepath.Base(filepath.Dir(f)))
	}

	slices.Sort(groups)

	return groups, nil
}

// loadGroup reads the rows of one group.
func loadGroup(root, group string) ([]row, error) {
	path := filepath.Join(root, group, tableFile)

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading table: %w", err)
	}

	rows, err := parseTables(group, string(data))
	if err != nil {
		return nil, fmt.Errorf("%s:%w", path, err)
	}

	return rows, nil
}

// parseTables returns the rows of every table whose first column is ID.
// An error starts with the line number.
func parseTables(group, text string) ([]row, error) {
	var (
		rows   []row
		inRows bool
		header bool
	)

	seen := map[string]bool{}

	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "|") {
			inRows, header = false, false
			continue
		}

		cells := splitCells(line)

		if !header {
			header = true
			inRows = cells[0] == rowColumns[0]

			if inRows && !slices.Equal(cells, rowColumns) {
				return nil, fmt.Errorf("%d: columns are %q, want %q", i+1, cells, rowColumns)
			}

			continue
		}

		if !inRows || strings.Trim(line, "|-: ") == "" {
			continue
		}

		r, err := parseRow(cells)
		if err != nil {
			return nil, fmt.Errorf("%d: %w", i+1, err)
		}

		if seen[r.id] {
			return nil, fmt.Errorf("%d: duplicate row ID %s", i+1, r.id)
		}

		seen[r.id] = true
		r.group, r.line = group, i+1
		rows = append(rows, r)
	}

	return rows, nil
}

// splitCells splits a table line at the pipes that have no backslash. `\|` is a literal pipe.
func splitCells(line string) []string {
	line = strings.TrimPrefix(line, "|")
	if strings.HasSuffix(line, "|") && !strings.HasSuffix(line, `\|`) {
		line = strings.TrimSuffix(line, "|")
	}

	var cells []string

	for {
		cell := cellSplitRe.FindString(line)
		cells = append(cells, strings.TrimSpace(strings.ReplaceAll(cell, `\|`, "|")))

		if len(cell) >= len(line) {
			return cells
		}

		line = line[len(cell)+1:]
	}
}

func parseRow(cells []string) (row, error) {
	if len(cells) != len(rowColumns) {
		return row{}, fmt.Errorf("row has %d cells, want %d (write a pipe in a cell as `\\|`)", len(cells), len(rowColumns))
	}

	r := row{id: cells[0], env: cells[2]}
	if !rowIDRe.MatchString(r.id) {
		return row{}, fmt.Errorf("invalid row ID %q", r.id)
	}

	if !slices.Contains(envClasses, r.env) {
		return row{}, fmt.Errorf("%s: unknown env %q", r.id, r.env)
	}

	var (
		note string
		ok   bool
	)

	if r.command, note, ok = codeSpan(cells[1]); !ok || note != "" {
		return row{}, fmt.Errorf("%s: Command must be one code span", r.id)
	}

	if r.expect, note, ok = codeSpan(cells[4]); !ok || (note != "" && !noteRe.MatchString(note)) {
		return row{}, fmt.Errorf("%s: Expect must be one code span and an optional _(note)_", r.id)
	}

	if _, err := parseExpect(r.expect, nil); err != nil {
		return row{}, fmt.Errorf("%s: %w", r.id, err)
	}

	if err := r.parseSetup(cells[3]); err != nil {
		return row{}, fmt.Errorf("%s: %w", r.id, err)
	}

	return r, nil
}

// codeSpan splits a cell into its leading code span and the text after it.
func codeSpan(cell string) (code, rest string, ok bool) {
	after, found := strings.CutPrefix(cell, "`")
	if !found {
		return "", "", false
	}

	code, rest, ok = strings.Cut(after, "`")

	return code, strings.TrimSpace(rest), ok
}

func (r *row) parseSetup(setup string) error {
	if m := setupAfterRe.FindStringSubmatch(setup); m != nil {
		r.after = m[1]
	}

	if m := setupCaptureRe.FindStringSubmatch(setup); m != nil {
		if r.after != "" && r.after != m[3] {
			return fmt.Errorf("setup names two rows to run before: %s and %s", r.after, m[3])
		}

		r.after = m[3]
		r.capture = &capture{name: m[1], path: m[2]}
	}

	if m := setupFirstRe.FindStringSubmatch(setup); m != nil {
		r.first = m[1]
	}

	switch m := setupCreatesRe.FindStringSubmatch(setup); {
	case m != nil:
		r.creates = m[1]
	case strings.HasPrefix(setup, createsRun):
		r.creates = createsRun
	}

	if r.creates != "" && r.env != envPortalWrite {
		return fmt.Errorf("a row that creates an object must have env %s", envPortalWrite)
	}

	return nil
}

// selectRows returns the rows that match filter, and the rows that they must run after.
func selectRows(rows []row, filter string) ([]row, error) {
	byID := make(map[string]row, len(rows))
	for _, r := range rows {
		byID[r.id] = r
	}

	picked := map[string]bool{}

	for _, r := range rows {
		if !matches(r, filter) {
			continue
		}

		for cur := r; !picked[cur.id]; {
			picked[cur.id] = true

			if cur.after == "" {
				break
			}

			before, ok := byID[cur.after]
			if !ok {
				return nil, fmt.Errorf("%s runs after %s, which is not in the group %s", cur.id, cur.after, cur.group)
			}

			if before.env == envPortalWrite && cur.env != envPortalWrite {
				return nil, fmt.Errorf("%s runs after %s and must have env %s too", cur.id, before.id, envPortalWrite)
			}

			cur = before
		}
	}

	var out []row

	for _, r := range rows {
		if picked[r.id] {
			out = append(out, r)
		}
	}

	return out, nil
}

func matches(r row, filter string) bool {
	switch {
	case filter == "":
		return r.env != envPortalWrite
	case slices.Contains(envClasses, filter):
		return r.env == filter
	default:
		return r.id == filter
	}
}

// loadFixtures reads the KEY=VALUE lines of the fixtures file of a group.
// A missing file gives an empty map; a key with no value is left out.
func loadFixtures(root, group string) (map[string]string, error) {
	values := map[string]string{}

	data, err := os.ReadFile(filepath.Join(root, group, fixturesFile))
	if os.IsNotExist(err) {
		return values, nil
	}

	if err != nil {
		return nil, fmt.Errorf("reading fixtures: %w", err)
	}

	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("%s/%s:%d: want KEY=VALUE", group, fixturesFile, i+1)
		}

		value = strings.TrimSpace(value)
		if n := len(value); n >= 2 && (value[0] == '"' || value[0] == '\'') && value[n-1] == value[0] {
			value = value[1 : n-1]
		}

		// The last line of a key wins, also when it has no value.
		if key = strings.TrimSpace(key); value == "" {
			delete(values, key)
		} else {
			values[key] = value
		}
	}

	return values, nil
}

// substitute replaces each placeholder of s. It returns the name of the first one without a value.
func substitute(s string, values map[string]string, quote func(string) string) (out, missing string) {
	out = fixtureRe.ReplaceAllStringFunc(s, func(m string) string {
		name := strings.Trim(m, "{}")

		value, ok := values[name]
		if !ok {
			if missing == "" {
				missing = name
			}

			return m
		}

		if quote != nil {
			return quote(value)
		}

		return value
	})

	return out, missing
}

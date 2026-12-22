package main

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const tableHead = "| ID | Command | Env | Setup | Expect |\n|----|---|---|---|---|\n"

// TestTables checks the format of every table of the repository.
func TestTables(t *testing.T) {
	groups, err := listGroups("..")
	require.NoError(t, err)
	require.NotEmpty(t, groups)

	ids := map[string]string{}

	for _, g := range groups {
		rows, err := loadGroup("..", g)
		require.NoError(t, err)
		assert.NotEmpty(t, rows, g)

		for _, r := range rows {
			assert.Empty(t, ids[r.id], "%s is in two groups", r.id)
			ids[r.id] = g

			_, err := selectRows(rows, r.id)
			assert.NoError(t, err)
		}
	}
}

func TestParseTables(t *testing.T) {
	text := "| Placeholder | Meaning |\n|---|---|\n| `{{X}}` | x |\n\n" + tableHead +
		"| A-1 | `krci a \\| cat` | offline | — | `exit=0; stdout~/a\\|b/` _(a note)_ |\n" +
		"| A-2 | `krci b` | portal-write | creates `{{P}}-x` with `krci pre` first (exit 0) | `exit=1` |\n" +
		"| A-3 | `krci c {{CUR}}` | portal | `{{CUR}}` is `.next` of A-4, read before | `exit=0` |\n" +
		"| A-4 | `krci d` | portal | after A-1, table mode | `exit=0` |\n" +
		"| A-5 | `krci e` | portal-write | creates a PipelineRun; no build runs | `exit=0` |\n"

	rows, err := parseTables("g", text)
	require.NoError(t, err)
	require.Len(t, rows, 5)

	assert.Equal(t, row{
		id: "A-1", group: "g", line: 7, command: "krci a | cat", env: envOffline, expect: "exit=0; stdout~/a|b/",
	}, rows[0])
	assert.Equal(t, "krci pre", rows[1].first)
	assert.Equal(t, "{{P}}-x", rows[1].creates)
	assert.Equal(t, "A-4", rows[2].after)
	assert.Equal(t, &capture{name: "CUR", path: ".next"}, rows[2].capture)
	assert.Equal(t, "A-1", rows[3].after)
	assert.Equal(t, createsRun, rows[4].creates)
}

func TestParseTablesErrors(t *testing.T) {
	tests := map[string]struct{ text, want string }{
		"columns":       {"| ID | Class |\n|---|---|\n", "1: columns are"},
		"bare pipe":     {tableHead + "| A-1 | `krci` | offline | — | `stdout~/a|b/` |\n", "3: row has 6 cells"},
		"row ID":        {tableHead + "| a1 | `krci` | offline | — | `exit=0` |\n", "invalid row ID"},
		"env":           {tableHead + "| A-1 | `krci` | no-auth | — | `exit=0` |\n", "unknown env"},
		"command":       {tableHead + "| A-1 | `krci` then x | offline | — | `exit=0` |\n", "Command must be"},
		"prose expect":  {tableHead + "| A-1 | `krci` | offline | — | `exit=0`; and more |\n", "Expect must be"},
		"predicate":     {tableHead + "| A-1 | `krci` | offline | — | `exits=0` |\n", "unknown predicate"},
		"duplicate":     {tableHead + "| A-1 | `k` | offline | — | `exit=0` |\n| A-1 | `k` | offline | — | `exit=0` |\n", "duplicate"},
		"creates":       {tableHead + "| A-1 | `krci` | portal | creates a PipelineRun | `exit=0` |\n", "must have env portal-write"},
		"two rows prev": {tableHead + "| A-1 | `krci` | portal | after A-2; `{{C}}` is `.c` of A-3 | `exit=0` |\n", "two rows"},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := parseTables("g", tt.text)
			require.ErrorContains(t, err, tt.want)
		})
	}
}

func TestSelectRows(t *testing.T) {
	rows := []row{
		{id: "A-1", env: envOffline},
		{id: "A-2", env: envPortal},
		{id: "A-3", env: envPortalWrite},
		{id: "A-4", env: envPortalWrite, after: "A-3"},
		{id: "A-5", env: envAuth},
	}

	tests := map[string][]string{
		"":             {"A-1", "A-2", "A-5"},
		envOffline:     {"A-1"},
		envPortal:      {"A-2"},
		envAuth:        {"A-5"},
		envPortalWrite: {"A-3", "A-4"},
		"A-3":          {"A-3"},
		"A-4":          {"A-3", "A-4"},
		"A-9":          nil,
	}

	for filter, want := range tests {
		t.Run(filter, func(t *testing.T) {
			got, err := selectRows(rows, filter)
			require.NoError(t, err)

			var ids []string
			for _, r := range got {
				ids = append(ids, r.id)
			}

			assert.Equal(t, want, ids)
		})
	}

	_, err := selectRows([]row{{id: "A-1", after: "A-2"}}, "")
	require.ErrorContains(t, err, "not in the group")

	_, err = selectRows([]row{{id: "A-1", env: envPortal, after: "A-3"}, rows[2]}, "")
	require.ErrorContains(t, err, "must have env portal-write")
}

func TestLoadFixtures(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, "g"), 0o700))

	values, err := loadFixtures(root, "g")
	require.NoError(t, err)
	assert.Empty(t, values)

	path := filepath.Join(root, "g", fixturesFile)
	require.NoError(t, os.WriteFile(path, []byte("# note\nA=1\nB=\"x y\"\nC=k=v\nD=old\nD=\nE=\n"), 0o600))

	values, err = loadFixtures(root, "g")
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"A": "1", "B": "x y", "C": "k=v"}, values)

	require.NoError(t, os.WriteFile(path, []byte("A\n"), 0o600))
	_, err = loadFixtures(root, "g")
	require.ErrorContains(t, err, ":1: want KEY=VALUE")
}

func TestSubstitute(t *testing.T) {
	out, missing := substitute("{{A}} {{B}}", map[string]string{"A": "a.b"}, regexp.QuoteMeta)
	assert.Equal(t, `a\.b {{B}}`, out)
	assert.Equal(t, "B", missing)
}

package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeKrci prints its state for the first argument.
const fakeKrci = `#!/bin/bash
case "$1" in
auth)   [ -n "$KRCI_TOKEN" ] && printf 'User:    x\nStatus:  Authenticated\n' || exit 1 ;;
env)    echo "home=$HOME url=$KRCI_PORTAL_URL token=$KRCI_TOKEN" ;;
page)   echo '{"next":"c1"}' ;;
echo)   shift; echo "$*" ;;
start)  echo '{"data":{"name":"run-x1"}}' ;;
hint)   echo 'follow the run: krci pipelinerun get run-y2 --wait' >&2 ;;
sleep)  exec sleep 5 ;;
*)      echo "Error: no $1" >&2; exit 1 ;;
esac
`

func setup(t *testing.T, rows, fixtures string) (root, binary string) {
	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip("needs bash")
	}

	root = t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, "g"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(root, "g", tableFile), []byte(tableHead+rows), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "g", fixturesFile), []byte(fixtures), 0o600))

	binary = filepath.Join(root, "fake")
	require.NoError(t, os.WriteFile(binary, []byte(fakeKrci), 0o700))

	return root, binary
}

func runCLI(t *testing.T, args ...string) (string, error) {
	t.Helper()

	var out bytes.Buffer

	err := run(context.Background(), args, &out, &bytes.Buffer{})

	return out.String(), err
}

func TestRun(t *testing.T) {
	t.Setenv(tokenVar, "secret")
	t.Setenv("KRCI_PORTAL_URL", "http://portal")

	root, binary := setup(t, strings.Join([]string{
		"| A-01 | `krci env` | offline | — | `exit=0; stdout~/^home=\\S+krci-e2e-\\S+ url= token=$/` |",
		"| A-02 | `krci env` | portal | — | `exit=0; stdout~/url=http:\\/\\/portal token=secret$/` |",
		"| A-03 | `krci env` | auth | — | `exit=0` |",
		"| A-04 | `krci page` | portal | — | `exit=0` |",
		"| A-05 | `krci echo {{CUR}}` | portal | `{{CUR}}` is `.next` of A-04, read before | `stdout~/^c1$/` |",
		"| A-06 | `krci echo {{CUR}}` | portal | `{{CUR}}` is `.absent` of A-04 | `exit=0` |",
		"| A-07 | `krci bad` | portal | — | `exit=0; stdout_empty` |",
		"| A-08 | `krci echo x` | portal | after A-07 | `exit=0` |",
		"| A-09 | `krci echo {{UNSET}}` | portal | — | `exit=0` |",
		"| A-10 | `krci bad \\| cat` | offline | — | `exit=1` |",
		"| A-11 | `krci start` | portal-write | creates a PipelineRun | `exit=0` |",
		"| A-12 | `krci hint` | portal-write | creates a PipelineRun | `exit=0` |",
		"| A-13 | `krci echo x` | portal-write | creates `{{PRE}}-{{RUN_ID}}` with `krci echo` first | `exit=1` |",
		"| A-14 | `krci echo x` | portal-write | creates `{{PRE}}-b` with `krci bad` first | `exit=0` |",
	}, "\n")+"\n", "PRE=e2e\n")

	out, err := runCLI(t, "-root", root, "-krci", binary, "all")
	require.ErrorIs(t, err, errRowsFailed)
	assert.Equal(t, "5 PASS · 1 FAIL · 4 SKIP\n"+
		"\nFAIL A-07 (g/test-cases.md:9)\n  predicate: exit=0\n  problem:   exit is 1\n  stderr:    Error: no bad\n"+
		"\nSKIP auth preflight failed: A-03\nSKIP A-04 gave no .absent: A-06\n"+
		"SKIP A-07 did not pass: A-08\nSKIP fixture UNSET not set: A-09\n", out)

	out, err = runCLI(t, "-root", root, "-krci", binary, "g", envPortalWrite)
	require.ErrorIs(t, err, errRowsFailed)
	assert.Contains(t, out, "2 PASS · 2 FAIL · 0 SKIP\n")
	assert.Contains(t, out, "FAIL A-14 (g/test-cases.md:16)\n  predicate: first command\n")
	assert.Regexp(t, `Created objects \(RUN_ID (\d+)\):\n  A-11: run-x1\n  A-12: run-y2\n  A-13: e2e-\d+\n  A-14: e2e-b\n$`, out)

	out, err = runCLI(t, "-root", root, "-krci", binary, "g", "A-01")
	require.NoError(t, err)
	assert.Equal(t, "1 PASS · 0 FAIL · 0 SKIP\n", out)
}

func TestRunTimeout(t *testing.T) {
	root, binary := setup(t, "| A-1 | `krci sleep` | offline | — | `exit=0` |\n", "")

	start := time.Now()
	out, err := runCLI(t, "-root", root, "-krci", binary, "-timeout", "200ms", "g")
	require.ErrorIs(t, err, errRowsFailed)
	assert.Contains(t, out, "stopped after")
	assert.Less(t, time.Since(start), 4*time.Second)
}

func TestRunUsageErrors(t *testing.T) {
	root, binary := setup(t, "| A-1 | `krci env` | offline | — | `exit=0` |\n", "")

	tests := map[string]struct {
		args []string
		want string
	}{
		"no group":      {nil, "want a group"},
		"unknown group": {[]string{"x"}, `no group "x"; groups: [g]`},
		"filter":        {[]string{"g", "nope"}, "invalid filter"},
		"row in all":    {[]string{"all", "A-1"}, "a row ID needs one group"},
		"no match":      {[]string{"g", "A-2"}, "no row matches"},
		"jobs":          {[]string{"-jobs", "0", "g"}, "-jobs"},
		"binary":        {[]string{"-krci", filepath.Join(root, "absent"), "g"}, "make build"},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := runCLI(t, append([]string{"-root", root, "-krci", binary}, tt.args...)...)
			require.ErrorContains(t, err, tt.want)
			assert.NotErrorIs(t, err, errRowsFailed)
		})
	}
}

func TestExcerpt(t *testing.T) {
	assert.Equal(t, "a b", excerpt("a\n  b\n"))
	assert.Equal(t, strings.Repeat("é", excerptLen)+"…", excerpt(strings.Repeat("é", excerptLen+1)))
}

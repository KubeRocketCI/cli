package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type status string

const (
	statusPass status = "PASS"
	statusFail status = "FAIL"
	statusSkip status = "SKIP"
)

const (
	tokenVar = "KRCI_TOKEN"
	// killDelay is the time between the kill of a command that hit its timeout and the close of its pipes.
	killDelay = 2 * time.Second
	// runIDFixture is one value per run, for the names of created objects.
	runIDFixture = "RUN_ID"
	noPreflight  = "auth preflight failed"
)

var (
	authenticatedRe = regexp.MustCompile(`(?m)^Status:\s+Authenticated`)
	followHintRe    = regexp.MustCompile(`krci pipelinerun get (\S+) --wait`)
)

// verdict is the outcome of one row.
type verdict struct {
	row    row
	status status
	// reason is why the row was skipped.
	reason string
	// predicate is the first one that failed, problem is why.
	predicate string
	problem   string
	stderr    string
	// created is the name of the object that the row created, for a row that names one.
	created string
}

// runner runs rows with one binary. The fields are read-only after newRunner.
type runner struct {
	binDir  string
	home    string
	timeout time.Duration
	jobs    int
	// values are the fixtures by group.
	values map[string]map[string]string

	portalReady func() bool
	loginReady  func() bool
}

// newRunner puts a link to the binary in workDir, so that a row runs it as krci.
func newRunner(
	ctx context.Context, binary, workDir string, jobs int, timeout time.Duration, values map[string]map[string]string,
) (*runner, error) {
	path, err := filepath.Abs(binary)
	if err != nil {
		return nil, fmt.Errorf("resolving the binary: %w", err)
	}

	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("no binary, run 'make build': %w", err)
	}

	r := &runner{
		binDir:  filepath.Join(workDir, "bin"),
		home:    filepath.Join(workDir, "home"),
		timeout: timeout,
		jobs:    jobs,
		values:  values,
	}

	for _, dir := range []string{r.binDir, r.home} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("preparing the work directory: %w", err)
		}
	}

	if err := os.Symlink(path, filepath.Join(r.binDir, "krci")); err != nil {
		return nil, fmt.Errorf("preparing the work directory: %w", err)
	}

	preflight := func(env string) func() bool {
		return sync.OnceValue(func() bool {
			res, err := r.shell(ctx, env, "krci auth status")
			return err == nil && res.exit == 0 && authenticatedRe.MatchString(res.stdout)
		})
	}
	r.portalReady = preflight(envPortal)
	r.loginReady = preflight(envAuth)

	return r, nil
}

// runAll runs rows of one or more groups and returns the verdicts in the order of rows.
// A row that names a row to run after starts right after that row; other rows run in parallel.
func (r *runner) runAll(ctx context.Context, rows []row) []verdict {
	type key struct{ group, id string }

	verdicts := make([]verdict, len(rows))
	next := map[key][]int{}

	for i, t := range rows {
		if t.after != "" {
			k := key{t.group, t.after}
			next[k] = append(next[k], i)
		}
	}

	var (
		wg    sync.WaitGroup
		slots = make(chan struct{}, r.jobs)
		chain func(i int, before *verdict, res result)
	)

	chain = func(i int, before *verdict, prev result) {
		t := rows[i]

		var res result

		verdicts[i], res = r.runRow(ctx, t, before, prev)
		for _, j := range next[key{t.group, t.id}] {
			chain(j, &verdicts[i], res)
		}
	}

	for i, t := range rows {
		if t.after != "" {
			continue
		}

		wg.Go(func() {
			slots <- struct{}{}

			defer func() { <-slots }()

			chain(i, nil, result{})
		})
	}

	wg.Wait()

	return verdicts
}

func (r *runner) runRow(ctx context.Context, t row, before *verdict, prev result) (verdict, result) {
	skip := func(format string, args ...any) (verdict, result) {
		return verdict{row: t, status: statusSkip, reason: fmt.Sprintf(format, args...)}, result{}
	}

	if before != nil && before.status != statusPass {
		return skip("%s did not pass", before.row.id)
	}

	values := maps.Clone(r.values[t.group])
	if values == nil {
		values = map[string]string{}
	}

	if t.capture != nil {
		value, err := captureValue(t.capture.path, prev)
		if err != nil {
			return skip("%s gave no %s", t.after, t.capture.path)
		}

		values[t.capture.name] = value
	}

	var command, first, creates string

	for _, f := range []struct {
		dst *string
		src string
	}{{&command, t.command}, {&first, t.first}, {&creates, t.creates}, {new(string), t.expect}} {
		out, missing := substitute(f.src, values, nil)
		if missing != "" {
			return skip("fixture %s not set", missing)
		}

		*f.dst = out
	}

	if (t.env == envAuth && !r.loginReady()) || (t.env != envAuth && t.env != envOffline && !r.portalReady()) {
		return skip(noPreflight)
	}

	fail := func(res result, predicate, problem string) (verdict, result) {
		return verdict{
			row: t, status: statusFail, predicate: predicate, problem: problem, stderr: res.stderr,
			created: createdName(creates, res),
		}, res
	}

	preds, err := parseExpect(t.expect, values)
	if err != nil {
		return fail(result{}, "expect", err.Error())
	}

	if first != "" {
		res, err := r.shell(ctx, t.env, first)
		if err != nil {
			return fail(res, "first command", err.Error())
		}

		if res.exit != 0 {
			return fail(res, "first command", fmt.Sprintf("exit is %d", res.exit))
		}
	}

	res, err := r.shell(ctx, t.env, command)
	if err != nil {
		return fail(res, "command", err.Error())
	}

	for _, p := range preds {
		if err := p.check(res); err != nil {
			return fail(res, p.text, err.Error())
		}
	}

	return verdict{row: t, status: statusPass, created: createdName(creates, res)}, res
}

// shell runs a command with bash and pipefail. The error is for a command that did not end by itself.
func (r *runner) shell(ctx context.Context, env, command string) (result, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	var stdout, stderr bytes.Buffer

	cmd := exec.CommandContext(ctx, "bash", "-o", "pipefail", "-c", command)
	cmd.Env = r.environ(env, os.Environ())
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = killDelay

	start := time.Now()
	err := cmd.Run()
	res := result{stdout: stdout.String(), stderr: stderr.String(), duration: time.Since(start)}

	if ctx.Err() != nil {
		return res, fmt.Errorf("stopped after %s: %w", res.duration.Round(time.Second), ctx.Err())
	}

	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		return res, fmt.Errorf("running the command: %w", err)
	}

	res.exit = cmd.ProcessState.ExitCode()

	return res, nil
}

// environ is base with the krci link first in PATH. An offline row gets an empty HOME and
// no KRCI_ variable; an auth row gets no KRCI_TOKEN.
func (r *runner) environ(env string, base []string) []string {
	out := make([]string, 0, len(base)+2)
	path := r.binDir

	for _, kv := range base {
		name, value, _ := strings.Cut(kv, "=")

		switch {
		case name == "PATH":
			path += string(os.PathListSeparator) + value
			continue
		case name == "CLICOLOR_FORCE",
			env == envOffline && (name == "HOME" || strings.HasPrefix(name, "KRCI_")),
			env == envAuth && name == tokenVar:
			continue
		}

		out = append(out, kv)
	}

	out = append(out, "PATH="+path)
	if env == envOffline {
		out = append(out, "HOME="+r.home)
	}

	return out
}

func captureValue(jq string, res result) (string, error) {
	path, err := jqPath(jq)
	if err != nil {
		return "", err
	}

	doc, err := decodeJSON(res.stdout)
	if err != nil {
		return "", err
	}

	value, _ := lookup(doc, path)
	if value == nil {
		return "", errors.New("no value")
	}

	return fieldText(value), nil
}

// createdName is the literal name of Setup, or the generated name of a PipelineRun:
// the name in the JSON stdout (data.name, metadata.name, name), else the one in the stderr hint.
func createdName(creates string, res result) string {
	if creates != createsRun {
		return creates
	}

	for _, path := range []string{".data.name", ".metadata.name", ".name"} {
		if name, err := captureValue(path, res); err == nil {
			return name
		}
	}

	if m := followHintRe.FindStringSubmatch(res.stderr); m != nil {
		return m[1]
	}

	return ""
}

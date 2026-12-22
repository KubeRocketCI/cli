// Command run executes the rows of e2e/<group>/test-cases.md and prints a summary.
// The grammar of the tables is in e2e/runner.md.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"syscall"
	"time"
)

const (
	allGroups = "all"
	usageText = `Usage: go run ./e2e/run [flags] <group|all> [offline|auth|portal|portal-write|ROW_ID]

With no filter, every row runs except those of env portal-write.
Exit codes: 0 no failure, 1 a row failed, 2 the run could not start.

Flags:
`
)

var errRowsFailed = errors.New("rows failed")

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdout, os.Stderr)

	stop()

	switch {
	case err == nil, errors.Is(err, flag.ErrHelp):
	case errors.Is(err, errRowsFailed):
		os.Exit(1)
	default:
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(2)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) (err error) {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)

	fs.Usage = func() {
		_, _ = io.WriteString(stderr, usageText)

		fs.PrintDefaults()
	}

	root := fs.String("root", "e2e", "folder that holds the group folders")
	binary := fs.String("krci", "dist/krci", "binary to test")
	jobs := fs.Int("jobs", 8, "rows that run at the same time")
	timeout := fs.Duration("timeout", 5*time.Minute, "limit for one command")

	if err := fs.Parse(args); err != nil {
		return err
	}

	if fs.NArg() < 1 || fs.NArg() > 2 {
		fs.Usage()

		return errors.New("want a group and an optional filter")
	}

	if *jobs < 1 {
		return errors.New("-jobs must be 1 or more")
	}

	rows, err := pick(*root, fs.Arg(0), fs.Arg(1))
	if err != nil {
		return err
	}

	runID := strconv.FormatInt(time.Now().Unix(), 10)
	values := map[string]map[string]string{}

	for _, r := range rows {
		if values[r.group] != nil {
			continue
		}

		fixtures, err := loadFixtures(*root, r.group)
		if err != nil {
			return err
		}

		fixtures[runIDFixture] = runID
		values[r.group] = fixtures
	}

	workDir, err := os.MkdirTemp("", "krci-e2e-")
	if err != nil {
		return fmt.Errorf("creating the work directory: %w", err)
	}

	defer func() { err = errors.Join(err, os.RemoveAll(workDir)) }()

	r, err := newRunner(ctx, *binary, workDir, *jobs, *timeout, values)
	if err != nil {
		return err
	}

	verdicts := r.runAll(ctx, rows)

	if err := writeReport(stdout, verdicts, runID); err != nil {
		return fmt.Errorf("writing the report: %w", err)
	}

	if slices.ContainsFunc(verdicts, func(v verdict) bool { return v.status == statusFail }) {
		return errRowsFailed
	}

	return nil
}

// pick loads the rows of group, or of every group, that match filter.
func pick(root, group, filter string) ([]row, error) {
	groups, err := listGroups(root)
	if err != nil {
		return nil, err
	}

	if group != allGroups {
		if !slices.Contains(groups, group) {
			return nil, fmt.Errorf("no group %q; groups: %v", group, groups)
		}

		groups = []string{group}
	}

	if filter != "" && !slices.Contains(envClasses, filter) {
		if !rowIDRe.MatchString(filter) {
			return nil, fmt.Errorf("invalid filter %q; want one of %v or a row ID", filter, envClasses)
		}

		if group == allGroups {
			return nil, errors.New("a row ID needs one group, not all")
		}
	}

	var picked []row

	for _, g := range groups {
		rows, err := loadGroup(root, g)
		if err != nil {
			return nil, err
		}

		rows, err = selectRows(rows, filter)
		if err != nil {
			return nil, err
		}

		picked = append(picked, rows...)
	}

	if len(picked) == 0 {
		return nil, fmt.Errorf("no row matches group %q and filter %q", group, filter)
	}

	return picked, nil
}

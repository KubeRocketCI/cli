package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	streamStdout = "stdout"
	streamStderr = "stderr"
)

// result is the outcome of a row command.
type result struct {
	exit     int
	stdout   string
	stderr   string
	duration time.Duration
}

// predicate is one assertion of the Expect column. check returns nil when it holds.
type predicate struct {
	text  string
	check func(result) error
}

var (
	predicateStartRe = regexp.MustCompile(
		`^(?:exit=|duration_lt=|stdout_empty(?:;|$)|(?:stdout|stderr)!?~/|stdout_json\.|stdout-json~/)`)
	predicateSepRe = regexp.MustCompile(`;\s+`)
	streamRe       = regexp.MustCompile(`^(stdout|stderr)(!?)~/(.*)/$`)

	assertEveryRe  = regexp.MustCompile(`^every item (\S+) (==|in) (.+)$`)
	assertIsRe     = regexp.MustCompile(`^(\S+) is (array|number|boolean|string|object)$`)
	assertLengthRe = regexp.MustCompile(`^(\S+) length == (\d+)$`)
	assertTextRe   = regexp.MustCompile(`^(\S+) contains "(.*)"$`)
	assertValueRe  = regexp.MustCompile(`^(\S+) (==|in) (.+)$`)
	jqIndexRe      = regexp.MustCompile(`\[(\d+)\]`)
)

// parseExpect parses the Expect column. values replace the placeholders; nil keeps them.
func parseExpect(expect string, values map[string]string) ([]predicate, error) {
	parts := splitPredicates(expect)
	preds := make([]predicate, 0, len(parts))

	for _, part := range parts {
		check, err := parsePredicate(part, values)
		if err != nil {
			return nil, fmt.Errorf("predicate %q: %w", part, err)
		}

		preds = append(preds, predicate{text: part, check: check})
	}

	return preds, nil
}

// splitPredicates splits at each "; " that a predicate follows, so that a regex can hold "; ".
func splitPredicates(expect string) []string {
	var parts []string

	start := 0

	for _, m := range predicateSepRe.FindAllStringIndex(expect, -1) {
		if predicateStartRe.MatchString(expect[m[1]:]) {
			parts = append(parts, expect[start:m[0]])
			start = m[1]
		}
	}

	return append(parts, expect[start:])
}

func parsePredicate(text string, values map[string]string) (func(result) error, error) {
	if m := streamRe.FindStringSubmatch(text); m != nil {
		return streamPredicate(m[1], m[2] == "!", m[3], values)
	}

	if body, ok := strings.CutPrefix(text, "stdout-json~/"); ok {
		body, ok = strings.CutSuffix(body, "/")
		if !ok {
			return nil, errors.New("no closing slash")
		}

		return assertion(fill(body, values))
	}

	if body, ok := strings.CutPrefix(text, "stdout_json."); ok {
		return fieldPredicate(body, values)
	}

	if text == "stdout_empty" {
		return func(r result) error {
			if r.stdout != "" {
				return errors.New("stdout is not empty")
			}

			return nil
		}, nil
	}

	if v, ok := strings.CutPrefix(text, "exit="); ok {
		want, err := strconv.Atoi(v)
		if err != nil {
			return nil, errors.New("exit wants a number")
		}

		return func(r result) error {
			if r.exit != want {
				return fmt.Errorf("exit is %d", r.exit)
			}

			return nil
		}, nil
	}

	if v, ok := strings.CutPrefix(text, "duration_lt="); ok {
		limit, err := time.ParseDuration(v)
		if err != nil {
			return nil, errors.New("duration_lt wants a duration such as 5s")
		}

		return func(r result) error {
			if r.duration >= limit {
				return fmt.Errorf("duration is %s", r.duration.Round(time.Millisecond))
			}

			return nil
		}, nil
	}

	return nil, errors.New("unknown predicate")
}

func fill(s string, values map[string]string) string {
	out, _ := substitute(s, values, nil)
	return out
}

// compile fills the placeholders with quoted values. An unfilled placeholder compiles as literal text.
func compile(pattern string, values map[string]string) (*regexp.Regexp, error) {
	filled, _ := substitute(pattern, values, regexp.QuoteMeta)
	filled = fixtureRe.ReplaceAllStringFunc(filled, regexp.QuoteMeta)

	re, err := regexp.Compile(filled)
	if err != nil {
		return nil, fmt.Errorf("invalid regex: %w", err)
	}

	return re, nil
}

// matchLine reports whether re matches one line of s. A match never spans lines.
func matchLine(re *regexp.Regexp, s string) bool {
	for line := range strings.Lines(s) {
		if re.MatchString(strings.TrimRight(line, "\r\n")) {
			return true
		}
	}

	return false
}

func streamPredicate(stream string, negate bool, pattern string, values map[string]string) (func(result) error, error) {
	re, err := compile(pattern, values)
	if err != nil {
		return nil, err
	}

	return func(r result) error {
		text := r.stdout
		if stream == streamStderr {
			text = r.stderr
		}

		switch matched := matchLine(re, text); {
		case matched && negate:
			return fmt.Errorf("%s has a line that matches", stream)
		case !matched && !negate:
			return fmt.Errorf("%s has no line that matches", stream)
		default:
			return nil
		}
	}, nil
}

// fieldPredicate parses "<path>:exists", "<path>:len=N", "<path>=V", "<path>!=V" and "<path>~/re/".
func fieldPredicate(body string, values map[string]string) (func(result) error, error) {
	path, op := cutPath(body)
	if len(path) == 0 {
		return nil, errors.New("no path")
	}

	if op == ":exists" {
		return onField(path, func(_ any, found bool) error {
			if !found {
				return errors.New("the field does not exist")
			}

			return nil
		}), nil
	}

	if v, ok := strings.CutPrefix(op, ":len="); ok {
		return lengthCheck(path, v)
	}

	if v, ok := strings.CutPrefix(op, "~/"); ok {
		v, ok = strings.CutSuffix(v, "/")
		if !ok {
			return nil, errors.New("no closing slash")
		}

		re, err := compile(v, values)
		if err != nil {
			return nil, err
		}

		return onField(path, func(value any, _ bool) error {
			if !matchLine(re, fieldText(value)) {
				return fmt.Errorf("the field is %q", fieldText(value))
			}

			return nil
		}), nil
	}

	negate := strings.HasPrefix(op, "!=")

	want, ok := strings.CutPrefix(strings.TrimPrefix(op, "!"), "=")
	if !ok {
		return nil, errors.New("unknown operator")
	}

	want = fill(want, values)

	return onField(path, func(value any, _ bool) error {
		if equalText(fieldText(value), want) == negate {
			return fmt.Errorf("the field is %q", fieldText(value))
		}

		return nil
	}), nil
}

// cutPath splits a dotted path from the operator after it. A quoted segment can hold dots.
func cutPath(s string) (path []string, op string) {
	for s != "" {
		if strings.HasPrefix(s, `"`) {
			end := strings.Index(s[1:], `"`)
			if end < 0 {
				return nil, s
			}

			path = append(path, s[1:end+1])
			s = s[end+2:]
		} else {
			end := strings.IndexAny(s, `.:=!~`)
			if end < 0 {
				end = len(s)
			}

			if end == 0 {
				return path, s
			}

			path = append(path, s[:end])
			s = s[end:]
		}

		if !strings.HasPrefix(s, ".") {
			return path, s
		}

		s = s[1:]
	}

	return path, ""
}

// jqPath parses a jq-style path such as `.data.items[0].name`.
func jqPath(s string) ([]string, error) {
	s = strings.ReplaceAll(s, `\.`, ".")
	s = jqIndexRe.ReplaceAllString(s, ".$1")

	path, rest := cutPath(strings.TrimPrefix(s, "."))
	if len(path) == 0 || rest != "" {
		return nil, fmt.Errorf("invalid path %q", s)
	}

	return path, nil
}

func decodeJSON(s string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()

	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}

	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("more than one JSON value")
	}

	return v, nil
}

func lookup(v any, path []string) (any, bool) {
	for _, key := range path {
		switch node := v.(type) {
		case map[string]any:
			child, ok := node[key]
			if !ok {
				return nil, false
			}

			v = child
		case []any:
			i, err := strconv.Atoi(key)
			if err != nil || i < 0 || i >= len(node) {
				return nil, false
			}

			v = node[i]
		default:
			return nil, false
		}
	}

	return v, true
}

// onField runs check on the field at path of the JSON stdout. A missing field has the value nil.
func onField(path []string, check func(value any, found bool) error) func(result) error {
	return func(r result) error {
		doc, err := decodeJSON(r.stdout)
		if err != nil {
			return fmt.Errorf("stdout: %w", err)
		}

		value, found := lookup(doc, path)

		return check(value, found)
	}
}

func lengthCheck(path []string, want string) (func(result) error, error) {
	n, err := strconv.Atoi(want)
	if err != nil {
		return nil, errors.New("the length must be a number")
	}

	return onField(path, func(value any, _ bool) error {
		items, ok := value.([]any)
		if !ok {
			return errors.New("the field is not an array")
		}

		if len(items) != n {
			return fmt.Errorf("the length is %d", len(items))
		}

		return nil
	}), nil
}

// fieldText is a string as it is, and any other value as compact JSON.
func fieldText(v any) string {
	if s, ok := v.(string); ok {
		return s
	}

	var buf bytes.Buffer

	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)

	if err := enc.Encode(v); err != nil {
		return fmt.Sprint(v)
	}

	return strings.TrimSpace(buf.String())
}

// equalText compares as numbers when both sides are numbers, else as text.
func equalText(a, b string) bool {
	if a == b {
		return true
	}

	x, errX := strconv.ParseFloat(a, 64)
	y, errY := strconv.ParseFloat(b, 64)

	return errX == nil && errY == nil && x == y
}

// assertion parses the body of a stdout-json predicate.
func assertion(body string) (func(result) error, error) {
	if m := assertEveryRe.FindStringSubmatch(body); m != nil {
		return everyItem(m[1], m[2], m[3])
	}

	if m := assertIsRe.FindStringSubmatch(body); m != nil {
		return withPath(m[1], func(value any) error {
			if got := jsonType(value); got != m[2] {
				return fmt.Errorf("the type is %s", got)
			}

			return nil
		})
	}

	if m := assertLengthRe.FindStringSubmatch(body); m != nil {
		path, err := jqPath(m[1])
		if err != nil {
			return nil, err
		}

		return lengthCheck(path, m[2])
	}

	if m := assertTextRe.FindStringSubmatch(body); m != nil {
		return withPath(m[1], func(value any) error {
			if s, ok := value.(string); !ok || !strings.Contains(s, m[2]) {
				return fmt.Errorf("the value is %s", fieldText(value))
			}

			return nil
		})
	}

	if m := assertValueRe.FindStringSubmatch(body); m != nil {
		check, err := valueCheck(m[2], m[3])
		if err != nil {
			return nil, err
		}

		return withPath(m[1], check)
	}

	return nil, errors.New("unknown assertion")
}

func withPath(jq string, check func(any) error) (func(result) error, error) {
	path, err := jqPath(jq)
	if err != nil {
		return nil, err
	}

	return onField(path, func(value any, _ bool) error { return check(value) }), nil
}

// valueCheck compares a value with a JSON literal (==) or with each item of a JSON array (in).
func valueCheck(op, literal string) (func(any) error, error) {
	want, err := decodeJSON(literal)
	if err != nil {
		return nil, fmt.Errorf("literal %s: %w", literal, err)
	}

	allowed := []any{want}

	if op == "in" {
		items, ok := want.([]any)
		if !ok {
			return nil, errors.New("in wants a JSON array")
		}

		allowed = items
	}

	return func(value any) error {
		for _, a := range allowed {
			if jsonType(a) == jsonType(value) && equalText(fieldText(a), fieldText(value)) {
				return nil
			}
		}

		return fmt.Errorf("the value is %s", fieldText(value))
	}, nil
}

func everyItem(field, op, literal string) (func(result) error, error) {
	path, err := jqPath(field)
	if err != nil {
		return nil, err
	}

	check, err := valueCheck(op, literal)
	if err != nil {
		return nil, err
	}

	return withPath(".data.items", func(value any) error {
		items, ok := value.([]any)
		if !ok {
			return errors.New(".data.items is not an array")
		}

		for i, item := range items {
			got, _ := lookup(item, path)
			if err := check(got); err != nil {
				return fmt.Errorf("item %d: %w", i, err)
			}
		}

		return nil
	})
}

func jsonType(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case json.Number:
		return "number"
	case string:
		return "string"
	case []any:
		return "array"
	default:
		return "object"
	}
}

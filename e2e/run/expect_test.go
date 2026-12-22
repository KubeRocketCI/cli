package main

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testJSON = `{"schemaVersion":"1","n":2,"none":null,"items":[{"name":"a","ok":true}],
"data":{"status":"OK","items":[{"v":{"sev":"HIGH"}},{"v":{"sev":"LOW"}}],
"labels":{"tekton.dev/run":"r-1"},"param":{"value":""}}}`

func TestPredicates(t *testing.T) {
	res := result{exit: 1, stdout: "Usage:\n  krci foo\n", stderr: "Error: a.b; more exist\n", duration: time.Second}
	values := map[string]string{"NAME": "a.b"}

	tests := []struct {
		expect string
		json   bool
		want   string
	}{
		{expect: "exit=1"},
		{expect: "exit=0", want: "exit is 1"},
		{expect: "duration_lt=2s"},
		{expect: "duration_lt=1s", want: "duration is 1s"},
		{expect: "stdout_empty", want: "stdout is not empty"},
		{expect: `stdout~/^Usage:$/; stdout~/^\s+krci foo$/`},
		{expect: `stdout~/Usage:\s+krci/`, want: "no line that matches"},
		{expect: "stdout!~/foo/", want: "has a line that matches"},
		{expect: "stderr!~/panic/"},
		{expect: "stderr~/a.b; more exist/; exit=1"},
		{expect: "stderr~/^Error: {{NAME}};/"},
		{expect: "stderr!~/^Error: aXb/"},
		{expect: "stdout_json.a:exists", want: "invalid JSON"},
		{json: true, expect: "stdout_json.schemaVersion=1; stdout_json.schemaVersion=1.0"},
		{json: true, expect: "stdout_json.none:exists; stdout_json.none=null"},
		{json: true, expect: "stdout_json.absent:exists", want: "does not exist"},
		{json: true, expect: "stdout_json.n!=2", want: `the field is "2"`},
		{json: true, expect: "stdout_json.n!=3; stdout_json.items:len=1; stdout_json.items.0.name=a"},
		{json: true, expect: "stdout_json.items:len=2", want: "the length is 1"},
		{json: true, expect: "stdout_json.n:len=2", want: "not an array"},
		{json: true, expect: "stdout_json.items.7.name:exists", want: "does not exist"},
		{json: true, expect: `stdout_json.data.labels."tekton.dev/run"~/^r-\d$/`},
		{json: true, expect: "stdout_json.data.status~/^NO/", want: `the field is "OK"`},
		{json: true, expect: "stdout_json.data.param.value="},
		{json: true, expect: "stdout-json~/.items[0].ok == true/; stdout-json~/.none == null/"},
		{json: true, expect: `stdout-json~/\.schemaVersion == 1/`, want: "the value is 1"},
		{json: true, expect: `stdout-json~/\.data\.status in ["OK","NONE"]/`},
		{json: true, expect: "stdout-json~/.data.items is array/; stdout-json~/.n is number/"},
		{json: true, expect: "stdout-json~/.data is array/", want: "the type is object"},
		{json: true, expect: "stdout-json~/.data.items length == 2/"},
		{json: true, expect: `stdout-json~/.data.status contains "K"/`},
		{json: true, expect: `stdout-json~/.n contains "2"/`, want: "the value is 2"},
		{json: true, expect: `stdout-json~/every item v.sev in ["HIGH","LOW"]/`},
		{json: true, expect: `stdout-json~/every item v.sev == "HIGH"/`, want: "item 1: the value is LOW"},
	}

	for _, tt := range tests {
		t.Run(tt.expect, func(t *testing.T) {
			r := res
			if tt.json {
				r.stdout = testJSON
			}

			preds, err := parseExpect(tt.expect, values)
			require.NoError(t, err)

			var failed error

			for _, p := range preds {
				if failed = p.check(r); failed != nil {
					break
				}
			}

			if tt.want == "" {
				assert.NoError(t, failed)
			} else {
				assert.ErrorContains(t, failed, tt.want)
			}
		})
	}
}

func TestParseExpectErrors(t *testing.T) {
	for _, expect := range []string{
		"", "exit=x", "duration_lt=5", "stdout~/(/", "stdout~/open", "stdout_json.=1", "stdout_json.a", "stdout_json.a:len=x",
		"stdout_json.a~/open", "stdout_json.a~/(/", `stdout_json."a=1`, "stdout-json~/open", "stdout-json~/.a likes 1/",
		"stdout-json~/.a == x/", "stdout-json~/.a in 1/", "stdout-json~/. is array/", "stdout-json~/every item a == x/",
	} {
		t.Run(expect, func(t *testing.T) {
			_, err := parseExpect(expect, nil)
			assert.Error(t, err)
		})
	}
}

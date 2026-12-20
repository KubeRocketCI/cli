package portal

import (
	"os"
	"strings"
	"testing"
)

// The docs tables name the Source run as <name>.
func TestRerunMessages_DocumentedInPipelinerunDocs(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile("../../docs/pipelinerun.md")
	if err != nil {
		t.Fatalf("read docs: %v", err)
	}

	_, section, ok := strings.Cut(string(raw), "## `pipelinerun rerun`")
	if !ok {
		t.Fatal("docs/pipelinerun.md has no `pipelinerun rerun` section")
	}

	section, _, _ = strings.Cut(section, "\n## ")

	check := func(label string, r reasonError) {
		t.Helper()

		if msg := r.err("<name>").Error(); !strings.Contains(section, "`"+msg+"`") {
			t.Errorf("%s: message not in the pipelinerun rerun section of docs/pipelinerun.md:\n%s", label, msg)
		}

		if r.hint == "" {
			return
		}

		if msg := r.apiErr("<Portal message>", "<name>").Error(); !strings.Contains(section, "`"+msg+"`") {
			t.Errorf("%s: message with the hint not in the pipelinerun rerun section of docs/pipelinerun.md:\n%s",
				label, msg)
		}
	}

	for reason, r := range rerunReasons {
		if !strings.Contains(section, "`"+reason+"`") {
			t.Errorf("reason %s not in the pipelinerun rerun section of docs/pipelinerun.md", reason)
		}

		check(reason, r)
	}

	check("rerun_superseded of a Build run", rerunSupersededOfBuildRun)
}

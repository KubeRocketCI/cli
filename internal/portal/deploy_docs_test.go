package portal

import (
	"os"
	"strings"
	"testing"
)

func TestDeployMessages_DocumentedInEnvDocs(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile("../../docs/env.md")
	if err != nil {
		t.Fatalf("read docs: %v", err)
	}

	_, section, ok := strings.Cut(string(raw), "## `env deploy`")
	if !ok {
		t.Fatal("docs/env.md has no `env deploy` section")
	}

	section, _, _ = strings.Cut(section, "\n## ")

	for reason, r := range deployReasons {
		if !strings.Contains(section, "`"+reason+"`") {
			t.Errorf("reason %s not in the env deploy section of docs/env.md", reason)
		}

		msg := r.err("<deployment>", "<env>").Error()
		if !strings.Contains(section, "`"+msg+"`") {
			t.Errorf("%s: message not in the env deploy section of docs/env.md:\n%s", reason, msg)
		}
	}
}

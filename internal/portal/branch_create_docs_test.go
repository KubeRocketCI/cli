package portal

import (
	"os"
	"strings"
	"testing"
)

func TestBranchCreateMessages_DocumentedInBranchDocs(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile("../../docs/branch.md")
	if err != nil {
		t.Fatalf("read docs: %v", err)
	}

	_, section, ok := strings.Cut(string(raw), "## `branch create`")
	if !ok {
		t.Fatal("docs/branch.md has no `branch create` section")
	}

	args := branchCreateArgs("my-app", "feature/login")

	for reason, r := range branchCreateReasons {
		if !strings.Contains(section, "`"+reason+"`") {
			t.Errorf("reason %s not in the branch create section of docs/branch.md", reason)
		}

		if msg := r.err(args...).Error(); !strings.Contains(section, "`"+msg+"`") {
			t.Errorf("reason %s: message not in the branch create section of docs/branch.md:\n%s", reason, msg)
		}

		if r.hint == "" {
			continue
		}

		if msg := r.apiErr("<message>", args...).Error(); !strings.Contains(section, "`"+msg+"`") {
			t.Errorf("reason %s: message with the hint not in the branch create section of docs/branch.md:\n%s",
				reason, msg)
		}
	}
}

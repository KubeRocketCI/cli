package portal

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestContractVersion_DocumentedInReadmeAndPipelinerunDocs(t *testing.T) {
	t.Parallel()

	want := "API contract " + specNode(t, readSpec(t), "info", "version").(string)

	for _, path := range []string{"../../README.md", "../../docs/pipelinerun.md"} {
		raw, err := os.ReadFile(path)
		require.NoError(t, err)

		if !strings.Contains(string(raw), want) {
			t.Errorf("%s does not name %q", path, want)
		}
	}
}

// TestPipelineRunStatuses_DocumentedInPipelinerunDocs pins the --status row
// of docs/pipelinerun.md to the status enum of the contract.
func TestPipelineRunStatuses_DocumentedInPipelinerunDocs(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile("../../docs/pipelinerun.md")
	if err != nil {
		t.Fatalf("read docs: %v", err)
	}

	if row := "`" + strings.Join(PipelineRunStatuses(), "`, `") + "`"; !strings.Contains(string(raw), row) {
		t.Errorf("status list not in docs/pipelinerun.md: %s", row)
	}
}

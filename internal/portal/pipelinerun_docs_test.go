package portal

import (
	"os"
	"strings"
	"testing"
)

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

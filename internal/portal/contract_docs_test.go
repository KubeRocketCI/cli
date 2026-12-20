package portal

import (
	"os"
	"strings"
	"testing"
)

// The docs show krci at API contract 2.4.1.
func TestContractVersionMessages_Documented(t *testing.T) {
	t.Parallel()

	for _, path := range []string{"../../docs/auth.md", "../../docs/json-schemas.md"} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read docs: %v", err)
		}

		for _, portal := range []string{"1.3.0", "3.0.0", "2.3.0", "", "v2.4"} {
			msg := checkContractVersion("2.4.1", portal).Error()
			if !strings.Contains(string(raw), "`"+msg+"`") {
				t.Errorf("message for portal %q not in %s:\n%s", portal, path, msg)
			}
		}
	}
}

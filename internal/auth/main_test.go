package auth

import (
	"os"
	"testing"
)

// TestMain unsets KRCI_TOKEN: the provider prefers it over the stored token,
// so a value exported in the shell changes the outcome of every test. A test
// that needs it sets it with t.Setenv.
func TestMain(m *testing.M) {
	if err := os.Unsetenv(envTokenVar); err != nil {
		panic(err)
	}

	os.Exit(m.Run())
}

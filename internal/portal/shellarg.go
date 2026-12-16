package portal

import "strings"

// shellArg makes s one POSIX shell word: a hint is pasted into a shell.
func shellArg(s string) string {
	if s != "" && strings.IndexFunc(s, notShellSafe) < 0 {
		return s
	}

	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func notShellSafe(r rune) bool {
	switch {
	case 'a' <= r && r <= 'z', 'A' <= r && r <= 'Z', '0' <= r && r <= '9':
		return false
	}

	return !strings.ContainsRune("._/@%+=:,-", r)
}

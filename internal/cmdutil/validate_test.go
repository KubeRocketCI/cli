package cmdutil

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateStringFlags(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{
			name: "valid string flags",
			args: []string{"--status", "succeeded", "--project", "my-app"},
		},
		{
			name: "no flags set",
			args: nil,
		},
		{
			name:    "long flag consumed as value",
			args:    []string{"--status", "--project", "my-app"},
			wantErr: "flag needs an argument: --status",
		},
		{
			name:    "short flag consumed as value",
			args:    []string{"--status", "-p", "my-app"},
			wantErr: "flag needs an argument: --status",
		},
		{
			name: "valid slice flags",
			args: []string{"--severity", "critical,high", "--param", "key=value"},
		},
		{
			name:    "string slice flag consumed a flag",
			args:    []string{"--severity", "--project", "my-app"},
			wantErr: "flag needs an argument: --severity",
		},
		{
			name:    "string array flag consumed a flag",
			args:    []string{"--param", "key=value", "--param", "--project"},
			wantErr: "flag needs an argument: --param",
		},
		{
			name: "free-text flag keeps a value that starts with a dash",
			args: []string{"--contains", "--force", "--project", "my-app"},
		},
		{
			name: "non-string flags ignored",
			args: []string{"--count", "5", "--verbose"},
		},
		{
			name: "unchanged string flag with default ignored",
			args: []string{"--count", "3"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := &cobra.Command{Use: "test", RunE: func(*cobra.Command, []string) error { return nil }}

			var status, project, contains string
			var severity, params []string
			var count int
			var verbose bool

			cmd.Flags().StringVar(&status, "status", "", "filter by status")
			cmd.Flags().StringVar(&project, "project", "", "filter by project")
			cmd.Flags().StringVar(&contains, "contains", "", "text to find")
			MarkFreeText(cmd.Flags(), "contains")
			cmd.Flags().StringSliceVar(&severity, "severity", nil, "filter by severity")
			cmd.Flags().StringArrayVar(&params, "param", nil, "parameter as key=value")
			cmd.Flags().IntVar(&count, "count", 0, "number of items")
			cmd.Flags().BoolVar(&verbose, "verbose", false, "verbose output")

			require.NoError(t, cmd.ParseFlags(tt.args))

			err := validateStringFlags(cmd)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Equal(t, tt.wantErr, err.Error())
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

func TestValidateNonEmptyFlag(t *testing.T) {
	t.Parallel()

	require.NoError(t, ValidateNonEmptyFlag("pr", false, ""), "a flag that is not set")
	require.NoError(t, ValidateNonEmptyFlag("pr", true, "123"))
	require.EqualError(t, ValidateNonEmptyFlag("pr", true, ""), "--pr requires a non-empty value")
	require.EqualError(t, ValidateNonEmptyFlag("branch", true, ""), "--branch requires a non-empty value")
}

func TestIsValidDNS1123Label(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want bool
	}{
		{"single char", "a", true},
		{"simple label", "payments-api", true},
		{"digits allowed", "service-123", true},
		{"63 chars at limit", strings.Repeat("a", 63), true},

		{"empty rejected", "", false},
		{"uppercase rejected", "UPPER", false},
		{"underscore rejected", "has_underscore", false},
		{"leading dash rejected", "-leading", false},
		{"trailing dash rejected", "trailing-", false},
		{"64 chars over limit", strings.Repeat("a", 64), false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsValidDNS1123Label(tc.in); got != tc.want {
				t.Errorf("IsValidDNS1123Label(%q) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

func TestValidateK8sName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		in      string
		wantErr string // empty = expect no error
	}{
		{"simple name", "my-app", ""},
		{"single char", "a", ""},
		{"digits allowed", "app-123", ""},
		{"63 chars ok", strings.Repeat("a", 63), ""},
		{"64 chars ok", strings.Repeat("a", 64), ""},
		{"253 chars ok", strings.Repeat("a", 253), ""},

		{"empty rejected", "", "must not be empty"},
		{"dot rejected", "my.app", "must be a valid DNS-1123 name: lowercase alphanumeric and '-', no dots"},
		{"uppercase rejected", "My-App", "must be a valid DNS-1123 name: lowercase alphanumeric and '-', no dots"},
		{"underscore rejected", "my_app", "must be a valid DNS-1123 name: lowercase alphanumeric and '-', no dots"},
		{"leading hyphen rejected", "-my-app", "must be a valid DNS-1123 name: lowercase alphanumeric and '-', no dots"},
		{"trailing hyphen rejected", "my-app-", "must be a valid DNS-1123 name: lowercase alphanumeric and '-', no dots"},
		{"254 chars rejected", strings.Repeat("a", 254), "must be at most 253 characters"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := ValidateK8sName("<project>", tc.in)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("expected no error, got: %v", err)
				}

				return
			}

			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}

			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error to contain %q, got: %v", tc.wantErr, err)
			}

			if !strings.HasPrefix(err.Error(), "<project>") {
				t.Fatalf("expected error to carry the placeholder, got: %v", err)
			}
		})
	}
}

func TestValidateDNSLabel(t *testing.T) {
	t.Parallel()

	const (
		shape  = "<env> is not a valid environment name: use lowercase letters, digits and '-', starting and ending with a letter or digit"
		length = "<env> is not a valid environment name: use at most 63 characters"
	)

	tests := []struct {
		name    string
		in      string
		wantErr string // empty = expect no error
	}{
		{"simple name", "my-pipeline", ""},
		{"single char", "a", ""},
		{"63 chars ok", strings.Repeat("a", 63), ""},

		{"empty rejected", "", "<env> must not be empty"},
		{"dot rejected", "qa.1", shape},
		{"uppercase rejected", "Dev", shape},
		{"underscore rejected", "my_env", shape},
		{"trailing hyphen rejected", "dev-", shape},
		{"64 chars rejected", strings.Repeat("a", 64), length},
		{"64 chars with a bad shape rejected on shape", strings.Repeat("A", 64), shape},
		{"32 two-byte letters rejected on shape", strings.Repeat("д", 32), shape},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := ValidateDNSLabel("<env>", "environment name", tc.in)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("expected no error, got: %v", err)
				}

				return
			}

			if err == nil || err.Error() != tc.wantErr {
				t.Fatalf("error = %v, want %q", err, tc.wantErr)
			}

			for _, jargon := range []string{"DNS", "label"} {
				if strings.Contains(err.Error(), jargon) {
					t.Errorf("error %q names %q", err, jargon)
				}
			}
		})
	}
}

func TestValidateK8sSubdomain(t *testing.T) {
	t.Parallel()

	const shape = "must be a valid DNS-1123 name: lowercase alphanumeric, '-' and '.'"

	tests := []struct {
		name    string
		in      string
		wantErr string // empty = expect no error
	}{
		{"simple name", "my-app-6c9f7d9b8-x2x9k", ""},
		{"dots allowed", "my.app-6c9f7d9b8-x2x9k", ""},
		{"253 chars ok", strings.Repeat("a", 253), ""},

		{"empty rejected", "", "must not be empty"},
		{"uppercase rejected", "My-App", shape},
		{"kind prefix rejected", "pod/my-app", shape},
		{"leading dot rejected", ".my-app", shape},
		{"empty label rejected", "my..app", shape},
		{"label with a trailing hyphen rejected", "my-.app", shape},
		{"254 chars rejected", strings.Repeat("a", 254), "must be at most 253 characters"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := ValidateK8sSubdomain("--pod", tc.in)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("expected no error, got: %v", err)
				}

				return
			}

			if err == nil || !strings.Contains(err.Error(), tc.wantErr) || !strings.HasPrefix(err.Error(), "--pod") {
				t.Fatalf("expected an error for --pod containing %q, got: %v", tc.wantErr, err)
			}
		})
	}
}

func TestValidatePathSegment(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		in      string
		wantErr string
	}{
		"Git branch name with slashes":   {in: "feature/team/x"},
		"uppercase and underscore":       {in: "My_Env"},
		"254 characters, the API checks": {in: strings.Repeat("é", 254)},
		"empty":                          {in: "", wantErr: "<branch> must not be empty"},
		"dot":                            {in: ".", wantErr: `<branch> must not be "." or ".."`},
		"dot dot":                        {in: "..", wantErr: `<branch> must not be "." or ".."`},
		"dot segment inside is allowed":  {in: "a/../b"},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := ValidatePathSegment("<branch>", tc.in)
			if tc.wantErr == "" {
				require.NoError(t, err)

				return
			}

			require.EqualError(t, err, tc.wantErr)
		})
	}
}

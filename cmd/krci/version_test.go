package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/KubeRocketCI/cli/internal/auth"
	"github.com/KubeRocketCI/cli/internal/portal"
)

const versionToken = "opaque-token"

func configPortal(t *testing.T, contractField string) string {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/v1/config" {
			http.NotFound(w, r)

			return
		}

		w.Header().Set("Content-Type", "application/json")

		if r.Header.Get("Authorization") != "Bearer "+versionToken {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":"UNAUTHORIZED","message":"no token"}}`))

			return
		}

		_, _ = w.Write([]byte(`{"clusterName":"in-cluster","defaultNamespace":"krci"` + contractField + `}`))
	}))
	t.Cleanup(srv.Close)

	return srv.URL
}

func silentPortal(t *testing.T) string {
	t.Helper()

	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()

	return srv.URL
}

func runVersion(t *testing.T, ctx context.Context, args ...string) (int, string, string) {
	t.Helper()

	var out, errb bytes.Buffer

	code := runWith(ctx, append([]string{"version"}, args...), newFactory(&out, &errb))

	return code, out.String(), errb.String()
}

func TestVersion_Contracts(t *testing.T) {
	tests := []struct {
		name       string
		portal     func(t *testing.T) string
		token      string
		wantPortal string
		wantJSON   string
	}{
		{
			name:       "portal with a contract",
			portal:     func(t *testing.T) string { return configPortal(t, `,"contractVersion":"4.11.2"`) },
			token:      versionToken,
			wantPortal: "portal API contract: 4.11.2\n",
			wantJSON:   `"portalContractVersion":"4.11.2","portalContractError":null`,
		},
		{
			name:       "portal without a contract",
			portal:     func(t *testing.T) string { return configPortal(t, "") },
			token:      versionToken,
			wantPortal: "portal API contract: unknown (the portal reports no API contract version)\n",
			wantJSON:   `"portalContractVersion":null,"portalContractError":"the portal reports no API contract version"`,
		},
		{
			name:   "portal with a malformed contract",
			portal: func(t *testing.T) string { return configPortal(t, `,"contractVersion":"v4\u001b[31m"`) },
			token:  versionToken,
			wantPortal: "portal API contract: unknown (the portal reports an API contract version " +
				"that is not in the form major.minor.patch)\n",
			wantJSON: `"portalContractVersion":null,"portalContractError":"the portal reports an API contract ` +
				`version that is not in the form major.minor.patch"`,
		},
		{
			name:       "no portal URL",
			portal:     func(*testing.T) string { return "" },
			token:      versionToken,
			wantPortal: "portal API contract: unknown (no portal URL configured)\n",
			wantJSON:   `"portalContractVersion":null,"portalContractError":"no portal URL configured"`,
		},
		{
			name:       "not signed in",
			portal:     silentPortal,
			wantPortal: "portal API contract: unknown (not authenticated: run 'krci auth login')\n",
			wantJSON: `"portalContractVersion":null,` +
				`"portalContractError":"not authenticated: run 'krci auth login'"`,
		},
		{
			name:       "rejected token",
			portal:     func(t *testing.T) string { return configPortal(t, "") },
			token:      "stale",
			wantPortal: "portal API contract: unknown (the portal rejected the token)\n",
			wantJSON:   `"portalContractVersion":null,"portalContractError":"the portal rejected the token"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolatedConfigDir(t)
			t.Setenv("KRCI_PORTAL_URL", tt.portal(t))
			t.Setenv("KRCI_TOKEN", tt.token)

			code, out, errOut := runVersion(t, context.Background())
			require.Zero(t, code, errOut)
			assert.Empty(t, errOut)
			assert.Equal(t, "krci version dev (commit: none, built: unknown)\n"+
				"krci API contract: "+portal.ContractVersion()+"\n"+tt.wantPortal, out)

			code, out, errOut = runVersion(t, context.Background(), "-o", "json")
			require.Zero(t, code, errOut)
			assert.Empty(t, errOut)
			assert.JSONEq(t, `{"schemaVersion":"1","data":{"version":"dev","commit":"none","built":"unknown",`+
				`"contractVersion":"`+portal.ContractVersion()+`",`+tt.wantJSON+`}}`, out)
		})
	}
}

func TestVersion_PortalDoesNotAnswer(t *testing.T) {
	isolatedConfigDir(t)
	t.Setenv("KRCI_PORTAL_URL", silentPortal(t))
	t.Setenv("KRCI_TOKEN", versionToken)

	code, out, errOut := runVersion(t, context.Background())

	require.Zero(t, code, errOut)
	assert.Empty(t, errOut)

	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	require.Len(t, lines, 3, out)
	assert.True(t, strings.HasPrefix(lines[2], "portal API contract: unknown (requesting cluster config: "), out)
}

func TestVersion_DoesNotSendTheTokenOverPlainHTTP(t *testing.T) {
	isolatedConfigDir(t)
	t.Setenv("KRCI_PORTAL_URL", "http://portal.example.com")
	t.Setenv("KRCI_TOKEN", versionToken)

	code, out, errOut := runVersion(t, context.Background())

	require.Zero(t, code, errOut)
	assert.Contains(t, out, "portal API contract: unknown (invalid portal URL: must use https")
}

func TestVersion_UnreadableConfigKeepsExitZero(t *testing.T) {
	writeConfigFile(t, isolatedConfigDir(t), "portal-url: [a, b]\n")

	code, out, errOut := runVersion(t, context.Background())

	require.Zero(t, code, errOut)
	assert.Contains(t, out, "portal API contract: unknown (loading config: ")
}

func TestVersion_Interrupted(t *testing.T) {
	isolatedConfigDir(t)

	ctx, cancel := context.WithCancel(t.Context())

	var calls atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		cancel()
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	t.Setenv("KRCI_PORTAL_URL", srv.URL)
	t.Setenv("KRCI_TOKEN", versionToken)

	code, out, errOut := runVersion(t, ctx)

	assert.Equal(t, 130, code)
	assert.Empty(t, out)
	assert.Empty(t, errOut)
	assert.Equal(t, int32(1), calls.Load())
}

func TestVersion_UnknownOutputFormat(t *testing.T) {
	isolatedConfigDir(t)

	code, out, errOut := runVersion(t, context.Background(), "-o", "yaml")

	assert.Equal(t, 1, code)
	assert.Empty(t, out)
	assert.Equal(t, "Error: unknown output format: yaml (use 'json' or 'table')\n", errOut)
}

func TestVersion_TokenErrors(t *testing.T) {
	tests := map[string]struct {
		err  error
		want string
	}{
		"expired session": {
			err:  auth.ErrTokenExpired,
			want: "session expired: run 'krci auth login'",
		},
		"refresh that could not run keeps its cause": {
			err:  fmt.Errorf("%w: %w", auth.ErrRefreshFailed, errors.New("OIDC discovery: connection refused")),
			want: "token refresh failed: OIDC discovery: connection refused",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			isolatedConfigDir(t)

			var out, errb bytes.Buffer

			f := newFactory(&out, &errb)
			f.PortalContract = func(context.Context) (string, error) { return "", tt.err }

			require.Zero(t, runWith(context.Background(), []string{"version"}, f), errb.String())
			assert.Contains(t, out.String(), "portal API contract: unknown ("+tt.want+")\n")
		})
	}
}

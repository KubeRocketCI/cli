package portal

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestContractVersion_IsInfoVersionOfTheContractCopy(t *testing.T) {
	t.Parallel()

	assert.Equal(t, specNode(t, readSpec(t), "info", "version"), ContractVersion())

	_, _, ok := parseContract(ContractVersion())
	assert.True(t, ok, "info.version %q of the contract copy is not major.minor.patch", ContractVersion())
}

func TestContractCopy_ConfigAnswerHasContractVersion(t *testing.T) {
	t.Parallel()

	const fail = "the contract copy has no required string contractVersion in the 200 answer of GET /v1/config: " +
		"regenerate from a Portal commit with EPMDEDP-17796"

	spec := readSpec(t)
	schema := response200(t, spec, "/v1/config", "get")

	if ref, ok := schema["$ref"].(string); ok {
		name, found := strings.CutPrefix(ref, "#/components/schemas/")
		require.True(t, found, "unexpected $ref %q", ref)

		schema = specNode(t, spec, "components", "schemas", name).(map[string]any)
	}

	props, _ := schema["properties"].(map[string]any)
	prop, _ := props["contractVersion"].(map[string]any)
	required, _ := schema["required"].([]any)

	if prop["type"] != "string" || !slices.Contains(required, any("contractVersion")) {
		t.Fatal(fail)
	}
}

func TestCheckContractVersion(t *testing.T) {
	t.Parallel()

	const own = "5.4.3"

	const (
		older = "portal API contract 4.9.9 does not match krci API contract 5.4.3; " +
			"upgrade the portal to API contract 5.x, or use a krci release for API contract 4.x"
		newer = "portal API contract 6.0.0 does not match krci API contract 5.4.3; " +
			"upgrade krci to a release for API contract 6.x"
		none = "portal reports no API contract version; " +
			"krci API contract 5.4.3 needs a portal with API contract 5.x; upgrade the portal"
		malformed = "portal reports an API contract version that is not in the form major.minor.patch; " +
			"krci API contract 5.4.3 needs a portal with API contract 5.x; " +
			"upgrade the portal or krci to one major API contract version"
	)

	minorBelow := func(portal string) string {
		return "portal API contract " + portal + " is older than krci API contract 5.4.3; " +
			"upgrade the portal to API contract 5.4.0 or later"
	}

	tests := []struct {
		portal string
		want   string
	}{
		{portal: "5.4.3"},
		{portal: "5.4.0"},
		{portal: "5.4.2"},
		{portal: "5.5.0"},
		{portal: "5.12.40"},
		{portal: "5.3.9", want: minorBelow("5.3.9")},
		{portal: "5.0.0", want: minorBelow("5.0.0")},
		{portal: "4.9.9", want: older},
		{portal: "6.0.0", want: newer},
		{portal: "", want: none},
		{portal: "5.4", want: malformed},
		{portal: "v5.4.3", want: malformed},
		{portal: "05.4.3", want: malformed},
		{portal: "+5.4.3", want: malformed},
		{portal: "5.4.3-rc.1", want: malformed},
		{portal: " 5.4.3", want: malformed},
		{portal: "99999999999999999999.0.0", want: malformed},
		{portal: "5.99999999999999999999.0", want: malformed},
		{portal: strings.Repeat("\x1b[31m", 100), want: malformed},
	}

	for _, tt := range tests {
		t.Run(strconv.Quote(tt.portal), func(t *testing.T) {
			t.Parallel()

			err := checkContractVersion(own, tt.portal)
			if tt.want == "" {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, ErrContractVersion)
			assert.Equal(t, tt.want, err.Error())
		})
	}
}

func TestContractLabel_NamesOnlyPublishedReleases(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "API contract 4.x", contractLabel(4))
}

func TestCheckContractVersion_InvalidOwnVersion(t *testing.T) {
	t.Parallel()

	err := checkContractVersion("", "2.0.0")
	require.ErrorIs(t, err, ErrContractVersion)
	assert.EqualError(t, err, `krci has no valid API contract version ""`)
}

func otherMinor(t *testing.T, delta int) string {
	t.Helper()

	major, minor, ok := parseContract(ContractVersion())
	require.True(t, ok)
	require.GreaterOrEqual(t, minor+delta, 0)

	return fmt.Sprintf("%d.%d.0", major, minor+delta)
}

func otherMajor(t *testing.T, delta int) string {
	t.Helper()

	major, _, ok := strings.Cut(ContractVersion(), ".")
	require.True(t, ok)

	n, err := strconv.Atoi(major)
	require.NoError(t, err)

	return fmt.Sprintf("%d.0.0", n+delta)
}

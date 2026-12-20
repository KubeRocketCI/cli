package portal

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"sync"
)

//go:embed openapi/spec.json
var contractDocument []byte

var contractVersion = sync.OnceValue(func() string {
	var doc struct {
		Info struct {
			Version string `json:"version"`
		} `json:"info"`
	}

	if err := json.Unmarshal(contractDocument, &doc); err != nil {
		return ""
	}

	return doc.Info.Version
})

func ContractVersion() string {
	return contractVersion()
}

var semver = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func parseContract(v string) (major, minor int, ok bool) {
	m := semver.FindStringSubmatch(v)
	if m == nil {
		return 0, 0, false
	}

	major, errMajor := strconv.Atoi(m[1])
	minor, errMinor := strconv.Atoi(m[2])

	return major, minor, errMajor == nil && errMinor == nil
}

// portalReleases maps an API contract major version to the first portal releases that serve it.
var portalReleases = map[int]string{
	4: "KubeRocketCI 3.17.1 or later, krci-portal 0.12.0 or later",
}

// contractLabel returns "API contract <major>.x", followed by the portal releases when known.
func contractLabel(major int) string {
	if releases, ok := portalReleases[major]; ok {
		return fmt.Sprintf("API contract %d.x (%s)", major, releases)
	}

	return fmt.Sprintf("API contract %d.x", major)
}

// checkContractVersion ignores the patch version. It does not echo a portal
// value that is not major.minor.patch.
func checkContractVersion(own, portal string) error {
	ownMajor, ownMinor, ok := parseContract(own)
	if !ok {
		return newRichErr(fmt.Sprintf("krci has no valid API contract version %q", own), ErrContractVersion)
	}

	need := fmt.Sprintf("krci API contract %s needs a portal with %s", own, contractLabel(ownMajor))

	if portal == "" {
		return newRichErr("portal reports no API contract version; "+need+"; upgrade the portal",
			ErrContractVersion)
	}

	portalMajor, portalMinor, ok := parseContract(portal)

	switch {
	case !ok:
		return newRichErr("portal reports an API contract version that is not in the form major.minor.patch; "+
			need+"; upgrade the portal or krci to one major API contract version", ErrContractVersion)
	case portalMajor < ownMajor:
		return newRichErr(fmt.Sprintf(
			"portal API contract %s does not match krci API contract %s; "+
				"upgrade the portal to %s, or use a krci release for API contract %d.x",
			portal, own, contractLabel(ownMajor), portalMajor), ErrContractVersion)
	case portalMajor > ownMajor:
		return newRichErr(fmt.Sprintf(
			"portal API contract %s does not match krci API contract %s; "+
				"upgrade krci to a release for API contract %d.x",
			portal, own, portalMajor), ErrContractVersion)
	case portalMinor < ownMinor:
		return newRichErr(fmt.Sprintf(
			"portal API contract %s is older than krci API contract %s; "+
				"upgrade the portal to API contract %d.%d.0 or later",
			portal, own, ownMajor, ownMinor), ErrContractVersion)
	default:
		return nil
	}
}

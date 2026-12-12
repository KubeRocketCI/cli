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

func contractMajor(v string) (major int, ok bool) {
	m := semver.FindStringSubmatch(v)
	if m == nil {
		return 0, false
	}

	major, err := strconv.Atoi(m[1])

	return major, err == nil
}

// checkContractVersion does not echo a portal value that is not major.minor.patch.
func checkContractVersion(own, portal string) error {
	ownMajor, ok := contractMajor(own)
	if !ok {
		return newRichErr(fmt.Sprintf("krci has no valid API contract version %q", own), ErrContractVersion)
	}

	need := fmt.Sprintf("krci API contract %s needs a portal with API contract %d.x", own, ownMajor)

	if portal == "" {
		return newRichErr("portal reports no API contract version; "+need+"; upgrade the portal",
			ErrContractVersion)
	}

	portalMajor, ok := contractMajor(portal)

	switch {
	case !ok:
		return newRichErr("portal reports an API contract version that is not in the form major.minor.patch; "+
			need+"; upgrade the portal or krci to one major API contract version", ErrContractVersion)
	case portalMajor < ownMajor:
		return newRichErr(fmt.Sprintf(
			"portal API contract %s does not match krci API contract %s; "+
				"upgrade the portal to API contract %d.x, or use a krci release for API contract %d.x",
			portal, own, ownMajor, portalMajor), ErrContractVersion)
	case portalMajor > ownMajor:
		return newRichErr(fmt.Sprintf(
			"portal API contract %s does not match krci API contract %s; "+
				"upgrade krci to a release for API contract %d.x",
			portal, own, portalMajor), ErrContractVersion)
	default:
		return nil
	}
}

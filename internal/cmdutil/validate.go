package cmdutil

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const freeTextAnnotation = "krci_free_text"

// MarkFreeText exempts the named flag of fs from validateStringFlags: its
// value can start with "-", such as a log text to find. The flag must exist.
func MarkFreeText(fs *pflag.FlagSet, name string) {
	if err := fs.SetAnnotation(name, freeTextAnnotation, []string{"true"}); err != nil {
		panic(err)
	}
}

// validateStringFlags rejects a set string, stringSlice or stringArray flag
// with a value starting with "-": pflag reads "--status --pr 53" as
// status="--pr". A flag marked with MarkFreeText is exempt.
func validateStringFlags(cmd *cobra.Command) error {
	var errFlag string

	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		if errFlag != "" || !f.Changed || len(f.Annotations[freeTextAnnotation]) > 0 {
			return
		}

		var values []string

		switch f.Value.Type() {
		case "string":
			values = []string{f.Value.String()}
		case "stringSlice", "stringArray":
			if sv, ok := f.Value.(pflag.SliceValue); ok {
				values = sv.GetSlice()
			}
		}

		for _, v := range values {
			if strings.HasPrefix(v, "-") {
				errFlag = f.Name

				return
			}
		}
	})

	if errFlag != "" {
		return fmt.Errorf("flag needs an argument: --%s", errFlag)
	}

	return nil
}

// ValidateNonEmptyFlag rejects a flag that was explicitly supplied with an
// empty value. changed is true when the flag was set on the command line.
func ValidateNonEmptyFlag(name string, changed bool, value string) error {
	if changed && value == "" {
		return fmt.Errorf("--%s requires a non-empty value", name)
	}

	return nil
}

const (
	dns1123LabelMaxLength     = 63
	DNS1123SubdomainMaxLength = 253
)

const k8sLabelPattern = `[a-z0-9]([a-z0-9-]*[a-z0-9])?`

// K8sNamePattern is the portal's tektonInputSchemas.k8sName shape: lowercase
// alphanumerics and '-', no dots, start/end alphanumeric. Length is bounded
// separately.
const K8sNamePattern = `^` + k8sLabelPattern + `$`

var k8sNameRegexp = regexp.MustCompile(K8sNamePattern)

// k8sSubdomainRegexp is the portal's k8sResourceNamePattern, the DNS-1123
// subdomain Kubernetes requires of any object name: k8sLabelPattern labels
// joined by dots.
var k8sSubdomainRegexp = regexp.MustCompile(`^` + k8sLabelPattern + `(\.` + k8sLabelPattern + `)*$`)

type nameRule struct {
	shape  *regexp.Regexp
	maxLen int
}

type nameProblem int

const (
	nameOK nameProblem = iota
	nameEmpty
	nameShape
	nameLength
)

var (
	dnsLabelRule     = nameRule{k8sNameRegexp, dns1123LabelMaxLength}
	k8sNameRule      = nameRule{k8sNameRegexp, DNS1123SubdomainMaxLength}
	k8sSubdomainRule = nameRule{k8sSubdomainRegexp, DNS1123SubdomainMaxLength}
)

// The shape check precedes the length check: the shapes are ASCII-only, so len
// then counts characters.
func (r nameRule) problem(value string) nameProblem {
	switch {
	case value == "":
		return nameEmpty
	case !r.shape.MatchString(value):
		return nameShape
	case len(value) > r.maxLen:
		return nameLength
	default:
		return nameOK
	}
}

func IsValidDNS1123Label(s string) bool {
	return dnsLabelRule.problem(s) == nameOK
}

// ValidateDNSLabel validates a name that becomes a label value or a Portal
// parameter bounded to 63 characters. noun names the value in the error, e.g.
// "deployment name"; the error does not name the Kubernetes rule.
func ValidateDNSLabel(placeholder, noun, value string) error {
	switch dnsLabelRule.problem(value) {
	case nameEmpty:
		return fmt.Errorf("%s must not be empty", placeholder)
	case nameShape:
		return fmt.Errorf("%s is not a valid %s: use lowercase letters, digits and '-', "+
			"starting and ending with a letter or digit", placeholder, noun)
	case nameLength:
		return fmt.Errorf("%s is not a valid %s: use at most %d characters", placeholder, noun, dns1123LabelMaxLength)
	default:
		return nil
	}
}

// ValidateK8sName validates a name the user types for an object the platform
// names. placeholder names the argument in the error, e.g. "<project>" or
// "--cluster".
func ValidateK8sName(placeholder, value string) error {
	return k8sNameRule.validateDNS1123(placeholder, value, "lowercase alphanumeric and '-', no dots")
}

// ValidateK8sSubdomain validates the name of an object the platform does not
// name, such as a pod: Kubernetes accepts dots in it, ValidateK8sName does
// not.
func ValidateK8sSubdomain(placeholder, value string) error {
	return k8sSubdomainRule.validateDNS1123(placeholder, value, "lowercase alphanumeric, '-' and '.'")
}

// ValidatePathSegment rejects "", "." and "..", which resolve to another route,
// in a path parameter with no pattern in the API. The client escapes every
// other character, "/" included; the API checks the length.
func ValidatePathSegment(placeholder, value string) error {
	switch value {
	case "":
		return fmt.Errorf("%s must not be empty", placeholder)
	case ".", "..":
		return fmt.Errorf(`%s must not be "." or ".."`, placeholder)
	default:
		return nil
	}
}

// validateDNS1123 reports a problem in Kubernetes terms. allowed names the
// characters of the shape.
func (r nameRule) validateDNS1123(placeholder, value, allowed string) error {
	switch r.problem(value) {
	case nameEmpty:
		return fmt.Errorf("%s must not be empty", placeholder)
	case nameShape:
		return fmt.Errorf("%s must be a valid DNS-1123 name: %s", placeholder, allowed)
	case nameLength:
		return fmt.Errorf("%s must be at most %d characters (DNS-1123)", placeholder, r.maxLen)
	default:
		return nil
	}
}

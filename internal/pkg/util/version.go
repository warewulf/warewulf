package util

import (
	"regexp"
	"strings"

	"github.com/hashicorp/go-version"
)

var (
	versionPattern *regexp.Regexp
)

func init() {
	versionPattern = regexp.MustCompile(`\d+\.\d+\.\d+(-[\d\.]+|)`)
}

func ParseVersion(versionString string) *version.Version {
	matches := versionPattern.FindAllString(versionString, -1)
	for _, match := range matches {
		if version_, err := version.NewVersion(strings.TrimSuffix(match, ".")); err == nil {
			return version_
		}
	}
	return nil
}

// HasVersionPrefix reports whether version begins with prefix, matching
// whole parts of the version: the prefix must be all of version, or be
// followed in version by "." or "-". For example, "5.14.0-427.3" matches
// "5.14.0-427.3.1" but not "5.14.0-427.31.1". A prefix that is empty or ends
// in "." or "-" matches as a plain string prefix.
func HasVersionPrefix(version, prefix string) bool {
	rest, ok := strings.CutPrefix(version, prefix)
	if !ok {
		return false
	}
	if rest == "" || prefix == "" || strings.HasSuffix(prefix, ".") || strings.HasSuffix(prefix, "-") {
		return true
	}
	return rest[0] == '.' || rest[0] == '-'
}

package narak

import (
	_ "embed"
	"strings"
)

//go:embed CHANGELOG.md
var changelog string

// Version returns the first numbered version in the embedded changelog.
func Version() string {
	for line := range strings.SplitSeq(changelog, "\n") {
		heading, ok := strings.CutPrefix(line, "## [")
		if !ok {
			continue
		}
		version, _, ok := strings.Cut(heading, "]")
		if ok && version != "Unreleased" {
			return version
		}
	}
	return "unknown"
}

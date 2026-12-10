package store

import "github.com/cruciblehq/spec/reference"

// Whether version has the same major and minor as candidate and is higher.
func isHigherOnLine(version string, candidate *reference.Version) bool {
	v, err := reference.ParseVersion(version)
	if err != nil || v.Major != candidate.Major || v.Minor != candidate.Minor {
		return false
	}
	c, ok := v.Compare(candidate)
	return ok && c > 0
}

// Whether version is higher than other by semantic version order.
//
// A version string that does not parse is never higher, and is always lower
// than one that does.
func isHigher(version, other string) bool {
	v, err := reference.ParseVersion(version)
	if err != nil {
		return false
	}
	o, err := reference.ParseVersion(other)
	if err != nil {
		return true
	}
	c, ok := v.Compare(o)
	return ok && c > 0
}

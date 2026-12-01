package update

import (
	"errors"
	"strconv"
	"strings"
)

// ErrBadVersion means the text is not MAJOR.MINOR.PATCH, with at most one leading v.
var ErrBadVersion = errors.New("номер версии не разбирается")

// ErrNothingToCompare means the embedded build has no version to compare.
var ErrNothingToCompare = errors.New("сравнивать не с чем")

// Version is a numeric MAJOR.MINOR.PATCH.
type Version struct {
	Major int
	Minor int
	Patch int
}

// String renders MAJOR.MINOR.PATCH: one formatter for the asset name and the window.
func (v Version) String() string {
	return strconv.Itoa(v.Major) + "." + strconv.Itoa(v.Minor) + "." + strconv.Itoa(v.Patch)
}

// Parse reads MAJOR.MINOR.PATCH. One leading v is ignored. Surrounding space is ignored.
func Parse(raw string) (Version, error) {
	s := strings.TrimSpace(raw)
	if rest, ok := strings.CutPrefix(s, "v"); ok {
		if rest == "" || strings.HasPrefix(rest, "v") {
			return Version{}, ErrBadVersion
		}
		s = rest
	}
	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return Version{}, ErrBadVersion
	}
	nums := [3]int{}
	for i, part := range parts {
		if part == "" {
			return Version{}, ErrBadVersion
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return Version{}, ErrBadVersion
			}
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			return Version{}, ErrBadVersion
		}
		nums[i] = n
	}
	return Version{Major: nums[0], Minor: nums[1], Patch: nums[2]}, nil
}

// NewerThan reports whether v is strictly newer than other.
func (v Version) NewerThan(other Version) bool {
	if v.Major != other.Major {
		return v.Major > other.Major
	}
	if v.Minor != other.Minor {
		return v.Minor > other.Minor
	}
	return v.Patch > other.Patch
}

// Embedded parses the version stamped into the build. Empty text is not
// comparable; the caller keeps its own display text for that case.
func Embedded(raw string) (Version, error) {
	if strings.TrimSpace(raw) == "" {
		return Version{}, ErrNothingToCompare
	}
	return Parse(raw)
}

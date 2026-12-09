// SPDX-License-Identifier: MIT
// Version: 1.0.0

package selfupdate

import (
	"fmt"
	"strconv"
	"strings"
)

// Version is a release version, major.minor.patch, with an optional
// pre-release suffix (1.2.0-rc.1), which sorts before the final release.
type Version struct {
	parts      [3]int
	prerelease string
}

// ParseVersion reads "1.2.3", "v1.2.3" or "1.2.3-rc.1".
func ParseVersion(text string) (Version, error) {
	core, prerelease, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(text), "v"), "-")
	fields := strings.Split(core, ".")
	if len(fields) != 3 {
		return Version{}, fmt.Errorf("%q is not a release version", text)
	}
	version := Version{prerelease: prerelease}
	for index, field := range fields {
		number, err := strconv.Atoi(field)
		if err != nil || number < 0 {
			return Version{}, fmt.Errorf("%q is not a release version", text)
		}
		version.parts[index] = number
	}
	return version, nil
}

// String is the version without a leading v.
func (version Version) String() string {
	text := fmt.Sprintf("%d.%d.%d", version.parts[0], version.parts[1], version.parts[2])
	if version.prerelease != "" {
		text += "-" + version.prerelease
	}
	return text
}

// Newer reports whether version is newer than other.
func (version Version) Newer(other Version) bool {
	for index := range version.parts {
		if version.parts[index] != other.parts[index] {
			return version.parts[index] > other.parts[index]
		}
	}
	if (version.prerelease == "") != (other.prerelease == "") {
		return version.prerelease == ""
	}
	return version.prerelease > other.prerelease
}

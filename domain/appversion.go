package domain

import (
	"fmt"
	"strconv"
	"strings"
)

type AppVersion struct{ major, minor, patch int }

func ParseAppVersion(text string) (AppVersion, error) {
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(text), "v"), ".")
	if len(parts) != 3 {
		return AppVersion{}, invalid("version", "a version is three numbers separated by dots")
	}
	var numbers [3]int
	for i, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 || part != strconv.Itoa(n) {
			return AppVersion{}, invalid("version", "a version is three plain numbers separated by dots")
		}
		numbers[i] = n
	}
	return AppVersion{numbers[0], numbers[1], numbers[2]}, nil
}

func (v AppVersion) Newer(than AppVersion) bool {
	if v.major != than.major {
		return v.major > than.major
	}
	if v.minor != than.minor {
		return v.minor > than.minor
	}
	return v.patch > than.patch
}

func (v AppVersion) String() string { return fmt.Sprintf("%d.%d.%d", v.major, v.minor, v.patch) }

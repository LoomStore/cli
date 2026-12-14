package version

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	versionPattern = regexp.MustCompile(`^[vV]?([0-9]+)(?:\.([0-9]+))?(?:\.([0-9]+))?(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$`)
	digits         = regexp.MustCompile(`^[0-9]+$`)
)

type Version struct {
	core [3]string
	pre  []string
}

func Parse(value string) (Version, error) {
	match := versionPattern.FindStringSubmatch(strings.TrimSpace(value))
	if match == nil {
		return Version{}, fmt.Errorf("unsupported version %q", value)
	}
	v := Version{core: [3]string{match[1], match[2], match[3]}}
	if match[4] != "" {
		v.pre = strings.Split(match[4], ".")
		for _, identifier := range v.pre {
			if digits.MatchString(identifier) && len(identifier) > 1 && identifier[0] == '0' {
				return Version{}, fmt.Errorf("unsupported version %q", value)
			}
		}
	}
	return v, nil
}

func CompareNumber(a, b string) int {
	a = strings.TrimLeft(a, "0")
	b = strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		return len(a) - len(b)
	}
	return strings.Compare(a, b)
}

func (v Version) Compare(other Version) int {
	for i, number := range v.core {
		if result := CompareNumber(number, other.core[i]); result != 0 {
			return result
		}
	}
	if len(v.pre) == 0 || len(other.pre) == 0 {
		return len(other.pre) - len(v.pre)
	}
	for i := 0; i < min(len(v.pre), len(other.pre)); i++ {
		a, b := v.pre[i], other.pre[i]
		numericA, numericB := digits.MatchString(a), digits.MatchString(b)
		result := strings.Compare(a, b)
		switch {
		case numericA && numericB:
			result = CompareNumber(a, b)
		case numericA:
			result = -1
		case numericB:
			result = 1
		}
		if result != 0 {
			return result
		}
	}
	return len(v.pre) - len(other.pre)
}

func IsNumber(value string) bool { return digits.MatchString(value) }

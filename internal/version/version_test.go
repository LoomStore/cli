package version

import (
	"fmt"
	"testing"
)

func TestVersionPrecedence(t *testing.T) {
	for _, test := range []struct {
		a, b string
		sign int
	}{
		{"v1.0", "1.0.0+build.2", 0},
		{"1.10.0", "1.9.9", 1},
		{"1.2.3-rc.2", "1.2.3-rc.10", -1},
		{"1.2.3-rc", "1.2.3-rc.1", -1},
		{"1.2.3-1", "1.2.3-alpha", -1},
		{"1.2.3", "1.2.3-rc.1", 1},
		{"18446744073709551616.0", "18446744073709551615.9", 1},
	} {
		t.Run(fmt.Sprintf("%s vs %s", test.a, test.b), func(t *testing.T) {
			a, aErr := Parse(test.a)
			b, bErr := Parse(test.b)
			result := a.Compare(b)
			if aErr != nil || bErr != nil || (result > 0) != (test.sign > 0) || (result < 0) != (test.sign < 0) {
				t.Fatalf("comparison = %d (%v, %v), want sign %d", result, aErr, bErr, test.sign)
			}
		})
	}
	if _, err := Parse("latest"); err == nil {
		t.Fatal("non-version accepted")
	}
}

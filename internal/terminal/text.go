package terminal

import (
	"strings"
	"unicode"
)

func PlainText(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return ' '
	}, value)
}

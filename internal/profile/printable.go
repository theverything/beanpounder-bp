package profile

import (
	"fmt"
	"strings"
	"unicode"
)

// Printable escapes control characters so text from a profile, which may come
// from someone else, cannot send escape sequences to the terminal.
func Printable(s string) string {
	if !strings.ContainsFunc(s, unicode.IsControl) {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		if unicode.IsControl(r) {
			fmt.Fprintf(&b, "\\x%02x", r)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

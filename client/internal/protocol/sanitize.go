package protocol

import (
	"strings"
	"unicode"
)

// Sanitize makes server text safe to render: invalid UTF-8 is replaced, tabs
// become spaces, and control and bidirectional formatting characters are
// removed so a misbehaving server cannot inject terminal escape sequences.
func Sanitize(s string) string {
	s = strings.ToValidUTF8(s, string(unicode.ReplacementChar))
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return ' '
		case unicode.IsControl(r), unicode.Is(unicode.Bidi_Control, r):
			return -1
		}
		return r
	}, s)
}

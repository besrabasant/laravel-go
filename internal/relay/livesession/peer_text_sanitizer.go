// SPDX-License-Identifier: MIT
// Version: 1.0.0

package livesession

import (
	"strings"
	"unicode"
)

// lineBreaks maps every line-break form to "\n", so a body cannot hide a
// line from the reader's view of where the untrusted block ends.
var lineBreaks = strings.NewReplacer("\r\n", "\n", "\r", "\n", " ", "\n", " ", "\n")

// markupEscapes escapes the characters that could open or close a tag in the
// session's own framing, such as </channel> or <system-reminder>.
var markupEscapes = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// sanitizePeerText normalises line breaks and removes invisible format
// characters (Unicode Cf, including bidi overrides and zero-width
// characters) and other control characters except newline and tab, so look-
// alike markers and hidden text cannot survive.
//
// Example: "a\r\nb​‮" becomes "a\nb".
func sanitizePeerText(text string) string {
	return strings.Map(dropInvisible, lineBreaks.Replace(text))
}

// escapePeerText sanitizes text and escapes markup, for a channel whose
// framing is itself tag-based.
//
// Example: "</channel>" becomes "&lt;/channel&gt;".
func escapePeerText(text string) string {
	return markupEscapes.Replace(sanitizePeerText(text))
}

// dropInvisible keeps newline and tab and removes control and format runes.
func dropInvisible(character rune) rune {
	if character == '\n' || character == '\t' {
		return character
	}
	if unicode.IsControl(character) || unicode.Is(unicode.Cf, character) {
		return -1
	}
	return character
}

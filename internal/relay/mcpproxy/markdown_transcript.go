// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import "strings"

// markdownTranscript renders one relay message for the user as Markdown: a
// bold heading naming the direction and party, then the exact text as a
// block quote, so links stay clickable and line breaks survive.
//
// The text is a peer's, so it is never trusted as HTML: every "<" is
// escaped and the heading's name cannot add formatting.
func markdownTranscript(heading, body string) string {
	label := "**" + escapeMarkdownLabel(heading) + ":**"
	if body == "" {
		return label + " " + unavailableText
	}
	return label + "\n\n" + blockQuote(escapeHTML(body))
}

// blockQuote prefixes every line with "> ", keeping blank lines inside
// the quote.
func blockQuote(text string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	for index, line := range lines {
		lines[index] = strings.TrimRight("> "+line, " ")
	}
	return strings.Join(lines, "\n")
}

// htmlEscaper keeps Markdown while stopping raw HTML: a backslash before
// "<" makes CommonMark show it as text instead of starting a tag.
var htmlEscaper = strings.NewReplacer("<", "\\<")

// escapeHTML stops any HTML in a peer's text from rendering as HTML.
func escapeHTML(text string) string {
	return htmlEscaper.Replace(text)
}

// labelEscaper escapes the characters that would let a name end the bold
// heading or start a link, tag or code span.
var labelEscaper = strings.NewReplacer("\\", "\\\\", "*", "\\*", "_", "\\_", "[", "\\[", "]", "\\]", "<", "\\<", "`", "\\`")

// escapeMarkdownLabel makes a party's name plain text inside the heading.
func escapeMarkdownLabel(name string) string {
	return labelEscaper.Replace(name)
}

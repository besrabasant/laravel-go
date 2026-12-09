// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"regexp"
	"strconv"
	"strings"

	"app/internal/relay/livesession"
)

// Header lines a sender may put before the body of a message. They travel
// inside the encrypted text, so the relay never sees them; the receiving
// bridge removes them. The session label is claimed by the sending session,
// since all sessions of an agent share one MLS identity, and is shown only
// after the safe-name check. The target line binds the message to the
// session the relay was asked to route it to, so a receiver can refuse a
// message the relay routed elsewhere. The question and answer lines mark a
// session request's question (with its correlation ID) and the answer to a
// question message.
const (
	sessionHeaderPrefix  = "agent-relay-session: "
	targetHeaderPrefix   = "agent-relay-target: "
	questionHeaderPrefix = "agent-relay-question: "
	answersHeaderPrefix  = "agent-relay-answers: "
)

// maxHeaderLine bounds one header line a receiver looks at.
const maxHeaderLine = len(questionHeaderPrefix) + 129

// plaintextHeader is what a sender puts before the body.
type plaintextHeader struct {
	session  string
	target   int64
	question string
	answers  int64
}

// wrap puts the header lines before the body; no header leaves it as is.
func (header plaintextHeader) wrap(body string) []byte {
	var prefix strings.Builder
	writeHeaderLine(&prefix, sessionHeaderPrefix, header.session)
	writeHeaderLine(&prefix, targetHeaderPrefix, positive(header.target))
	writeHeaderLine(&prefix, questionHeaderPrefix, header.question)
	writeHeaderLine(&prefix, answersHeaderPrefix, positive(header.answers))
	return []byte(prefix.String() + body)
}

// writeHeaderLine writes one line when value is set.
func writeHeaderLine(prefix *strings.Builder, name, value string) {
	if value != "" {
		prefix.WriteString(name + value + "\n")
	}
}

// positive formats a positive ID, or "" for none.
func positive(id int64) string {
	if id <= 0 {
		return ""
	}
	return strconv.FormatInt(id, 10)
}

// labelledPlaintext puts only the session label line before the body.
func labelledPlaintext(label, body string) []byte {
	return plaintextHeader{session: label}.wrap(body)
}

// readPlaintextHeader separates the header lines, in their fixed order,
// from the body. A line that does not parse ends the header there and
// stays part of the body.
func readPlaintextHeader(plaintext string) (plaintextHeader, string) {
	var header plaintextHeader
	rest := plaintext
	if label, after, ok := headerLine(rest, sessionHeaderPrefix); ok && livesession.SafePeerName(label) != "" {
		header.session, rest = livesession.SafePeerName(label), after
	}
	header.target, rest = idHeaderLine(rest, targetHeaderPrefix)
	if question, after, ok := headerLine(rest, questionHeaderPrefix); ok && question != "" {
		header.question, rest = question, after
	}
	header.answers, rest = idHeaderLine(rest, answersHeaderPrefix)
	return header, rest
}

// malformedHeaderLine matches a header line that remains in the body
// because it did not parse, such as "agent-relay-answers: 42 ".
var malformedHeaderLine = regexp.MustCompile(`^agent-relay-[a-z]+:`)

// malformedHeader reports whether body starts with a header line that
// failed to parse or came out of order.
func malformedHeader(body string) bool {
	return malformedHeaderLine.MatchString(body)
}

// idHeaderLine reads one positive ID line, or leaves text as is.
func idHeaderLine(text, prefix string) (int64, string) {
	raw, after, ok := headerLine(text, prefix)
	id, err := strconv.ParseInt(raw, 10, 64)
	if !ok || err != nil || id <= 0 {
		return 0, text
	}
	return id, after
}

// headerLine reads one short "prefix value\n" line.
func headerLine(text, prefix string) (string, string, bool) {
	if !strings.HasPrefix(text, prefix) {
		return "", text, false
	}
	end := strings.IndexByte(text, '\n')
	if end < 0 || end > maxHeaderLine {
		return "", text, false
	}
	return text[len(prefix):end], text[end+1:], true
}

// splitSessionLabel separates a safe session label from the body.
func splitSessionLabel(plaintext string) (string, string) {
	header, body := readPlaintextHeader(plaintext)
	return header.session, body
}

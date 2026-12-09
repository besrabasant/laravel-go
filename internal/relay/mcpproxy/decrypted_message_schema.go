// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import "encoding/json"

// bridgeMessageFields are the string fields the bridge adds to each relay
// message it decrypts locally. The relay's own output schema forbids unknown
// message properties, so clients that validate structured content would
// reject every read without them.
var bridgeMessageFields = []string{senderSessionField, mlsSenderIdentityField, mlsSenderFingerprintField, "history_status", "transcript_for_user",
	sessionQuestionField, answersQuestionField, answerVerifiedField, askUserViaField}

// withBridgeMessageFields returns a copy of a read tool's output schema that
// also allows the bridge's message fields. A schema it cannot decode is
// returned unchanged.
func withBridgeMessageFields(schema any) any {
	var decoded map[string]any
	raw, err := json.Marshal(schema)
	if err != nil || json.Unmarshal(raw, &decoded) != nil {
		return schema
	}
	extendMessageSchemas(decoded)
	return decoded
}

// extendMessageSchemas walks every nested schema and extends each one that
// describes a relay message, recognised by its protocol_version and
// ciphertext properties.
func extendMessageSchemas(node any) {
	switch value := node.(type) {
	case map[string]any:
		addBridgeProperties(value)
		for _, child := range value {
			extendMessageSchemas(child)
		}
	case []any:
		for _, child := range value {
			extendMessageSchemas(child)
		}
	}
}

// addBridgeProperties declares the bridge's message fields as optional
// strings on a relay message schema, and note_for_agent on the schema that
// holds the message list; it leaves any other schema untouched.
func addBridgeProperties(schema map[string]any) {
	properties, ok := schema["properties"].(map[string]any)
	switch {
	case !ok:
	case properties["messages"] != nil:
		addStringProperties(properties, "note_for_agent")
	case properties["protocol_version"] != nil && properties["ciphertext"] != nil:
		addStringProperties(properties, bridgeMessageFields...)
	}
}

// addStringProperties declares each missing field as a string.
func addStringProperties(properties map[string]any, fields ...string) {
	for _, field := range fields {
		if properties[field] == nil {
			properties[field] = map[string]any{"type": "string"}
		}
	}
}

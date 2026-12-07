// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// canonicalIDArgument reads one positive integer argument and rewrites the
// call's arguments as a canonical JSON object, so every later decoder sees
// the value that was checked. The bridge's own handlers decode with
// encoding/json (case-insensitive, last duplicate wins) and forwarded calls
// are decoded by the relay's MCP SDK (case-sensitive); without this step a
// duplicated or differently cased key could pass the check here and name
// another conversation there.
//
// Example: {"conversation_id":9,"body":"hi"} returns 9; {"Conversation_ID":4,
// "conversation_id":9} is refused.
func canonicalIDArgument(params *mcp.CallToolParamsRaw, key string) (int64, error) {
	arguments, err := decodeArgumentObject(params.Arguments, key)
	if err != nil {
		return 0, err
	}
	id, err := strconv.ParseInt(string(arguments[key]), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer", key)
	}
	params.Arguments, err = json.Marshal(arguments)
	return id, err
}

// decodeArgumentObject decodes the arguments into exact keys and refuses a
// key that matches the checked key only when case is ignored.
func decodeArgumentObject(raw json.RawMessage, key string) (map[string]json.RawMessage, error) {
	var arguments map[string]json.RawMessage
	if err := json.Unmarshal(raw, &arguments); err != nil || arguments == nil {
		return nil, fmt.Errorf("tool arguments must be a JSON object with %s", key)
	}
	for name := range arguments {
		if name != key && strings.EqualFold(name, key) {
			return nil, fmt.Errorf("tool argument %q is ambiguous; use %s", name, key)
		}
	}
	return arguments, nil
}

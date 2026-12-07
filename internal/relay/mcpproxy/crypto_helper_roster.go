// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

// GroupMembers returns the credential identity (`<client>:<agent name>`) of
// every member of the conversation's local MLS group. The roster comes from
// this installation's authenticated group state, never from the relay; an
// unknown conversation is an error, so callers fail closed.
func (helper CryptoHelper) GroupMembers(ctx context.Context, conversationID int64) ([]string, error) {
	output, err := helper.runRaw(ctx, []string{"group-members", helper.InstallationID, helper.DatabasePath, strconv.FormatInt(conversationID, 10)}, nil)
	if err != nil {
		return nil, err
	}
	return decodeGroupMembers(output)
}

// decodeGroupMembers requires a non-empty list of non-blank identities.
func decodeGroupMembers(output []byte) ([]string, error) {
	var roster struct {
		Members []string `json:"members"`
	}
	if err := json.Unmarshal(output, &roster); err != nil || len(roster.Members) == 0 {
		return nil, errors.New("local MLS helper returned an invalid group roster")
	}
	for _, member := range roster.Members {
		if strings.TrimSpace(member) == "" {
			return nil, errors.New("local MLS helper returned a blank group member")
		}
	}
	return roster.Members, nil
}

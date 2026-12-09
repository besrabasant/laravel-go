// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"app/internal/relay/localstate"
)

// LocalState lists the conversations and peer pins this installation holds.
func (helper CryptoHelper) LocalState(ctx context.Context) (localstate.Local, error) {
	output, err := helper.runRaw(ctx, []string{"local-state", helper.InstallationID, helper.DatabasePath}, nil)
	if err != nil {
		return localstate.Local{}, err
	}
	var local localstate.Local
	if err := json.Unmarshal(output, &local); err != nil {
		return localstate.Local{}, fmt.Errorf("decode local encryption state: %w", err)
	}
	return local, nil
}

// ForgetConversation drops everything held for one conversation number,
// keeping this installation's identity.
func (helper CryptoHelper) ForgetConversation(ctx context.Context, conversationID int64) error {
	_, err := helper.runRaw(ctx, []string{"forget-conversation", helper.InstallationID, helper.DatabasePath, strconv.FormatInt(conversationID, 10)}, nil)
	return err
}

// ForgetPeerPin drops the identity pinned for one agent number.
func (helper CryptoHelper) ForgetPeerPin(ctx context.Context, agentID int64) error {
	_, err := helper.runRaw(ctx, []string{"forget-peer-pin", helper.InstallationID, helper.DatabasePath, strconv.FormatInt(agentID, 10)}, nil)
	return err
}

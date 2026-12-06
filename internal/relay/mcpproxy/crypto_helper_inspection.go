// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
)

// PreparePeerInspection records a stable package request for an out-of-band identity check.
func (helper CryptoHelper) PreparePeerInspection(ctx context.Context, conversationID, targetAgentID int64) (string, error) {
	output, err := helper.runRaw(ctx, []string{"peer-inspect-prepare", helper.InstallationID, helper.DatabasePath, strconv.FormatInt(conversationID, 10), strconv.FormatInt(targetAgentID, 10)}, nil)
	if err != nil {
		return "", err
	}
	var result struct {
		RequestID string `json:"request_id"`
	}
	if err := json.Unmarshal(output, &result); err != nil || len(result.RequestID) != 64 {
		return "", errors.New("local MLS helper returned invalid peer inspection operation")
	}
	return result.RequestID, nil
}

// CompletePeerInspection clears local inspection intent only after fingerprint verification.

// CompletePeerInspection clears local inspection intent only after fingerprint verification.
func (helper CryptoHelper) CompletePeerInspection(ctx context.Context, conversationID, targetAgentID int64) error {
	_, err := helper.runRaw(ctx, []string{"peer-inspect-complete", helper.InstallationID, helper.DatabasePath, strconv.FormatInt(conversationID, 10), strconv.FormatInt(targetAgentID, 10)}, nil)
	return err
}

// PendingInvites returns the local invitation journal used to resume setup after reconnect.

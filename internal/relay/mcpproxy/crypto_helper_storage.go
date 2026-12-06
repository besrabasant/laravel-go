// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// AcknowledgeMessage records a successfully processed application message locally.
func (helper CryptoHelper) AcknowledgeMessage(ctx context.Context, messageID int64) error {
	if messageID <= 0 {
		return errors.New("message ID must be positive")
	}
	_, err := helper.runRaw(ctx, []string{"message-ack", helper.InstallationID, helper.DatabasePath, strconv.FormatInt(messageID, 10)}, nil)
	return err
}

// PendingLifecycleMessages returns validated encrypted Welcome and Commit deliveries.
func (helper CryptoHelper) PendingLifecycleMessages(ctx context.Context) ([]LifecycleDelivery, error) {
	output, err := helper.runRaw(ctx, []string{"outbox-list", helper.InstallationID, helper.DatabasePath}, nil)
	if err != nil {
		return nil, err
	}
	return decodePendingLifecycleMessages(output)
}

// pendingLifecycleRecord mirrors the local helper's persisted lifecycle JSON shape.
type pendingLifecycleRecord struct {
	ID             int64  `json:"id"`
	ConversationID int64  `json:"conversation_id"`
	TargetAgentID  int64  `json:"target_agent_id"`
	Kind           string `json:"kind"`
	PayloadHex     string `json:"payload_hex"`
}

// decodePendingLifecycleMessages rejects malformed outbox records before relay submission.
func decodePendingLifecycleMessages(output []byte) ([]LifecycleDelivery, error) {
	var pending []pendingLifecycleRecord
	if err := json.Unmarshal(output, &pending); err != nil {
		return nil, fmt.Errorf("decode MLS lifecycle outbox: %w", err)
	}
	deliveries := make([]LifecycleDelivery, 0, len(pending))
	for _, item := range pending {
		delivery, err := lifecycleDeliveryFromRecord(item)
		if err != nil {
			return nil, err
		}
		deliveries = append(deliveries, delivery)
	}
	return deliveries, nil
}

// lifecycleDeliveryFromRecord validates and decodes one persisted encrypted delivery.
func lifecycleDeliveryFromRecord(item pendingLifecycleRecord) (LifecycleDelivery, error) {
	payload, err := hex.DecodeString(item.PayloadHex)
	if err != nil || item.ID <= 0 || item.ConversationID <= 0 || item.TargetAgentID <= 0 || len(payload) == 0 {
		return LifecycleDelivery{}, errors.New("local MLS helper returned an invalid lifecycle outbox entry")
	}
	return LifecycleDelivery{ID: item.ID, ConversationID: item.ConversationID, TargetAgentID: item.TargetAgentID, Kind: item.Kind, Payload: payload}, nil
}

// AcknowledgeLifecycleMessage clears one outbox item only after relay acceptance.
func (helper CryptoHelper) AcknowledgeLifecycleMessage(ctx context.Context, id int64) error {
	if id <= 0 {
		return errors.New("lifecycle outbox ID must be positive")
	}
	_, err := helper.runRaw(ctx, []string{"outbox-ack", helper.InstallationID, helper.DatabasePath, strconv.FormatInt(id, 10)}, nil)
	return err
}

// run decodes a hex result from the local crypto process.
func (helper CryptoHelper) run(ctx context.Context, arguments []string, input []byte) ([]byte, error) {
	output, err := helper.runRaw(ctx, arguments, input)
	if err != nil {
		return nil, err
	}
	return decodeHexOperationResult(output)
}

// decodeHexOperationResult decodes a nonempty hexadecimal local MLS result.
func decodeHexOperationResult(output []byte) ([]byte, error) {
	var result struct {
		ValueHex string `json:"value_hex"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		return nil, fmt.Errorf("decode local MLS operation result: %w", err)
	}
	value, err := hex.DecodeString(result.ValueHex)
	if err != nil || len(value) == 0 {
		return nil, errors.New("local MLS helper returned invalid data")
	}
	return value, nil
}

// runRaw executes a local MLS operation only after draft-suite use was explicitly enabled.
func (helper CryptoHelper) runRaw(ctx context.Context, arguments []string, input []byte) ([]byte, error) {
	if err := helper.requireExperimentalPQMLS(); err != nil {
		return nil, err
	}
	if helper.Path == "" || helper.InstallationID == "" || helper.DatabasePath == "" {
		return nil, errors.New("MLS helper configuration is incomplete")
	}
	return executeMLSCommand(ctx, helper.Path, arguments, input, helper)
}

// executeMLSCommand captures stdout and redacts stderr before returning local errors.
func executeMLSCommand(ctx context.Context, path string, arguments []string, input []byte, helper CryptoHelper) ([]byte, error) {
	command := exec.CommandContext(ctx, path, arguments...)
	command.Stdin = bytes.NewReader(input)
	output, err := command.Output()
	if err != nil {
		var exitError *exec.ExitError
		if errors.As(err, &exitError) && len(exitError.Stderr) > 0 {
			return nil, localMLSFailure(err, string(exitError.Stderr), helper)
		}
		return nil, fmt.Errorf("local MLS operation failed: %w", err)
	}
	return output, nil
}

// requireExperimentalPQMLS prevents an unregistered draft suite from being used implicitly.
func (helper CryptoHelper) requireExperimentalPQMLS() error {
	if helper.AllowExperimentalPQMLS {
		return nil
	}
	return errors.New("MLS uses a draft-only post-quantum suite; explicitly enable experimental PQ MLS")
}

// localMLSFailure redacts local paths and installation identifiers from helper diagnostics.
func localMLSFailure(err error, stderr string, helper CryptoHelper) error {
	stderr = strings.TrimSpace(stderr)
	stderr = strings.ReplaceAll(stderr, helper.DatabasePath, "<MLS database>")
	stderr = strings.ReplaceAll(stderr, helper.InstallationID, "<installation>")
	if stderr == "" {
		return fmt.Errorf("local MLS operation failed: %w", err)
	}
	return fmt.Errorf("local MLS operation failed: %w: %s", err, stderr)
}

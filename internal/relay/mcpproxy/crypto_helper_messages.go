// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// CreateKeyPackage creates a fresh recipient KeyPackage in the local MLS identity.
func (helper CryptoHelper) CreateKeyPackage(ctx context.Context) ([]byte, error) {
	output, err := helper.runRaw(ctx, []string{"key-package-existing", helper.InstallationID, helper.AgentIdentity, helper.DatabasePath}, nil)
	if err != nil {
		return nil, err
	}
	return decodeKeyPackageHex(output)
}

// decodeKeyPackageHex validates the serialized recipient package returned by the helper.
func decodeKeyPackageHex(output []byte) ([]byte, error) {
	var result struct {
		KeyPackageHex string `json:"key_package_hex"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		return nil, fmt.Errorf("decode local MLS KeyPackage: %w", err)
	}
	keyPackage, err := hex.DecodeString(result.KeyPackageHex)
	if err != nil || len(keyPackage) == 0 {
		return nil, errors.New("local MLS helper returned an invalid KeyPackage")
	}
	return keyPackage, nil
}

// Encrypt applies a local MLS application-message operation for legacy helper callers.
func (helper CryptoHelper) Encrypt(ctx context.Context, conversationID int64, plaintext []byte) ([]byte, error) {
	return helper.run(ctx, []string{"encrypt-stdin", helper.InstallationID, helper.AgentIdentity, helper.DatabasePath, strconv.FormatInt(conversationID, 10)}, plaintext)
}

// EncryptApplicationMessage persists a ratchet update and ciphertext under one retry key.
func (helper CryptoHelper) EncryptApplicationMessage(ctx context.Context, conversationID int64, idempotencyKey string, plaintext []byte) (EncryptedApplicationMessage, error) {
	output, err := helper.runRaw(ctx, []string{"encrypt-application-message-stdin", helper.InstallationID, helper.AgentIdentity, helper.DatabasePath, strconv.FormatInt(conversationID, 10), idempotencyKey}, plaintext)
	if err != nil {
		return EncryptedApplicationMessage{}, err
	}
	return decodeEncryptedApplicationMessage(output)
}

// decodeEncryptedApplicationMessage checks that retry results never expose conflicting state.
func decodeEncryptedApplicationMessage(output []byte) (EncryptedApplicationMessage, error) {
	var result struct {
		CiphertextHex     string `json:"ciphertext_hex"`
		ExistingMessageID int64  `json:"existing_message_id"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		return EncryptedApplicationMessage{}, errors.New("local MLS helper returned an invalid application message")
	}
	ciphertext, err := hex.DecodeString(result.CiphertextHex)
	if err != nil || (result.ExistingMessageID <= 0 && len(ciphertext) == 0) || (result.ExistingMessageID > 0 && len(ciphertext) != 0) {
		return EncryptedApplicationMessage{}, errors.New("local MLS helper returned an invalid application outbox result")
	}
	return EncryptedApplicationMessage{Ciphertext: ciphertext, ExistingMessageID: result.ExistingMessageID}, nil
}

// PendingApplicationMessages returns validated ciphertext that has not reached relay acceptance.
func (helper CryptoHelper) PendingApplicationMessages(ctx context.Context) ([]ApplicationMessageDelivery, error) {
	output, err := helper.runRaw(ctx, []string{"application-outbox-list", helper.InstallationID, helper.DatabasePath}, nil)
	if err != nil {
		return nil, err
	}
	return decodePendingApplicationMessages(output)
}

// decodePendingApplicationMessages turns helper JSON into trusted outbox deliveries.
func decodePendingApplicationMessages(output []byte) ([]ApplicationMessageDelivery, error) {
	var pending []pendingApplicationRecord
	if err := json.Unmarshal(output, &pending); err != nil {
		return nil, errors.New("local MLS helper returned an invalid application outbox")
	}
	deliveries := make([]ApplicationMessageDelivery, 0, len(pending))
	for _, item := range pending {
		delivery, err := applicationDeliveryFromRecord(item)
		if err != nil {
			return nil, err
		}
		deliveries = append(deliveries, delivery)
	}
	return deliveries, nil
}

// pendingApplicationRecord mirrors one encrypted local outbox row.
type pendingApplicationRecord struct {
	ConversationID int64  `json:"conversation_id"`
	IdempotencyKey string `json:"idempotency_key"`
	CiphertextHex  string `json:"ciphertext_hex"`
}

// applicationDeliveryFromRecord validates one pending local ciphertext before relay delivery.
func applicationDeliveryFromRecord(item pendingApplicationRecord) (ApplicationMessageDelivery, error) {
	ciphertext, err := hex.DecodeString(item.CiphertextHex)
	if err != nil || item.ConversationID <= 0 || strings.TrimSpace(item.IdempotencyKey) == "" || len(ciphertext) == 0 {
		return ApplicationMessageDelivery{}, errors.New("local MLS helper returned an invalid pending application message")
	}
	return ApplicationMessageDelivery{ConversationID: item.ConversationID, IdempotencyKey: item.IdempotencyKey, Ciphertext: ciphertext}, nil
}

// CompleteApplicationMessage records relay acceptance and clears the protected plaintext cache.
func (helper CryptoHelper) CompleteApplicationMessage(ctx context.Context, idempotencyKey string, messageID int64) error {
	_, err := helper.runRaw(ctx, []string{"application-outbox-complete", helper.InstallationID, helper.DatabasePath, idempotencyKey, strconv.FormatInt(messageID, 10)}, nil)
	return err
}

// RejectApplicationMessage sets aside an undelivered message the relay
// refused for good, so it no longer blocks later sends.
func (helper CryptoHelper) RejectApplicationMessage(ctx context.Context, idempotencyKey, reason string) error {
	_, err := helper.runRaw(ctx, []string{"application-outbox-reject", helper.InstallationID, helper.DatabasePath, idempotencyKey, reason}, nil)
	return err
}

// CacheSentMessage retains local history only when its exact relay ciphertext is known.
func (helper CryptoHelper) CacheSentMessage(ctx context.Context, conversationID, messageID int64, ciphertext, plaintext []byte) error {
	input, err := json.Marshal(map[string]string{
		"ciphertext_hex": hex.EncodeToString(ciphertext),
		"plaintext_hex":  hex.EncodeToString(plaintext),
	})
	if err != nil {
		return fmt.Errorf("encode local sent-message history: %w", err)
	}
	_, err = helper.runRaw(ctx, []string{"message-sent-cache", helper.InstallationID, helper.DatabasePath, strconv.FormatInt(conversationID, 10), strconv.FormatInt(messageID, 10)}, input)
	return err
}

// Decrypt authenticates and opens one peer application message in its MLS
// group. The sender is empty when the helper predates sender proofs, so
// callers that need it fail closed.
func (helper CryptoHelper) Decrypt(ctx context.Context, conversationID, messageID int64, ciphertext []byte) (DecryptedMessage, error) {
	output, err := helper.runRaw(ctx, []string{"decrypt-message-stdin", helper.InstallationID, helper.DatabasePath, strconv.FormatInt(conversationID, 10), strconv.FormatInt(messageID, 10)}, ciphertext)
	if err != nil {
		return DecryptedMessage{}, err
	}
	return decodeDecryptedMessage(output)
}

// decodeDecryptedMessage reads the helper's plaintext and optional sender.
//
// Example: {"value_hex":"6869","sender_identity":"codex:alice","sender_fingerprint":"ab…"}
func decodeDecryptedMessage(output []byte) (DecryptedMessage, error) {
	plaintext, err := decodeHexOperationResult(output)
	if err != nil {
		return DecryptedMessage{}, err
	}
	var sender struct {
		Identity    string `json:"sender_identity"`
		Fingerprint string `json:"sender_fingerprint"`
	}
	if err := json.Unmarshal(output, &sender); err != nil {
		return DecryptedMessage{}, fmt.Errorf("decode local MLS sender: %w", err)
	}
	return DecryptedMessage{Plaintext: plaintext, Sender: MLSSender(sender)}, nil
}

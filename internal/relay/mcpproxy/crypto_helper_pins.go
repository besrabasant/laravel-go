// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

// PeerFingerprint verifies the credential name and returns the KeyPackage signing-key digest.
func (helper CryptoHelper) PeerFingerprint(ctx context.Context, expectedAgentName string, keyPackage []byte) (string, error) {
	output, err := helper.runRaw(ctx, []string{"peer-fingerprint", helper.InstallationID, helper.DatabasePath, expectedAgentName}, keyPackage)
	if err != nil {
		return "", err
	}
	return decodePeerFingerprintResult(output)
}

// decodePeerFingerprintResult requires a canonical SHA-256 digest from the crypto helper.
func decodePeerFingerprintResult(output []byte) (string, error) {
	var result struct {
		Fingerprint string `json:"fingerprint"`
	}
	if err := json.Unmarshal(output, &result); err != nil || len(result.Fingerprint) != 64 {
		return "", errors.New("local MLS helper returned an invalid peer fingerprint")
	}
	if _, err := hex.DecodeString(result.Fingerprint); err != nil {
		return "", errors.New("local MLS helper returned a non-hex peer fingerprint")
	}
	return result.Fingerprint, nil
}

// PinPeer stores a fingerprint only after an owner verifies it out of band.
func (helper CryptoHelper) PinPeer(ctx context.Context, agentID int64, agentName, fingerprint string) error {
	_, err := helper.runRaw(ctx, []string{"peer-pin", helper.InstallationID, helper.DatabasePath, strconv.FormatInt(agentID, 10), agentName, fingerprint}, nil)
	return err
}

// PinnedPeerIdentity returns the local peer pin and validates its retained fingerprint history.
func (helper CryptoHelper) PinnedPeerIdentity(ctx context.Context, agentID int64) (PinnedPeerIdentity, error) {
	output, err := helper.runRaw(ctx, []string{"peer-pin-get", helper.InstallationID, helper.DatabasePath, strconv.FormatInt(agentID, 10)}, nil)
	if err != nil {
		return PinnedPeerIdentity{}, err
	}
	return decodePinnedPeerIdentity(output, agentID)
}

// decodePinnedPeerIdentity validates the current pin and all retained prior fingerprints.
func decodePinnedPeerIdentity(output []byte, agentID int64) (PinnedPeerIdentity, error) {
	var pin PinnedPeerIdentity
	if err := json.Unmarshal(output, &pin); err != nil || pin.AgentID != agentID || strings.TrimSpace(pin.AgentName) == "" {
		return PinnedPeerIdentity{}, errors.New("local MLS helper returned an invalid peer pin")
	}
	if err := validateFingerprint(pin.CurrentFingerprint); err != nil {
		return PinnedPeerIdentity{}, errors.New("local MLS helper returned an invalid current peer fingerprint")
	}
	if err := validateHistoricalFingerprints(pin.HistoricalFingerprints); err != nil {
		return PinnedPeerIdentity{}, err
	}
	return pin, nil
}

// validateHistoricalFingerprints rejects malformed rollover history from local storage.
func validateHistoricalFingerprints(fingerprints []string) error {
	for _, fingerprint := range fingerprints {
		if err := validateFingerprint(fingerprint); err != nil {
			return errors.New("local MLS helper returned an invalid historical peer fingerprint")
		}
	}
	return nil
}

// validateFingerprint requires a canonical lowercase SHA-256 hex encoding.
func validateFingerprint(fingerprint string) error {
	decoded, err := hex.DecodeString(fingerprint)
	if err != nil || len(decoded) != sha256.Size || hex.EncodeToString(decoded) != fingerprint {
		return errors.New("invalid SHA-256 fingerprint")
	}
	return nil
}

// RotatePeerPin advances a pin only when the caller supplies its current value.
func (helper CryptoHelper) RotatePeerPin(ctx context.Context, agentID int64, agentName, oldFingerprint, newFingerprint string) error {
	_, err := helper.runRaw(ctx, []string{"peer-pin-rotate", helper.InstallationID, helper.DatabasePath, strconv.FormatInt(agentID, 10), agentName, oldFingerprint, newFingerprint}, nil)
	return err
}

// SelfFingerprint returns this installation's MLS signing-key fingerprint for independent sharing.

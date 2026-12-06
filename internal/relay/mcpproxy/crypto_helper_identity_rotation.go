// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
)

// SelfFingerprint returns this installation's MLS signing-key fingerprint for independent sharing.
func (helper CryptoHelper) SelfFingerprint(ctx context.Context) (string, error) {
	output, err := helper.runRaw(ctx, []string{"self-fingerprint", helper.InstallationID, helper.AgentIdentity, helper.DatabasePath}, nil)
	if err != nil {
		return "", err
	}
	var result struct {
		Fingerprint string `json:"fingerprint"`
	}
	if err := json.Unmarshal(output, &result); err != nil || len(result.Fingerprint) != 64 {
		return "", errors.New("local MLS helper returned an invalid identity fingerprint")
	}
	return result.Fingerprint, nil
}

// RotateIdentity journals a new signer and queues group Commits before retiring the old signer.

// RotateIdentity journals a new signer and queues group Commits before retiring the old signer.
func (helper CryptoHelper) RotateIdentity(ctx context.Context) (IdentityRotation, error) {
	output, err := helper.runRaw(ctx, []string{"identity-rotate", helper.InstallationID, helper.AgentIdentity, helper.DatabasePath}, nil)
	if err != nil {
		return IdentityRotation{}, err
	}
	var rotation IdentityRotation
	if err := json.Unmarshal(output, &rotation); err != nil || len(rotation.RotationID) != 48 || len(rotation.Fingerprint) != 64 {
		return IdentityRotation{}, errors.New("local MLS helper returned an invalid identity rotation")
	}
	if _, err := hex.DecodeString(rotation.Fingerprint); err != nil {
		return IdentityRotation{}, errors.New("local MLS helper returned a non-hex identity fingerprint")
	}
	return rotation, nil
}

// CompleteIdentityRotation retires the old signer after relay acceptance of every queued Commit.

// CompleteIdentityRotation retires the old signer after relay acceptance of every queued Commit.
func (helper CryptoHelper) CompleteIdentityRotation(ctx context.Context, rotationID string) error {
	_, err := helper.runRaw(ctx, []string{"identity-rotation-complete", helper.InstallationID, helper.DatabasePath, rotationID}, nil)
	return err
}

// PreparePeerInspection records a stable package request for an out-of-band identity check.

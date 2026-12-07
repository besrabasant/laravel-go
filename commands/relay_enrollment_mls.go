// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"go.laravel.com/console"

	"app/internal/relay/enrollclient"
	"app/internal/relay/mcpproxy"
)

// mlsKeyPackageResult contains the public fingerprint and one-time signed KeyPackage.
type mlsKeyPackageResult struct {
	fingerprint string // SHA-256 fingerprint peers compare through an independent channel.
	keyPackage  string // Base64 signed KeyPackage published to the relay for one invitation.
}

// finishApprovedEnrollment configures protected credentials before publishing MLS public material.
func finishApprovedEnrollment(ctx context.Context, c *console.Console, runtime enrollmentRuntime, result enrollmentResult) error {
	if result.Token == nil {
		return errors.New("relay completed enrollment without returning a token")
	}
	installationID, err := enrollclient.NewInstallationID()
	if err != nil {
		return err
	}
	return configureApprovedEnrollment(ctx, c, runtime, result.Token.Secret, installationID)
}

// configureApprovedEnrollment stores relay access and then initializes the client MLS identity.
func configureApprovedEnrollment(ctx context.Context, c *console.Console, runtime enrollmentRuntime, token, installationID string) error {
	installationID, err := enrollclient.ConfigureWithStore(runtime.client, runtime.baseURL, token, runtime.bridgePath, installationID, enrollclient.SystemCredentialStore{}, runtime.allowDraftMLS)
	if err != nil {
		return err
	}
	if err := enrollclient.InstallSkill(runtime.client); err != nil {
		return err
	}
	return publishEnrollmentKeyPackage(ctx, c, runtime, token, installationID)
}

// publishEnrollmentKeyPackage publishes the signed package only after local MLS state exists.
func publishEnrollmentKeyPackage(ctx context.Context, c *console.Console, runtime enrollmentRuntime, token, installationID string) error {
	identity, err := initializeAgentMLS(ctx, runtime.helperPath, installationID, string(runtime.client)+":"+runtime.name)
	if err != nil {
		return fmt.Errorf("relay access is configured, but MLS identity setup failed: %w", err)
	}
	if err := mcpproxy.ReplaceKeyPackage(ctx, runtime.baseURL, token, identity.keyPackage); err != nil {
		return fmt.Errorf("relay access is configured, but MLS KeyPackage publication failed: %w", err)
	}
	showEnrollmentComplete(c, runtime, identity)
	return nil
}

// showEnrollmentComplete reports the draft-suite warning and the out-of-band identity fingerprint.
func showEnrollmentComplete(c *console.Console, runtime enrollmentRuntime, identity mlsKeyPackageResult) {
	c.Successf("Configured %s for %s, installed the automatic inbox skill, and published its one-time MLS KeyPackage. Relay credentials are in the OS credential store; MCP config contains no bearer token.", runtime.client, runtime.name)
	c.Line("Warning: this uses an experimental MLS PQ draft and is not standards-final or production-compliant.")
	c.Linef("MLS identity fingerprint: %s", identity.fingerprint)
	c.Line("Reload the MCP connection in the client to activate it.")
}

// initializeAgentMLS creates this installation's local identity and a signed invitation package.
func initializeAgentMLS(ctx context.Context, helperPath, installationID, agentIdentity string) (mlsKeyPackageResult, error) {
	databasePath, err := enrollclient.MLSDatabasePath(installationID)
	if err != nil {
		return mlsKeyPackageResult{}, err
	}
	output, err := runMLSKeyPackageCommand(ctx, helperPath, installationID, agentIdentity, databasePath)
	if err != nil {
		return mlsKeyPackageResult{}, err
	}
	return decodeMLSKeyPackage(output)
}

// runMLSKeyPackageCommand invokes the local crypto helper and includes diagnostics on failure.
func runMLSKeyPackageCommand(ctx context.Context, helperPath, installationID, agentIdentity, databasePath string) ([]byte, error) {
	command := exec.CommandContext(ctx, helperPath, "key-package", installationID, agentIdentity, databasePath)
	output, err := command.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("initialize local MLS identity: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return output, nil
}

// decodeMLSKeyPackage validates helper output before returning relay-ready public material.
func decodeMLSKeyPackage(output []byte) (mlsKeyPackageResult, error) {
	var result struct {
		Fingerprint   string `json:"fingerprint"`
		KeyPackageHex string `json:"key_package_hex"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		return mlsKeyPackageResult{}, fmt.Errorf("read local MLS KeyPackage: %w", err)
	}
	return encodeMLSKeyPackage(result.Fingerprint, result.KeyPackageHex)
}

// encodeMLSKeyPackage rejects missing fingerprints and malformed or empty helper packages.
func encodeMLSKeyPackage(fingerprint, packageHex string) (mlsKeyPackageResult, error) {
	keyPackage, err := hex.DecodeString(packageHex)
	if err != nil || len(keyPackage) == 0 || fingerprint == "" {
		return mlsKeyPackageResult{}, errors.New("local MLS helper returned an invalid KeyPackage or fingerprint")
	}
	return mlsKeyPackageResult{fingerprint: fingerprint, keyPackage: base64.StdEncoding.EncodeToString(keyPackage)}, nil
}

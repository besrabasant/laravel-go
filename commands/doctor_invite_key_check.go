// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"errors"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"app/internal/relay"
	"app/internal/relay/enrollclient"
	"app/internal/relay/mcpproxy"
	"app/internal/relay/setupdoctor"
)

// inviteKeyCheckName is the check's label in the report.
const inviteKeyCheckName = "Invite key"

// inviteKeyCheck (adapter) checks the app has a KeyPackage at the relay, so
// other agents can start a conversation with it, and with --fix publishes one.
type inviteKeyCheck struct{}

// Run fails, with a fix, when the relay holds no unused KeyPackage.
func (inviteKeyCheck) Run(ctx context.Context, installation setupdoctor.Installation) setupdoctor.Finding {
	helper, held, err := installationCryptoHelper(installation)
	if err != nil || !held {
		return passed(inviteKeyCheckName, "Published when the app's bridge first starts.")
	}
	var unused int
	err = withInstallationRemote(ctx, installation, func(ctx context.Context, remote *mcp.ClientSession) (err error) {
		unused, err = mcpproxy.UnusedKeyPackages(ctx, remote)
		return err
	})
	if err != nil {
		return failed(inviteKeyCheckName, "Could not ask the relay: "+err.Error(), false)
	}
	return inviteKeyFinding(installation, helper, unused)
}

// inviteKeyFinding reports the stock and how to restock it.
func inviteKeyFinding(installation setupdoctor.Installation, helper mcpproxy.CryptoHelper, unused int) setupdoctor.Finding {
	if unused > 0 {
		return passed(inviteKeyCheckName, "Available at the relay.")
	}
	finding := failed(inviteKeyCheckName, "None left at the relay, so no agent can start a conversation with this app.", false)
	finding.Fix = func(ctx context.Context) error { return publishInviteKey(ctx, installation, helper) }
	return finding
}

// publishInviteKey creates a KeyPackage under the app's relay name and
// publishes it.
func publishInviteKey(ctx context.Context, installation setupdoctor.Installation, helper mcpproxy.CryptoHelper) error {
	return withInstallationRemote(ctx, installation, func(ctx context.Context, remote *mcp.ClientSession) error {
		var self relay.Agent
		if err := callStructured(ctx, remote, "who_am_i", &self); err != nil {
			return err
		}
		helper.AgentIdentity = selfIdentity(installation, self)
		return mcpproxy.RestockKeyPackage(ctx, remote, helper)
	})
}

// withInstallationRemote runs use with a relay session authenticated as the
// app, bounded by the doctor's probe timeout.
func withInstallationRemote(ctx context.Context, installation setupdoctor.Installation, use func(context.Context, *mcp.ClientSession) error) error {
	ctx, cancel := context.WithTimeout(ctx, doctorProbeTimeout)
	defer cancel()
	token, _ := enrollclient.LoadToken(enrollclient.SystemCredentialStore{}, installation.ID)
	remote, err := mcpproxy.ConnectRemote(ctx, entryRelayURL(installation), token)
	if err != nil {
		return errors.New("the relay is unreachable or refused this app")
	}
	defer remote.Close()
	return use(ctx, remote)
}

// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// keyPackageStockCheckInterval is how often a connected bridge checks that
// it still has a KeyPackage at the relay. Each invitation uses one up, and
// without one nobody can invite this agent.
const keyPackageStockCheckInterval = 2 * time.Minute

// restockKeyPackagesWhileConnected publishes a new KeyPackage soon after
// the last one is used, until ctx ends. Only the bridge holding lease
// checks; every bridge of an installation shares one agent and one stock,
// so the others skip the check and take over when the holder exits.
func restockKeyPackagesWhileConnected(ctx context.Context, remote *mcp.ClientSession, helper MLSClient, lease *installationLease) {
	defer lease.Release()
	ticker := time.NewTicker(keyPackageStockCheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if lease.Holds() {
				restockIfEmpty(ctx, remote, helper)
			}
		}
	}
}

// restockIfEmpty publishes a KeyPackage when the relay holds none. A relay
// that cannot count them is left to the daily refresh.
func restockIfEmpty(ctx context.Context, remote *mcp.ClientSession, helper MLSClient) {
	ctx, cancel := context.WithTimeout(ctx, keyPackageRefreshTimeout)
	defer cancel()
	unused, err := UnusedKeyPackages(ctx, remote)
	if err != nil || unused > 0 {
		return
	}
	if err := RestockKeyPackage(ctx, remote, helper); err != nil {
		slog.Warn("publish a new relay MLS KeyPackage after the last was used", "error", err)
	}
}

// UnusedKeyPackages asks the relay how many of this agent's KeyPackages
// are still available.
func UnusedKeyPackages(ctx context.Context, remote *mcp.ClientSession) (int, error) {
	result, err := remote.CallTool(ctx, &mcp.CallToolParams{Name: "key_package_stock", Arguments: map[string]any{}})
	if err != nil || result.IsError || result.StructuredContent == nil {
		return 0, errors.New("the relay did not report its KeyPackage stock")
	}
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		return 0, err
	}
	var stock struct {
		Unused int `json:"unused"`
	}
	err = json.Unmarshal(encoded, &stock)
	return stock.Unused, err
}

// RestockKeyPackage publishes one new KeyPackage in place of any unused ones.
func RestockKeyPackage(ctx context.Context, remote *mcp.ClientSession, helper MLSClient) error {
	return refreshKeyPackage(ctx, remote, helper)
}

// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"fmt"
	"slices"
	"strings"

	"go.laravel.com/console"

	"app/internal/relay/bridgescan"
	"app/internal/relay/mcpproxy"
)

// printBridges prints the running bridges and the watcher lock holder.
func printBridges(c *console.Console, scanner bridgescan.Scanner, installationID, lockPath string) {
	bridges, err := scanner.Bridges(installationID)
	if err != nil {
		c.Linef("  Relays:       unknown (%v)", err)
		return
	}
	c.Linef("  Relays:       %d running%s", len(bridges), staleNote(bridges))
	holder, _ := scanner.LockHolder(lockPath)
	c.Linef("  Watcher:      %s", watcherText(holder, bridges))
}

// staleNote names bridges on a replaced binary: forwarders that an older
// binary left in front of a newer bridge, and bridges that still have to
// move (current ones replace their own image; older ones need a reconnect).
func staleNote(bridges []bridgescan.Bridge) string {
	var forwarding, stale []string
	for _, bridge := range bridges {
		if !bridge.Stale {
			continue
		}
		if child := bridgescan.ForwardsTo(bridge, bridges); child != 0 {
			forwarding = append(forwarding, fmt.Sprintf("%d to %d", bridge.PID, child))
		} else {
			stale = append(stale, fmt.Sprint(bridge.PID))
		}
	}
	return forwardingText(forwarding) + staleText(stale)
}

// forwardingText lists forwarders left by older binaries, which upgraded
// by starting a child; current bridges replace their own image instead.
func forwardingText(forwarding []string) string {
	if len(forwarding) == 0 {
		return ""
	}
	return fmt.Sprintf(", %d forwarding to a bridge on the new binary (PID %s; left by an older agent-relay or a failed in-place upgrade, they end when the agent restarts or reconnects its MCP server)", len(forwarding), strings.Join(forwarding, ", "))
}

// staleText lists bridges still on a replaced binary.
func staleText(stale []string) string {
	if len(stale) == 0 {
		return ""
	}
	return fmt.Sprintf(", %d on a replaced binary (PID %s; they replace themselves with the new binary within a minute, or reconnect the agent's MCP server if they predate in-place upgrades)", len(stale), strings.Join(stale, ", "))
}

// watcherText describes the lock holder.
func watcherText(holder int, bridges []bridgescan.Bridge) string {
	if holder == 0 {
		return "none (no bridge is delivering; open the agent so its bridge starts)"
	}
	for _, bridge := range bridges {
		if bridge.PID == holder && bridge.Stale {
			return fmt.Sprintf("PID %d, on a replaced binary", holder)
		}
	}
	return fmt.Sprintf("PID %d", holder)
}

// printRegistration prints where messages go first.
func printRegistration(c *console.Console, status mcpproxy.DeliveryStatus) {
	switch {
	case status.Registration != nil:
		c.Linef("  Open session: %s (%s), peers %s", formatChannels(status.Registration.Channels), status.Registration.Source, formatPeers(status.Registration.AllowedPeers))
		printWatcher(c, status)
	case mcpproxy.NoLiveSession(status.RegistrationErr):
		c.Line("  Open session: none registered; messages go to background turns")
	default:
		c.Linef("  Open session: unusable (%v); messages go to background turns", status.RegistrationErr)
	}
}

// printWatcher says whether a watch-file session is being watched.
func printWatcher(c *console.Console, status mcpproxy.DeliveryStatus) {
	if !slices.Contains(status.Registration.Channels, mcpproxy.LiveChannelWatch) {
		return
	}
	if status.Watching {
		c.Line("  Watching:     yes, messages are offered to the open session first")
	} else {
		c.Line("  Watching:     no, messages go to background runs at once (start relay:agent:live-session:watch)")
	}
}

// printSettings prints the background mode and unprotected pushes.
func printSettings(c *console.Console, settings mcpproxy.DeliverySettings) {
	if settings.BackgroundDirectory != "" {
		c.Linef("  Background:   %s in %s, peers %s", settings.BackgroundMode, settings.BackgroundDirectory, formatPeers(settings.BackgroundPeers))
	} else {
		c.Linef("  Background:   %s", settings.BackgroundMode)
	}
	if settings.AllowUnprotectedLive {
		c.Linef("  Unprotected:  pushes allowed from peers %s", formatPeers(settings.UnprotectedLivePeers))
	}
	if len(settings.WorkPeers) > 0 {
		c.Linef("  Work from:    peers %s", formatPeers(settings.WorkPeers))
	}
}

// printRecent prints the latest deliveries, newest last.
func printRecent(c *console.Console, records []mcpproxy.DeliveryRecord) {
	if len(records) == 0 {
		c.Line("  Recent:       none")
		return
	}
	c.Line("  Recent:")
	for _, record := range records {
		c.Linef("    %s  message %d  %s  %s", record.StartedAt.Local().Format("Jan 02 15:04"), record.MessageID, record.Outcome, deliveryHow(record))
	}
}

// deliveryHow joins the reply mode and any fallback reason.
func deliveryHow(record mcpproxy.DeliveryRecord) string {
	parts := []string{string(record.ReplyMode)}
	for _, reason := range []string{string(record.LiveFallbackReason), string(record.FallbackReason), string(record.FullFallbackReason)} {
		if reason != "" {
			parts = append(parts, reason)
		}
	}
	return strings.Join(parts, ", ")
}

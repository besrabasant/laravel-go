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

// staleNote names bridges that run a replaced binary.
func staleNote(bridges []bridgescan.Bridge) string {
	var stale []string
	for _, bridge := range bridges {
		if bridge.Stale {
			stale = append(stale, fmt.Sprint(bridge.PID))
		}
	}
	if len(stale) == 0 {
		return ""
	}
	return fmt.Sprintf(", %d on a replaced binary (PID %s; they hand over or restart with their session)", len(stale), strings.Join(stale, ", "))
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

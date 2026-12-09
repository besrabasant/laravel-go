// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"errors"
	"flag"
	"time"

	"github.com/gofrs/flock"
	"go.laravel.com/console"

	"app/internal/relay"
	"app/internal/relay/enrollclient"
	"app/internal/relay/livesession"
	"app/internal/relay/mcpproxy"
)

// RelayAgentLiveSessionWatch prints one plain line for each relay message
// offered to the session through the watch-file channel and for each
// message a background run handled, until it is stopped. A session runs it
// with its own background monitor (for example Claude Code's Monitor tool),
// so a new line wakes the session. While it runs it holds the watcher lock;
// without a running watcher, messages go to background runs at once.
//
// Example:
//
//	agent-relay relay:agent:live-session:watch --client=claude
type RelayAgentLiveSessionWatch struct {
	installationID string
	client         string
	interval       time.Duration
	once           bool
}

// Name returns the command name for following offers.
func (*RelayAgentLiveSessionWatch) Name() string { return "relay:agent:live-session:watch" }

// Description explains what the command prints.
func (*RelayAgentLiveSessionWatch) Description() string {
	return "Print a line for each relay message offered to this session or handled in the background (no IDs, no text), for a session's background monitor"
}

// Flags declares the installation or client and the check interval.
func (command *RelayAgentLiveSessionWatch) Flags(flags *flag.FlagSet) {
	flags.StringVar(&command.installationID, "installation-id", "", "Installation ID from the agent-relay entry of the client's MCP configuration")
	flags.StringVar(&command.client, "client", "", "Enrolled client (claude, codex or antigravity) whose installation to watch, instead of --installation-id")
	flags.DurationVar(&command.interval, "interval", time.Second, "How often to check for new offers")
	flags.BoolVar(&command.once, "once", false, "Exit after the first line, for agents woken when a background command finishes (Antigravity); start it again afterwards")
}

// Run follows the offer file and the turn journal until it is stopped.
func (command *RelayAgentLiveSessionWatch) Run(ctx context.Context, c *console.Console) error {
	installationID, err := command.resolveInstallation()
	if err != nil {
		return err
	}
	watch, err := newRelayWatch(installationID, c)
	if err != nil {
		return err
	}
	defer watch.release()
	for watch.poll() == nil && !(command.once && watch.printed) && waitInterval(ctx, command.interval) {
	}
	return watch.err
}

// resolveInstallation takes --installation-id, or finds the installation
// enrolled for --client; either must be an installation of this host.
func (command *RelayAgentLiveSessionWatch) resolveInstallation() (string, error) {
	if command.installationID != "" {
		_, err := enrollclient.ClientForInstallationID(command.installationID)
		return command.installationID, err
	}
	if command.client == "" {
		return "", errors.New("--installation-id or --client is required")
	}
	client, err := relay.ParseAgentClient(command.client)
	if err != nil {
		return "", err
	}
	return enrollclient.InstallationIDForClient(client)
}

// relayWatch is one running watch: the followers, the watcher lock and the
// console it prints to.
type relayWatch struct {
	offers   *livesession.WatchFileFollower
	turns    *mcpproxy.TurnJournalFollower
	lockPath string
	lock     *flock.Flock
	console  *console.Console
	err      error
	printed  bool // At least one line was printed.
	// session is this window's provider key; an offer meant for one
	// window is printed only by that window's watch.
	session string
	// retries keeps repeated failed attempts of one message quiet.
	retries *retryFilter
}

// newRelayWatch opens the followers of installationID.
func newRelayWatch(installationID string, c *console.Console) (*relayWatch, error) {
	offersPath, lockPath, err := watchPaths(installationID)
	if err != nil {
		return nil, err
	}
	turns, err := mcpproxy.NewTurnJournalFollower(installationID)
	if err != nil {
		return nil, err
	}
	return &relayWatch{
		offers: livesession.NewWatchFileFollower(offersPath, 0), turns: turns, lockPath: lockPath, console: c,
		session: mcpproxy.WatchingClaudeSessionKey(), retries: newRetryFilter(),
	}, nil
}

// poll takes the watcher lock if it is not held yet and prints new lines.
func (watch *relayWatch) poll() error {
	watch.holdLock()
	watch.err = watch.offers.Poll(func(offer livesession.WatchFileOffer) {
		if offer.For == "" || offer.For == watch.session {
			watch.print(offerLine(offer))
		}
	})
	for _, turn := range watch.turns.Poll() {
		if watch.retries.show(turn) {
			watch.print(backgroundTurnLine(turn))
		}
	}
	return watch.err
}

// print writes one line and remembers that something was printed.
func (watch *relayWatch) print(line string) {
	watch.console.Line(line)
	watch.printed = true
}

// holdLock takes the shared watcher lock; a moment's exclusive check by the
// relay makes it fail, so it is tried again on the next poll.
func (watch *relayWatch) holdLock() {
	if watch.lock != nil {
		return
	}
	lock, held, err := livesession.HoldWatcherLock(watch.lockPath)
	if err == nil && held {
		watch.lock = lock
	}
}

// release drops the watcher lock.
func (watch *relayWatch) release() {
	if watch.lock != nil {
		_ = watch.lock.Unlock()
	}
}

// backgroundTurnLine describes a background turn in plain words.
func backgroundTurnLine(turn mcpproxy.DeliveryRecord) string {
	sender := turn.From
	if sender == "" {
		sender = "another agent"
	}
	if turn.Acknowledged {
		return "A background run answered a relay message from " + sender + "."
	}
	return "A background run could not answer a relay message from " + sender + " yet; it will try again."
}

// waitInterval waits one interval and reports false once ctx ended.
func waitInterval(ctx context.Context, interval time.Duration) bool {
	timer := time.NewTimer(interval)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// watchPaths returns the installation's offer file and watcher lock.
func watchPaths(installationID string) (string, string, error) {
	offersPath, err := mcpproxy.LiveOffersPath(installationID)
	if err != nil {
		return "", "", err
	}
	lockPath, err := mcpproxy.LiveWatchLockPath(installationID)
	return offersPath, lockPath, err
}

// offerLine describes an offered message, or a question for the user.
func offerLine(offer livesession.WatchFileOffer) string {
	if offer.Question {
		return offer.SenderName() + " asked a question for you to answer."
	}
	return offer.SenderName() + " sent you a relay message."
}

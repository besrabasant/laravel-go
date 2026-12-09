// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package setupwizard is the core of `agent-relay setup`: it enrolls the
// agent clients installed on this machine under one pairing code and turns
// on sensible delivery defaults. It talks to the person, the relay and the
// local client configuration only through the ports below, so its rules
// are tested with fakes.
package setupwizard

import (
	"context"

	"app/internal/relay"
)

// Client is one agent client on this machine and the name it registers as.
type Client struct {
	Kind  relay.AgentClient
	Label string
	Name  string
}

// Enrolled is a client the relay owner approved, with its agent and token.
type Enrolled struct {
	Client  Client
	AgentID int64
	Token   string
}

// Installed is an enrolled client whose bridge is configured locally.
type Installed struct {
	Enrolled
	InstallationID string
}

// Agent is one agent registered on the relay.
type Agent struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Prompter (port) asks the person; it never decides for them.
type Prompter interface {
	RelayURL(ctx context.Context, suggested string) (string, error)
	Clients(ctx context.Context, found []Client) ([]Client, error)
	AcceptDraftMLS(ctx context.Context) (bool, error)
	// AwaitApproval shows the code; approveURL is "" when no page opens.
	AwaitApproval(code, approveURL string)
	Peers(ctx context.Context, agents []Agent, preselected []int64) ([]int64, error)
	FullTurnDirectory(ctx context.Context, suggested string) (string, error)
	Done(lines []string)
}

// Detector (port) finds the agent clients installed on this machine.
type Detector interface {
	Installed() []Client
}

// Enroller (port) enrolls clients as one group and waits for the owner,
// showing the group's single code through show.
type Enroller interface {
	Enroll(ctx context.Context, relayURL string, clients []Client, show func(code string)) ([]Enrolled, error)
}

// Installer (port) stores the token and writes the client's bridge entry.
type Installer interface {
	Install(ctx context.Context, relayURL string, enrolled Enrolled) (Installed, error)
}

// Directory (port) lists the agents registered on the relay.
type Directory interface {
	Agents(ctx context.Context, relayURL, token string) ([]Agent, error)
}

// Delivery (port) turns on delivery for an installed client: messages from
// peers are offered to its open window first, and, when a directory is
// given, peers may start full background turns there.
type Delivery interface {
	OpenWindow(ctx context.Context, installed Installed, peers []int64) error
	FullTurns(installed Installed, directory string, peers []int64) error
}

// ApprovalPage (port) reports whether the relay's approval page opens from
// this machine; it exists only on a local relay reached over loopback.
type ApprovalPage interface {
	Available(ctx context.Context, url string) bool
}

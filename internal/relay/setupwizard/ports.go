// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package setupwizard is the core of `agent-relay setup`: it enrolls the
// agent clients installed on this machine under one pairing code, keeps
// the ones already connected, and turns on sensible delivery defaults. It
// talks to the person, the relay and the local client configuration only
// through the ports below, so its rules are tested with fakes.
package setupwizard

import "context"

// Prompter (port) asks the person; it never decides for them.
type Prompter interface {
	RelayURL(ctx context.Context, suggested string) (string, error)
	Clients(ctx context.Context, found []Client) ([]Client, error)
	AcceptDraftMLS(ctx context.Context) (bool, error)
	// Reconnect asks which apps set up for this relay (connected or not
	// checkable) to enroll again as new agents anyway; none is the default.
	Reconnect(ctx context.Context, found Found) ([]Client, error)
	// AwaitApproval shows the code; approveURL is "" when no page opens.
	AwaitApproval(code, approveURL string)
	Peers(ctx context.Context, agents []Agent, preselected []int64) ([]int64, error)
	// WorkPeers asks which of the offered agents may also assign work,
	// with the preselected ones ticked.
	WorkPeers(ctx context.Context, offered []Agent, preselected []int64) ([]int64, error)
	// FullTurnDirectory asks whether background runs may use the normal
	// tools, "yes" by default when on, and in which folder.
	FullTurnDirectory(ctx context.Context, suggested string, on bool) (string, error)
	Done(summary Summary)
}

// Detector (port) finds the agent clients installed on this machine.
type Detector interface {
	Installed() []Client
}

// Connections (port) finds which of the chosen clients are already
// connected to this relay on this machine (an installation, a stored token
// the relay still accepts, the agent it belongs to and its current
// delivery), and which are set up for this relay but could not be checked.
type Connections interface {
	Connected(ctx context.Context, relayURL string, clients []Client) (Found, error)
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
// peers are offered to its open window first, and Save replaces the
// client's delivery settings with the plan in one write.
type Delivery interface {
	OpenWindow(ctx context.Context, installed Installed, peers []int64) error
	Save(installed Installed, plan DeliveryPlan) error
}

// Checkup (port) runs the doctor's checks on one configured app.
type Checkup interface {
	Check(ctx context.Context, installed Installed) Health
}

// ApprovalPage (port) reports whether the relay's approval page opens from
// this machine; it exists only on a local relay reached over loopback.
type ApprovalPage interface {
	Available(ctx context.Context, url string) bool
}

// Ports are the adapters a [Wizard] needs; every one is required.
type Ports struct {
	Prompter    Prompter
	Detector    Detector
	Connections Connections
	Enroller    Enroller
	Installer   Installer
	Directory   Directory
	Delivery    Delivery
	Checkup     Checkup
}

// SPDX-License-Identifier: MIT
// Version: 1.0.0

package setupwizard

import "app/internal/relay"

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

// Connection is a chosen app already connected to this relay on this
// machine, with the delivery it has now; Current.Peers joins its
// live-session peers and its background peers.
type Connection struct {
	Installed
	Current DeliveryPlan
}

// Unchecked is a chosen app set up for this relay whose connection could
// not be checked (missing token, relay unreachable, unreadable settings).
type Unchecked struct {
	Client Client
	Reason string
}

// Found is what [Connections] found among the chosen apps; an app in
// neither list is not set up for this relay on this machine.
type Found struct {
	Connected []Connection
	Unchecked []Unchecked
}

// Empty reports whether no chosen app is set up for this relay here.
func (found Found) Empty() bool { return len(found.Connected) == 0 && len(found.Unchecked) == 0 }

// Agent is one agent registered on the relay.
type Agent struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// DeliveryPlan is everything setup decides about one app's delivery
// settings, saved in one write: full background turns in Directory for
// Peers (none when Directory is ""), and the WorkPeers that may assign work.
type DeliveryPlan struct {
	Directory string
	Peers     []int64
	WorkPeers []int64
}

// Health is what the doctor's checks found for one app; no problems means
// the app is ready. Each problem says what is wrong and how to fix it.
type Health struct {
	Problems []string
}

// OK reports whether every check passed.
func (health Health) OK() bool { return len(health.Problems) == 0 }

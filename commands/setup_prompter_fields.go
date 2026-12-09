// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"slices"

	"charm.land/huh/v2"

	"app/internal/relay"
	"app/internal/relay/setupwizard"
)

// clientOptions lists the found apps, all selected, with the name each joins as.
func clientOptions(found []setupwizard.Client) []huh.Option[relay.AgentClient] {
	options := make([]huh.Option[relay.AgentClient], 0, len(found))
	for _, client := range found {
		label := client.Label + " — joins as \"" + client.Name + "\""
		options = append(options, huh.NewOption(label, client.Kind).Selected(true))
	}
	return options
}

// clientSelectionField asks which found apps to connect.
func clientSelectionField(found []setupwizard.Client, selected *[]relay.AgentClient) *huh.MultiSelect[relay.AgentClient] {
	return huh.NewMultiSelect[relay.AgentClient]().Title("Connect which agent apps?").Options(clientOptions(found)...).Value(selected)
}

// agentOptions lists the relay's agents, with the preselected ones ticked.
func agentOptions(agents []setupwizard.Agent, selected []int64) []huh.Option[int64] {
	options := make([]huh.Option[int64], 0, len(agents))
	for _, agent := range agents {
		options = append(options, huh.NewOption(agent.Name, agent.ID).Selected(slices.Contains(selected, agent.ID)))
	}
	return options
}

// agentSelectionField asks which agents may message the new apps.
func agentSelectionField(agents []setupwizard.Agent, defaults []int64, selected *[]int64) *huh.MultiSelect[int64] {
	return huh.NewMultiSelect[int64]().Title("Which agents may message these apps in their open window?").
		Description("Their messages appear in your open session first. You can change this later by running setup again.").
		Options(agentOptions(agents, defaults)...).Value(selected)
}

// selectedClients keeps the found apps that were ticked, in their found order.
func selectedClients(found []setupwizard.Client, selected []relay.AgentClient) []setupwizard.Client {
	clients := make([]setupwizard.Client, 0, len(selected))
	for _, client := range found {
		if slices.Contains(selected, client.Kind) {
			clients = append(clients, client)
		}
	}
	return clients
}

// reconnectSelectionField asks which apps set up for this relay to
// enroll again as new agents.
func reconnectSelectionField(found setupwizard.Found, selected *[]relay.AgentClient) *huh.MultiSelect[relay.AgentClient] {
	options := make([]huh.Option[relay.AgentClient], 0, len(found.Connected)+len(found.Unchecked))
	for _, one := range found.Connected {
		options = append(options, huh.NewOption(one.Client.Label+" — connected as \""+one.Client.Name+"\"", one.Client.Kind))
	}
	for _, one := range found.Unchecked {
		options = append(options, huh.NewOption(one.Client.Label+" — could not be checked: "+one.Reason, one.Client.Kind))
	}
	return huh.NewMultiSelect[relay.AgentClient]().Title("Reconnect any of these apps as new agents?").
		Description("They are set up for this relay. Unticked connected apps keep their agent and settings; unticked apps that could not be checked are left as they are. A new agent gets a new ID that peers must add again.").
		Options(options...).Value(selected)
}

// foundClients is the client of each app set up for this relay.
func foundClients(found setupwizard.Found) []setupwizard.Client {
	clients := make([]setupwizard.Client, 0, len(found.Connected)+len(found.Unchecked))
	for _, one := range found.Connected {
		clients = append(clients, one.Client)
	}
	for _, one := range found.Unchecked {
		clients = append(clients, one.Client)
	}
	return clients
}

// workPeerSelectionField asks which offered agents may also assign work.
func workPeerSelectionField(offered []setupwizard.Agent, preselected []int64, selected *[]int64) *huh.MultiSelect[int64] {
	return huh.NewMultiSelect[int64]().Title("Which of these agents may also assign work?").
		Description("Their messages ask the open window to carry the request out, within your rules and approvals. The others' messages are only answered.").
		Options(agentOptions(offered, preselected)...).Value(selected)
}

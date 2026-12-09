// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"

	"app/internal/relay"
	"app/internal/relay/setupwizard"
)

func TestClientSelectionRespondsToBubbleTeaNavigationAndToggle(t *testing.T) {
	found := []setupwizard.Client{{Kind: relay.ClientClaude, Label: "Claude Code", Name: "Claude"}, {Kind: relay.ClientCodex, Label: "Codex", Name: "Codex"}}
	selected := []relay.AgentClient{}
	field := clientSelectionField(found, &selected)
	form := huh.NewForm(huh.NewGroup(field))
	form.Init()
	updated, _ := form.Update(tea.KeyPressMsg(tea.Key{Code: tea.KeyDown}))
	form = updated.(*huh.Form)
	updated, _ = form.Update(tea.KeyPressMsg(tea.Key{Code: 'x', Text: "x"}))
	form = updated.(*huh.Form)
	if got := selectedClients(found, selected); len(got) != 1 || got[0].Kind != relay.ClientClaude {
		t.Fatalf("selected clients = %#v, want Claude only", got)
	}
}

func TestAgentSelectionPreservesPreselectedPeers(t *testing.T) {
	selected := []int64{2}
	field := agentSelectionField([]setupwizard.Agent{{ID: 1, Name: "first"}, {ID: 2, Name: "second"}}, selected, &selected)
	field.Focus()
	if len(selected) != 1 || selected[0] != 2 {
		t.Fatalf("default peers = %v, want [2]", selected)
	}
}

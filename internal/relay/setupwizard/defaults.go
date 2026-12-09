// SPDX-License-Identifier: MIT
// Version: 1.0.0

package setupwizard

import (
	"context"
	"slices"
)

// choices are the person's delivery answers for every app of the run.
type choices struct {
	peers, workPeers []int64
	directory        string
}

// planFor is one app's plan: the choices without the app itself, and full
// background turns only when a folder was given and a peer remains.
func (answers choices) planFor(one Installed) DeliveryPlan {
	plan := DeliveryPlan{Peers: others(one, answers.peers), WorkPeers: others(one, answers.workPeers)}
	if answers.directory != "" && len(plan.Peers) > 0 {
		plan.Directory = answers.directory
	}
	return plan
}

// checkedApp is one configured app and what the checks found.
type checkedApp struct {
	app    Installed
	health Health
}

// turnOnDefaults asks the delivery questions, saves every app's delivery
// in one write each, checks every app and shows the summary.
func (wizard *Wizard) turnOnDefaults(ctx context.Context, relayURL string, apps configuredApps) error {
	all := apps.all()
	answers, err := wizard.askChoices(ctx, relayURL, all)
	if err != nil {
		return err
	}
	for _, one := range all {
		if err := wizard.deliver(ctx, one, answers.planFor(one)); err != nil {
			return err
		}
	}
	wizard.prompt.Done(summary(apps, answers, wizard.checkAll(ctx, all)))
	return nil
}

// askChoices asks for peers by name (the apps of this run preselected),
// the peers that may assign work, and the folder for full turns.
func (wizard *Wizard) askChoices(ctx context.Context, relayURL string, all []Installed) (choices, error) {
	agents, err := wizard.directory.Agents(ctx, relayURL, all[0].Token)
	if err != nil {
		return choices{}, err
	}
	peers, err := wizard.prompt.Peers(ctx, agents, agentIDs(all))
	if err != nil {
		return choices{}, err
	}
	workPeers, err := wizard.askWorkPeers(ctx, agents, peers)
	if err != nil {
		return choices{}, err
	}
	directory, err := wizard.prompt.FullTurnDirectory(ctx, wizard.SuggestedDirectory)
	return choices{peers: peers, workPeers: workPeers, directory: directory}, err
}

// askWorkPeers offers only the chosen peers and keeps only those, so an
// agent that may not message the apps can never assign them work.
func (wizard *Wizard) askWorkPeers(ctx context.Context, agents []Agent, peers []int64) ([]int64, error) {
	if len(peers) == 0 {
		return nil, nil
	}
	offered := slices.DeleteFunc(slices.Clone(agents), func(agent Agent) bool { return !slices.Contains(peers, agent.ID) })
	chosen, err := wizard.prompt.WorkPeers(ctx, offered)
	return slices.DeleteFunc(chosen, func(id int64) bool { return !slices.Contains(peers, id) }), err
}

// deliver turns on open-window delivery and saves the delivery settings.
func (wizard *Wizard) deliver(ctx context.Context, one Installed, plan DeliveryPlan) error {
	if err := wizard.delivery.OpenWindow(ctx, one, plan.Peers); err != nil {
		return err
	}
	return wizard.delivery.Save(one, plan)
}

// checkAll runs the checks on every configured app.
func (wizard *Wizard) checkAll(ctx context.Context, all []Installed) []checkedApp {
	checked := make([]checkedApp, 0, len(all))
	for _, one := range all {
		checked = append(checked, checkedApp{app: one, health: wizard.checkup.Check(ctx, one)})
	}
	return checked
}

// agentIDs is the agent of each app.
func agentIDs(all []Installed) []int64 {
	ids := make([]int64, 0, len(all))
	for _, one := range all {
		ids = append(ids, one.AgentID)
	}
	return ids
}

// others is ids without the app's own agent.
func others(one Installed, ids []int64) []int64 {
	return slices.DeleteFunc(slices.Clone(ids), func(id int64) bool { return id == one.AgentID })
}

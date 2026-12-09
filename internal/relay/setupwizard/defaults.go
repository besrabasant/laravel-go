// SPDX-License-Identifier: MIT
// Version: 1.0.0

package setupwizard

import (
	"context"
	"slices"
)

// checkedApp is one configured app and what the checks found.
type checkedApp struct {
	app    Installed
	health Health
}

// turnOnDefaults asks the delivery questions, saves every app's delivery
// in one write each, checks every app and shows the summary.
func (wizard *Wizard) turnOnDefaults(ctx context.Context, relayURL string, apps configuredApps) error {
	all := apps.all()
	if len(all) == 0 {
		wizard.prompt.Done(summary(apps, choices{}, nil))
		return nil
	}
	answers, err := wizard.askChoices(ctx, relayURL, apps)
	if err != nil {
		return err
	}
	if err := wizard.deliverAll(ctx, all, answers); err != nil {
		return err
	}
	wizard.prompt.Done(summary(apps, answers, wizard.checkAll(ctx, all)))
	return nil
}

// askChoices asks the delivery questions, each defaulting to what the
// kept apps have now, so accepting the defaults changes nothing for them.
func (wizard *Wizard) askChoices(ctx context.Context, relayURL string, apps configuredApps) (choices, error) {
	current := currentDelivery(apps.kept)
	peers, workPeers, err := wizard.askPeers(ctx, relayURL, apps.all(), current)
	if err != nil {
		return choices{}, err
	}
	directory, err := wizard.askDirectory(ctx, current.Directory)
	return choices{peers: peers, workPeers: workPeers, directory: directory}, err
}

// askPeers asks for peers by name, the apps of this run and the kept
// apps' current peers preselected, then for the peers that assign work.
func (wizard *Wizard) askPeers(ctx context.Context, relayURL string, all []Installed, current DeliveryPlan) ([]int64, []int64, error) {
	agents, err := wizard.directory.Agents(ctx, relayURL, all[0].Token)
	if err != nil {
		return nil, nil, err
	}
	peers, err := wizard.prompt.Peers(ctx, agents, union(agentIDs(all), current.Peers))
	if err != nil {
		return nil, nil, err
	}
	workPeers, err := wizard.askWorkPeers(ctx, agents, peers, current.WorkPeers)
	return peers, workPeers, err
}

// askWorkPeers offers the chosen peers and the current work peers, and
// keeps only those, so an agent nobody picked can never assign work.
func (wizard *Wizard) askWorkPeers(ctx context.Context, agents []Agent, peers, current []int64) ([]int64, error) {
	allowed := union(peers, current)
	if len(allowed) == 0 {
		return nil, nil
	}
	offered := slices.DeleteFunc(slices.Clone(agents), func(agent Agent) bool { return !slices.Contains(allowed, agent.ID) })
	chosen, err := wizard.prompt.WorkPeers(ctx, offered, current)
	return only(chosen, allowed), err
}

// askDirectory defaults to the current full-turn folder, answered "yes",
// or else to the suggested folder, answered "no".
func (wizard *Wizard) askDirectory(ctx context.Context, current string) (string, error) {
	if current == "" {
		return wizard.prompt.FullTurnDirectory(ctx, wizard.SuggestedDirectory, false)
	}
	return wizard.prompt.FullTurnDirectory(ctx, current, true)
}

// deliverAll turns on delivery for every app.
func (wizard *Wizard) deliverAll(ctx context.Context, all []Installed, answers choices) error {
	for _, one := range all {
		if err := wizard.deliver(ctx, one, answers.planFor(one)); err != nil {
			return err
		}
	}
	return nil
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

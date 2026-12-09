// SPDX-License-Identifier: MIT
// Version: 1.0.0

package setupwizard

import "slices"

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

// currentDelivery joins what the kept apps have now, the defaults of the
// questions: every peer and work peer, and the first full-turn folder.
func currentDelivery(kept []Connection) DeliveryPlan {
	var current DeliveryPlan
	for _, one := range kept {
		current.Peers = union(current.Peers, one.Current.Peers)
		current.WorkPeers = union(current.WorkPeers, one.Current.WorkPeers)
		if current.Directory == "" {
			current.Directory = one.Current.Directory
		}
	}
	return current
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

// union is first followed by the ids of second it lacks, in order.
func union(first, second []int64) []int64 {
	joined := slices.Clone(first)
	for _, id := range second {
		if !slices.Contains(joined, id) {
			joined = append(joined, id)
		}
	}
	return joined
}

// only keeps the ids in allowed.
func only(ids, allowed []int64) []int64 {
	return slices.DeleteFunc(slices.Clone(ids), func(id int64) bool { return !slices.Contains(allowed, id) })
}

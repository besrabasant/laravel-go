package integrations

import _ "embed"

//go:embed skills/agent-relay/SKILL.md
var agentRelaySkill []byte

func AgentRelaySkill() []byte {
	return append([]byte(nil), agentRelaySkill...)
}

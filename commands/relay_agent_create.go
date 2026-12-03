package commands

import (
	"context"
	"errors"
	"flag"

	"go.laravel.com/console"

	"app/services"
)

type RelayAgentCreate struct {
	name string
}

func (*RelayAgentCreate) Name() string { return "relay:agent:create" }

func (*RelayAgentCreate) Description() string { return "Provision an agent and issue its bearer token" }

func (command *RelayAgentCreate) Flags(flags *flag.FlagSet) {
	flags.StringVar(&command.name, "name", "", "Agent name")
}

func (command *RelayAgentCreate) Run(ctx context.Context, c *console.Console) error {
	agent, token, err := services.From(ctx).Relay.CreateAgent(ctx, command.name)
	if err != nil {
		return err
	}

	c.Successf("Provisioned agent %q (ID %d).", agent.Name, agent.ID)
	c.Linef("Token ID: %d", token.ID)
	c.Linef("Bearer token (shown once): %s", token.Secret)
	c.Line("Store this token in the agent client's secret configuration.")
	return nil
}

type RelayAgentRevokeToken struct {
	tokenID int64
}

type RelayAgentIssueToken struct {
	agentID int64
}

func (*RelayAgentIssueToken) Name() string { return "relay:agent:issue-token" }

func (*RelayAgentIssueToken) Description() string { return "Issue a new bearer token for an agent" }

func (command *RelayAgentIssueToken) Flags(flags *flag.FlagSet) {
	flags.Int64Var(&command.agentID, "agent-id", 0, "Agent ID")
}

func (command *RelayAgentIssueToken) Run(ctx context.Context, c *console.Console) error {
	if command.agentID <= 0 {
		return errors.New("a positive --agent-id is required")
	}
	token, err := services.From(ctx).Relay.IssueToken(ctx, command.agentID)
	if err != nil {
		return err
	}
	c.Successf("Issued token %d for agent %d.", token.ID, token.AgentID)
	c.Linef("Bearer token (shown once): %s", token.Secret)
	c.Line("Store this token in the agent client's secret configuration.")
	return nil
}

func (*RelayAgentRevokeToken) Name() string { return "relay:agent:revoke-token" }

func (*RelayAgentRevokeToken) Description() string { return "Revoke an agent bearer token" }

func (command *RelayAgentRevokeToken) Flags(flags *flag.FlagSet) {
	flags.Int64Var(&command.tokenID, "id", 0, "Token ID")
}

func (command *RelayAgentRevokeToken) Run(ctx context.Context, c *console.Console) error {
	if command.tokenID <= 0 {
		return errors.New("a positive token --id is required")
	}
	if err := services.From(ctx).Relay.RevokeToken(ctx, command.tokenID); err != nil {
		return err
	}
	c.Successf("Revoked token %d.", command.tokenID)
	return nil
}

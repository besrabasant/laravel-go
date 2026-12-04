package commands

import (
	"context"
	"errors"
	"flag"
	"time"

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

type RelayAgentTokens struct {
	agentID int64
}

func (*RelayAgentTokens) Name() string { return "relay:agent:tokens" }

func (*RelayAgentTokens) Description() string {
	return "List an agent's token IDs and status without revealing credentials"
}

func (command *RelayAgentTokens) Flags(flags *flag.FlagSet) {
	flags.Int64Var(&command.agentID, "agent-id", 0, "Agent ID")
}

func (command *RelayAgentTokens) Run(ctx context.Context, c *console.Console) error {
	if command.agentID <= 0 {
		return errors.New("a positive --agent-id is required")
	}
	agent, err := services.From(ctx).Relay.Agent(ctx, command.agentID)
	if err != nil {
		return err
	}
	tokens, err := services.From(ctx).Relay.Tokens(ctx, command.agentID)
	if err != nil {
		return err
	}
	if len(tokens) == 0 {
		c.Linef("No tokens are registered for %q.", agent.Name)
		return nil
	}
	c.Linef("Token metadata for %q:", agent.Name)
	for _, token := range tokens {
		status := "active"
		if token.RevokedAt != nil {
			status = "revoked"
		}
		c.Linef("ID %d  %s  created %s", token.ID, status, token.CreatedAt.Format(time.RFC3339))
	}
	return nil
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

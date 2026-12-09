// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

func (s *Service) CreateAgent(ctx context.Context, name string) (Agent, IssuedToken, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 80 {
		return Agent{}, IssuedToken{}, fmt.Errorf("%w: agent name must be 1 to 80 characters", ErrInvalid)
	}
	secret, hash, err := newToken()
	if err != nil {
		return Agent{}, IssuedToken{}, fmt.Errorf("generate agent token: %w", err)
	}
	agent, tokenID, err := s.agents.CreateAgent(ctx, name, hash)
	if err != nil {
		return Agent{}, IssuedToken{}, err
	}
	return agent, IssuedToken{ID: tokenID, AgentID: agent.ID, Secret: secret}, nil
}

func (s *Service) Authenticate(ctx context.Context, secret string) (Agent, error) {
	if len(secret) < 16 || len(secret) > 128 {
		return Agent{}, ErrForbidden
	}

	hash := sha256.Sum256([]byte(secret))
	agent, err := s.agents.FindByTokenHash(ctx, hex.EncodeToString(hash[:]))
	if errors.Is(err, ErrNotFound) {
		return Agent{}, ErrForbidden
	}
	return agent, err
}

func (s *Service) Agent(ctx context.Context, id int64) (Agent, error) {
	return s.agents.Find(ctx, id)
}

func (s *Service) Agents(ctx context.Context) ([]Agent, error) {
	return s.agents.List(ctx)
}

func (s *Service) Tokens(ctx context.Context, agentID int64) ([]AgentToken, error) {
	if agentID <= 0 {
		return nil, fmt.Errorf("%w: agent ID must be positive", ErrInvalid)
	}
	if _, err := s.agents.Find(ctx, agentID); err != nil {
		return nil, err
	}
	return s.agents.ListTokens(ctx, agentID)
}

func (s *Service) RevokeToken(ctx context.Context, id int64) error {
	return s.agents.RevokeToken(ctx, id)
}

func (s *Service) IssueToken(ctx context.Context, agentID int64) (IssuedToken, error) {
	secret, hash, err := newToken()
	if err != nil {
		return IssuedToken{}, fmt.Errorf("generate agent token: %w", err)
	}
	tokenID, err := s.agents.IssueToken(ctx, agentID, hash)
	if err != nil {
		return IssuedToken{}, err
	}
	return IssuedToken{ID: tokenID, AgentID: agentID, Secret: secret}, nil
}

func newToken() (string, string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", "", err
	}

	secret := "relay_" + base64.RawURLEncoding.EncodeToString(bytes)
	hash := sha256.Sum256([]byte(secret))
	return secret, hex.EncodeToString(hash[:]), nil
}

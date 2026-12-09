// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
)

func (s *Service) PublishKeyPackage(ctx context.Context, agentID int64, encoded string) (MLSKeyPackage, error) {
	return s.publishKeyPackage(ctx, agentID, encoded, false)
}

func (s *Service) ReplaceKeyPackage(ctx context.Context, agentID int64, encoded string) (MLSKeyPackage, error) {
	return s.publishKeyPackage(ctx, agentID, encoded, true)
}

func (s *Service) publishKeyPackage(ctx context.Context, agentID int64, encoded string, replace bool) (MLSKeyPackage, error) {
	wire, err := checkedKeyPackage(agentID, encoded)
	if err != nil {
		return MLSKeyPackage{}, err
	}
	if _, err := s.agents.Find(ctx, agentID); err != nil {
		return MLSKeyPackage{}, err
	}
	hash := sha256.Sum256(wire)
	now := date.Now(ctx)
	if replace {
		return s.keyPackages.ReplaceKeyPackage(ctx, agentID, hex.EncodeToString(hash[:]), encoded, now.Add(7*24*time.Hour), now)
	}
	return s.keyPackages.PublishKeyPackage(ctx, agentID, hex.EncodeToString(hash[:]), encoded, now.Add(7*24*time.Hour), now)
}

// checkedKeyPackage returns the key package's wire bytes once the agent
// and the encoding are valid.
func checkedKeyPackage(agentID int64, encoded string) ([]byte, error) {
	if agentID <= 0 {
		return nil, ErrForbidden
	}
	if len(encoded) == 0 || len(encoded) > 88*1024 {
		return nil, fmt.Errorf("%w: key package must encode 1 to 65536 bytes", ErrInvalid)
	}
	wire, ok := canonicalWire(encoded)
	if !ok {
		return nil, fmt.Errorf("%w: key package must be canonical base64", ErrInvalid)
	}
	return wire, nil
}

// canonicalWire decodes canonical base64 of 1 to 64 KiB.
func canonicalWire(encoded string) ([]byte, bool) {
	wire, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(wire) == 0 || len(wire) > 64*1024 || base64.StdEncoding.EncodeToString(wire) != encoded {
		return nil, false
	}
	return wire, true
}

func (s *Service) ConsumeKeyPackage(ctx context.Context, requesterID, conversationID, targetAgentID int64) (MLSKeyPackage, error) {
	_, requestHash, err := newToken()
	if err != nil {
		return MLSKeyPackage{}, fmt.Errorf("generate KeyPackage request ID: %w", err)
	}
	return s.ConsumeKeyPackageRequest(ctx, requesterID, conversationID, targetAgentID, requestHash)
}

func (s *Service) ConsumeKeyPackageRequest(ctx context.Context, requesterID, conversationID, targetAgentID int64, requestID string) (MLSKeyPackage, error) {
	if requesterID <= 0 || targetAgentID <= 0 || conversationID <= 0 || requesterID == targetAgentID {
		return MLSKeyPackage{}, fmt.Errorf("%w: valid conversation and distinct agent IDs are required", ErrInvalid)
	}
	requestID, err := checkedRequestID(requestID)
	if err != nil {
		return MLSKeyPackage{}, err
	}
	if err := s.requireMember(ctx, conversationID, requesterID); err != nil {
		return MLSKeyPackage{}, err
	}
	if err := s.requireMember(ctx, conversationID, targetAgentID); err != nil {
		return MLSKeyPackage{}, err
	}
	return s.keyPackages.ConsumeKeyPackageRequest(ctx, requesterID, conversationID, targetAgentID, requestID, date.Now(ctx))
}

// checkedRequestID returns the trimmed request ID: 64 hexadecimal characters.
func checkedRequestID(requestID string) (string, error) {
	requestID = strings.TrimSpace(requestID)
	if len(requestID) != 64 {
		return "", fmt.Errorf("%w: KeyPackage request ID must be 64 hexadecimal characters", ErrInvalid)
	}
	if _, err := hex.DecodeString(requestID); err != nil {
		return "", fmt.Errorf("%w: KeyPackage request ID must be hexadecimal", ErrInvalid)
	}
	return requestID, nil
}

func (s *Service) PruneKeyPackages(ctx context.Context, retention time.Duration) (int64, error) {
	if retention < 0 {
		return 0, fmt.Errorf("%w: key package retention cannot be negative", ErrInvalid)
	}
	return s.keyPackages.PruneKeyPackages(ctx, date.Now(ctx).Add(-retention))
}

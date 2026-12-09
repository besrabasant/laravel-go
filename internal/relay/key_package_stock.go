// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"context"
	"errors"
	"time"

	"go.laravel.com/date"
)

// KeyPackageStock is how many unused, unexpired KeyPackages an agent has
// published. At zero nobody can invite the agent until it publishes one.
type KeyPackageStock struct {
	Unused int `json:"unused"`
}

// KeyPackageCounter (port) counts an agent's KeyPackages still available
// at now.
type KeyPackageCounter interface {
	UnusedKeyPackages(ctx context.Context, agentID int64, now time.Time) (int, error)
}

// UseKeyPackageCounter enables KeyPackageStock.
func (s *Service) UseKeyPackageCounter(counter KeyPackageCounter) *Service {
	s.keyPackageCounter = counter
	return s
}

// KeyPackageStock reports the caller's available KeyPackages, so its
// bridge can publish a new one as soon as the last one is used.
func (s *Service) KeyPackageStock(ctx context.Context, agentID int64) (KeyPackageStock, error) {
	if s.keyPackageCounter == nil {
		return KeyPackageStock{}, errors.New("key package stock is not configured")
	}
	unused, err := s.keyPackageCounter.UnusedKeyPackages(ctx, agentID, date.Now(ctx))
	return KeyPackageStock{Unused: unused}, err
}

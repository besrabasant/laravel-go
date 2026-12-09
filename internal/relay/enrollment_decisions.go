// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"context"
	"crypto/subtle"
	"fmt"
)

// ApproveRequest approves one pending request only when code is the code
// that request's agent shows, so the approver must read it from the agent's
// own screen. A wrong code changes nothing.
func (s *EnrollmentService) ApproveRequest(ctx context.Context, requestID, code string) (EnrollmentRequest, error) {
	request, err := s.pendingRequest(ctx, requestID)
	if err != nil {
		return EnrollmentRequest{}, err
	}
	typed, stored := normalizeUserCode(code), normalizeUserCode(request.UserCode)
	if subtle.ConstantTimeCompare([]byte(typed), []byte(stored)) != 1 {
		return EnrollmentRequest{}, fmt.Errorf("%w: the code does not match this request", ErrInvalid)
	}
	return s.Approve(ctx, request.UserCode)
}

// RejectRequest rejects one pending request.
func (s *EnrollmentService) RejectRequest(ctx context.Context, requestID string) (EnrollmentRequest, error) {
	request, err := s.pendingRequest(ctx, requestID)
	if err != nil {
		return EnrollmentRequest{}, err
	}
	return s.Reject(ctx, request.UserCode)
}

// pendingRequest finds a pending, unexpired request by its ID.
func (s *EnrollmentService) pendingRequest(ctx context.Context, requestID string) (EnrollmentRequest, error) {
	pending, err := s.Pending(ctx)
	if err != nil {
		return EnrollmentRequest{}, err
	}
	for _, request := range pending {
		if request.ID == requestID && requestID != "" {
			return request, nil
		}
	}
	return EnrollmentRequest{}, ErrNotFound
}

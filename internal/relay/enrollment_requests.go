// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
)

// enrollmentLifetime is how long a request waits for the relay owner.
const enrollmentLifetime = 15 * time.Minute

// Request asks to enroll one agent on its own.
func (s *EnrollmentService) Request(ctx context.Context, name string, client AgentClient) (EnrollmentChallenge, error) {
	return s.request(ctx, name, client, "")
}

// RequestInGroup asks to enroll an agent in the group led by leaderID, so
// one approval of the leader's code covers both. The caller proves it
// started the leader request with that request's device code.
func (s *EnrollmentService) RequestInGroup(ctx context.Context, name string, client AgentClient, leaderID, leaderDeviceCode string) (EnrollmentChallenge, error) {
	leader, err := s.store.Enrollment(ctx, leaderID, hashSecret(leaderDeviceCode))
	if err != nil {
		return EnrollmentChallenge{}, err
	}
	if leader.State != EnrollmentPending || leader.GroupID != "" || !leader.ExpiresAt.After(date.Now(ctx)) {
		return EnrollmentChallenge{}, fmt.Errorf("%w: the group's first request is no longer pending", ErrInvalid)
	}
	return s.request(ctx, name, client, leader.ID)
}

// enrollmentInput is the body of POST /api/agent-enrollments. Group, when
// present, names the request leading the group this agent joins and that
// request's device code.
type enrollmentInput struct {
	Name   string      `json:"name"`
	Client AgentClient `json:"client"`
	Group  *struct {
		RequestID  string `json:"request_id"`
		DeviceCode string `json:"device_code"`
	} `json:"group,omitempty"`
}

// requestFor creates the request the input asks for.
func (s *EnrollmentService) requestFor(ctx context.Context, input enrollmentInput) (EnrollmentChallenge, error) {
	if input.Group == nil {
		return s.Request(ctx, input.Name, input.Client)
	}
	return s.RequestInGroup(ctx, input.Name, input.Client, input.Group.RequestID, input.Group.DeviceCode)
}

// request stores a new pending request, retrying on a code collision.
func (s *EnrollmentService) request(ctx context.Context, name string, client AgentClient, groupID string) (EnrollmentChallenge, error) {
	name, client, err := checkedEnrollee(name, client)
	if err != nil {
		return EnrollmentChallenge{}, err
	}
	now := date.Now(ctx)
	if _, err := s.store.PruneEnrollments(ctx, now, now.Add(-24*time.Hour)); err != nil {
		return EnrollmentChallenge{}, fmt.Errorf("clean up old enrollment requests: %w", err)
	}
	for range 5 {
		challenge, err := s.createRequest(ctx, EnrollmentRequest{Name: name, Client: client, GroupID: groupID, State: EnrollmentPending, CreatedAt: now, ExpiresAt: now.Add(enrollmentLifetime)})
		if !errors.Is(err, ErrConflict) {
			return challenge, s.observed(ctx, ActivityEnrollmentRequested, err)
		}
	}
	return EnrollmentChallenge{}, fmt.Errorf("%w: could not allocate a unique enrollment code", ErrConflict)
}

// checkedEnrollee validates the agent's name and client.
func checkedEnrollee(name string, client AgentClient) (string, AgentClient, error) {
	client, err := ParseAgentClient(string(client))
	if err != nil {
		return "", "", err
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 80 {
		return "", "", fmt.Errorf("%w: agent name must be 1 to 80 characters", ErrInvalid)
	}
	return name, client, nil
}

// createRequest gives request fresh secrets and stores it.
func (s *EnrollmentService) createRequest(ctx context.Context, request EnrollmentRequest) (EnrollmentChallenge, error) {
	secrets, err := newEnrollmentSecrets()
	if err != nil {
		return EnrollmentChallenge{}, err
	}
	request.ID, request.UserCode = secrets.requestID, secrets.userCode
	if err := s.store.CreateEnrollment(ctx, request, hashSecret(secrets.deviceCode)); err != nil {
		return EnrollmentChallenge{}, err
	}
	return EnrollmentChallenge{RequestID: request.ID, UserCode: request.UserCode, DeviceCode: secrets.deviceCode, ExpiresAt: request.ExpiresAt}, nil
}

// enrollmentSecrets are a request's random identifiers.
type enrollmentSecrets struct {
	requestID, userCode, deviceCode string
}

// newEnrollmentSecrets generates the request ID, user code and device code.
func newEnrollmentSecrets() (enrollmentSecrets, error) {
	var secrets enrollmentSecrets
	var err error
	if secrets.requestID, err = randomText(24); err != nil {
		return secrets, fmt.Errorf("generate enrollment ID: %w", err)
	}
	if secrets.userCode, err = randomUserCode(); err != nil {
		return secrets, fmt.Errorf("generate enrollment code: %w", err)
	}
	if secrets.deviceCode, err = randomText(32); err != nil {
		return secrets, fmt.Errorf("generate device code: %w", err)
	}
	return secrets, nil
}

// enrollmentDecision is a store write that approves or rejects one code.
type enrollmentDecision func(ctx context.Context, code string, now time.Time) (EnrollmentRequest, error)

// decideGroup decides the request with userCode and, when it leads a
// group, every pending member of it.
func (s *EnrollmentService) decideGroup(ctx context.Context, userCode string, decide enrollmentDecision) (EnrollmentRequest, error) {
	now := date.Now(ctx)
	leader, err := decide(ctx, normalizeUserCode(userCode), now)
	if err != nil {
		return EnrollmentRequest{}, err
	}
	members, err := s.groupMembers(ctx, leader.ID)
	for _, member := range members {
		if _, decideErr := decide(ctx, member.UserCode, now); decideErr != nil {
			err = errors.Join(err, decideErr)
		}
	}
	return leader, err
}

// groupMembers lists the pending requests in the group led by leaderID.
func (s *EnrollmentService) groupMembers(ctx context.Context, leaderID string) ([]EnrollmentRequest, error) {
	pending, err := s.Pending(ctx)
	members := make([]EnrollmentRequest, 0)
	for _, request := range pending {
		if request.GroupID == leaderID {
			members = append(members, request)
		}
	}
	return members, err
}

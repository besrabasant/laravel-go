// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.laravel.com/console"
	"go.laravel.com/date"

	"app/internal/relay"
)

// enrollmentRuntime holds validated local paths and relay metadata for one enrollment.
type enrollmentRuntime struct {
	name          string            // Display name approved by the relay owner.
	client        relay.AgentClient // Client application that receives the MCP bridge.
	baseURL       string            // Validated relay origin without the MCP endpoint.
	helperPath    string            // Installed local MLS helper executable.
	bridgePath    string            // Installed local secure bridge executable.
	sourceNotice  string            // Why a found checkout was not built from; empty otherwise.
	allowDraftMLS bool              // Explicit owner acknowledgement for experimental suite use.
}

// runAgentEnrollment prepares the host, requests approval, and finishes installation.
func runAgentEnrollment(ctx context.Context, c *console.Console, command *RelayAgentEnroll) error {
	runtime, err := prepareEnrollmentRuntime(ctx, command)
	if err != nil {
		return err
	}
	showSourceNotice(c, runtime.sourceNotice)
	challenge, err := requestEnrollment(ctx, runtime.baseURL, runtime.name, runtime.client)
	if err != nil {
		return err
	}
	showEnrollmentChallenge(c, runtime.name, challenge)
	result, err := waitForEnrollment(ctx, runtime.baseURL, challenge)
	if err != nil {
		return err
	}
	return completeEnrollment(ctx, c, runtime, result)
}

// prepareEnrollmentRuntime validates CLI values and installs the local client executables.
func prepareEnrollmentRuntime(ctx context.Context, command *RelayAgentEnroll) (enrollmentRuntime, error) {
	client, err := relay.ParseAgentClient(command.client)
	if err != nil {
		return enrollmentRuntime{}, err
	}
	baseURL, err := enrollmentBaseURL(command.relayURL)
	if err != nil {
		return enrollmentRuntime{}, err
	}
	executables, err := installAgentExecutables(ctx, command.source)
	if err != nil {
		return enrollmentRuntime{}, err
	}
	return enrollmentRuntime{name: command.name, client: client, baseURL: baseURL, helperPath: executables.helperPath, bridgePath: executables.bridgePath, sourceNotice: executables.notice, allowDraftMLS: command.allowExperimentalPQMLS}, nil
}

// showEnrollmentChallenge gives the owner a one-time code and explains how long it remains valid.
func showEnrollmentChallenge(c *console.Console, name string, challenge enrollmentChallenge) {
	c.Successf("Enrollment requested for %s.", name)
	c.Linef("Ask the relay owner to approve code %s with: laravel relay:enrollment:approve --code %s", challenge.UserCode, challenge.UserCode)
	c.Line("Waiting for owner approval. Press Ctrl+C to cancel this wait; the request expires in 15 minutes.")
}

// waitForEnrollment polls until the owner approves, rejects, or the challenge expires.
func waitForEnrollment(ctx context.Context, baseURL string, challenge enrollmentChallenge) (enrollmentResult, error) {
	for date.Now(ctx).Before(challenge.ExpiresAt) {
		if err := waitForEnrollmentPoll(ctx); err != nil {
			return enrollmentResult{}, err
		}
		result, err := enrollmentStatus(ctx, baseURL, challenge)
		if err != nil || result.State != relay.EnrollmentPending {
			return result, err
		}
	}
	return enrollmentResult{}, errors.New("enrollment request expired; start again")
}

// waitForEnrollmentPoll waits between status requests while preserving cancellation.
func waitForEnrollmentPoll(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(2 * time.Second):
		return nil
	}
}

// completeEnrollment handles the owner's decision and publishes the first local KeyPackage.
func completeEnrollment(ctx context.Context, c *console.Console, runtime enrollmentRuntime, result enrollmentResult) error {
	switch result.State {
	case relay.EnrollmentRejected:
		return errors.New("the relay owner rejected this enrollment request")
	case relay.EnrollmentExpired:
		return errors.New("enrollment request expired; start again")
	case relay.EnrollmentCompleted:
		return finishApprovedEnrollment(ctx, c, runtime, result)
	default:
		return fmt.Errorf("unexpected enrollment state %q", result.State)
	}
}

// showSourceNotice warns when a checkout was found but not built from.
func showSourceNotice(c *console.Console, notice string) {
	if notice != "" {
		c.Warn(notice)
	}
}

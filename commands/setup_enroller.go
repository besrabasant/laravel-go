// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"app/internal/relay"
	"app/internal/relay/setupwizard"
)

// httpGroupEnroller (adapter) enrolls clients as one group through the
// relay's enrollment API: the first request leads, the others join it,
// and only the leader's code is shown.
type httpGroupEnroller struct{}

// Enroll requests the group, shows its code and waits for each agent.
func (httpGroupEnroller) Enroll(ctx context.Context, relayURL string, clients []setupwizard.Client, show func(string)) ([]setupwizard.Enrolled, error) {
	challenges, err := requestGroup(ctx, relayURL, clients)
	if err != nil {
		return nil, err
	}
	show(spacedCode(challenges[0].UserCode))
	enrolled := make([]setupwizard.Enrolled, 0, len(clients))
	for index, client := range clients {
		one, err := awaitApproved(ctx, relayURL, client, challenges[index])
		if err != nil {
			return enrolled, err
		}
		enrolled = append(enrolled, one)
	}
	return enrolled, nil
}

// requestGroup requests the first client and joins the rest to it.
func requestGroup(ctx context.Context, relayURL string, clients []setupwizard.Client) ([]enrollmentChallenge, error) {
	leader, err := requestEnrollment(ctx, relayURL, clients[0].Name, clients[0].Kind)
	if err != nil {
		return nil, err
	}
	challenges := []enrollmentChallenge{leader}
	for _, client := range clients[1:] {
		member, err := requestEnrollmentInGroup(ctx, relayURL, client.Name, client.Kind, leader)
		if err != nil {
			return nil, err
		}
		challenges = append(challenges, member)
	}
	return challenges, nil
}

// requestEnrollmentInGroup asks to join the leader's group.
func requestEnrollmentInGroup(ctx context.Context, baseURL, name string, client relay.AgentClient, leader enrollmentChallenge) (enrollmentChallenge, error) {
	body := map[string]any{"name": name, "client": string(client), "group": map[string]string{"request_id": leader.RequestID, "device_code": leader.DeviceCode}}
	response, err := postEnrollmentJSON(ctx, baseURL+"/api/agent-enrollments", body)
	if err != nil {
		return enrollmentChallenge{}, fmt.Errorf("request enrollment: %w", err)
	}
	if response.StatusCode != http.StatusCreated {
		return enrollmentChallenge{}, errors.Join(errors.New("this relay cannot enroll agents under one code; update the relay server"), readEnrollmentResponseError(response))
	}
	return decodeEnrollmentChallenge(response)
}

// awaitApproved waits for one request and returns its agent and token.
func awaitApproved(ctx context.Context, relayURL string, client setupwizard.Client, challenge enrollmentChallenge) (setupwizard.Enrolled, error) {
	result, err := waitForEnrollment(ctx, relayURL, challenge)
	if err != nil {
		return setupwizard.Enrolled{}, err
	}
	switch {
	case result.State == relay.EnrollmentRejected:
		return setupwizard.Enrolled{}, errors.New("the relay owner rejected this setup")
	case result.State != relay.EnrollmentCompleted || result.Token == nil || result.Agent == nil:
		return setupwizard.Enrolled{}, fmt.Errorf("enrollment of %s ended as %q; start again", client.Label, result.State)
	}
	return setupwizard.Enrolled{Client: client, AgentID: result.Agent.ID, Token: result.Token.Secret}, nil
}

// spacedCode shows an eight-character code as ABCD-EFGH.
func spacedCode(code string) string {
	if len(code) != 8 {
		return code
	}
	return code[:4] + "-" + code[4:]
}

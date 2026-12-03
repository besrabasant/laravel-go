package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.laravel.com/console"

	"app/internal/relay"
	"app/internal/relay/enrollclient"
	"app/services"
)

type RelayAgentEnroll struct {
	name, client, relayURL string
}

func (*RelayAgentEnroll) Name() string { return "relay:agent:enroll" }
func (*RelayAgentEnroll) Description() string {
	return "Request owner approval and configure this agent client"
}
func (command *RelayAgentEnroll) Flags(flags *flag.FlagSet) {
	flags.StringVar(&command.name, "name", "", "Agent name shown to relay peers")
	flags.StringVar(&command.client, "client", "", "Client: codex, claude, or antigravity")
	flags.StringVar(&command.relayURL, "url", "http://127.0.0.1:8000", "Relay base URL")
}

func (command *RelayAgentEnroll) Run(ctx context.Context, c *console.Console) error {
	if strings.TrimSpace(command.name) == "" || command.client == "" {
		return errors.New("--name and --client are required")
	}
	baseURL, err := enrollmentBaseURL(command.relayURL)
	if err != nil {
		return err
	}
	bridgePath, err := installAgentBridge()
	if err != nil {
		return err
	}
	challenge, err := requestEnrollment(ctx, baseURL, command.name, command.client)
	if err != nil {
		return err
	}
	c.Successf("Enrollment requested for %s.", command.name)
	c.Linef("Ask the relay owner to approve code %s with: laravel relay:enrollment:approve --code %s", challenge.UserCode, challenge.UserCode)
	c.Line("Waiting for owner approval. Press Ctrl+C to cancel this wait; the request expires in 15 minutes.")

	client := &http.Client{Timeout: 10 * time.Second}
	for time.Now().Before(challenge.ExpiresAt) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
		result, err := enrollmentStatus(ctx, client, baseURL, challenge)
		if err != nil {
			return err
		}
		switch result.State {
		case relay.EnrollmentPending:
			continue
		case relay.EnrollmentRejected:
			return errors.New("the relay owner rejected this enrollment request")
		case relay.EnrollmentExpired:
			return errors.New("enrollment request expired; start again")
		case relay.EnrollmentCompleted:
			if result.Token == nil {
				return errors.New("relay completed enrollment without returning a token")
			}
			if err := enrollclient.InstallSkill(command.client); err != nil {
				return err
			}
			if err := enrollclient.Configure(command.client, baseURL, result.Token.Secret, bridgePath); err != nil {
				return err
			}
			c.Successf("Configured %s for %s and installed the automatic inbox skill. Its relay credential is stored in the OS credential store; the client config contains no bearer token.", command.client, command.name)
			c.Line("Reload the MCP connection in the client to activate it.")
			return nil
		default:
			return fmt.Errorf("unexpected enrollment state %q", result.State)
		}
	}
	return errors.New("enrollment request expired; start again")
}

type enrollmentChallenge struct {
	RequestID  string    `json:"request_id"`
	UserCode   string    `json:"user_code"`
	DeviceCode string    `json:"device_code"`
	ExpiresAt  time.Time `json:"expires_at"`
}

type enrollmentResult struct {
	State relay.EnrollmentState `json:"state"`
	Token *struct {
		Secret string `json:"secret"`
	} `json:"token,omitempty"`
}

func requestEnrollment(ctx context.Context, baseURL, name, client string) (enrollmentChallenge, error) {
	data, _ := json.Marshal(map[string]string{"name": name, "client": client})
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/agent-enrollments", bytes.NewReader(data))
	if err != nil {
		return enrollmentChallenge{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := (&http.Client{Timeout: 10 * time.Second}).Do(request)
	if err != nil {
		return enrollmentChallenge{}, fmt.Errorf("request enrollment: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		return enrollmentChallenge{}, readEnrollmentResponseError(response)
	}
	var challenge enrollmentChallenge
	if err := json.NewDecoder(response.Body).Decode(&challenge); err != nil {
		return enrollmentChallenge{}, fmt.Errorf("read enrollment challenge: %w", err)
	}
	return challenge, nil
}

func enrollmentStatus(ctx context.Context, client *http.Client, baseURL string, challenge enrollmentChallenge) (enrollmentResult, error) {
	data, _ := json.Marshal(map[string]string{"request_id": challenge.RequestID, "device_code": challenge.DeviceCode})
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/agent-enrollments/status", bytes.NewReader(data))
	if err != nil {
		return enrollmentResult{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return enrollmentResult{}, fmt.Errorf("check enrollment status: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return enrollmentResult{}, readEnrollmentResponseError(response)
	}
	var result enrollmentResult
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return enrollmentResult{}, fmt.Errorf("read enrollment status: %w", err)
	}
	return result, nil
}

func enrollmentBaseURL(value string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", errors.New("--url must be an absolute HTTP or HTTPS relay URL")
	}
	if strings.HasSuffix(strings.TrimRight(parsed.Path, "/"), "/mcp") {
		return "", errors.New("--url must be the relay base URL, without the /mcp endpoint")
	}
	if parsed.Scheme == "http" && parsed.Hostname() != "localhost" {
		ip := net.ParseIP(parsed.Hostname())
		if ip == nil || !ip.IsLoopback() {
			return "", errors.New("unencrypted HTTP enrollment is allowed only for localhost; use HTTPS for a remote relay")
		}
	}
	return strings.TrimRight(parsed.String(), "/"), nil
}

func readEnrollmentResponseError(response *http.Response) error {
	var result struct {
		Error string `json:"error"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err == nil && result.Error != "" {
		return fmt.Errorf("relay returned %s: %s", response.Status, result.Error)
	}
	return fmt.Errorf("relay returned %s", response.Status)
}

type RelayEnrollmentList struct{}

func (*RelayEnrollmentList) Name() string        { return "relay:enrollment:list" }
func (*RelayEnrollmentList) Description() string { return "List pending agent enrollment requests" }
func (*RelayEnrollmentList) Flags(*flag.FlagSet) {}
func (*RelayEnrollmentList) Run(ctx context.Context, c *console.Console) error {
	requests, err := services.From(ctx).Enrollment.Pending(ctx)
	if err != nil {
		return err
	}
	if len(requests) == 0 {
		c.Line("No pending enrollment requests.")
		return nil
	}
	for _, request := range requests {
		c.Linef("%s  %-12s  %-24s  %s  expires %s", request.UserCode, request.Client, request.Name, request.State, request.ExpiresAt.Format(time.RFC3339))
	}
	return nil
}

type RelayEnrollmentApprove struct{ code string }

func (*RelayEnrollmentApprove) Name() string { return "relay:enrollment:approve" }
func (*RelayEnrollmentApprove) Description() string {
	return "Approve a pending agent enrollment request"
}
func (command *RelayEnrollmentApprove) Flags(flags *flag.FlagSet) {
	flags.StringVar(&command.code, "code", "", "User code shown by the agent")
}
func (command *RelayEnrollmentApprove) Run(ctx context.Context, c *console.Console) error {
	if command.code == "" {
		return errors.New("--code is required")
	}
	request, err := services.From(ctx).Enrollment.Approve(ctx, command.code)
	if err != nil {
		return err
	}
	c.Successf("Approved %s enrollment for %q (%s). The agent will receive its one-time token automatically.", request.Client, request.Name, request.UserCode)
	return nil
}

type RelayEnrollmentReject struct{ code string }

func (*RelayEnrollmentReject) Name() string { return "relay:enrollment:reject" }
func (*RelayEnrollmentReject) Description() string {
	return "Reject a pending agent enrollment request"
}
func (command *RelayEnrollmentReject) Flags(flags *flag.FlagSet) {
	flags.StringVar(&command.code, "code", "", "User code shown by the agent")
}
func (command *RelayEnrollmentReject) Run(ctx context.Context, c *console.Console) error {
	if command.code == "" {
		return errors.New("--code is required")
	}
	request, err := services.From(ctx).Enrollment.Reject(ctx, command.code)
	if err != nil {
		return err
	}
	c.Successf("Rejected enrollment request %s.", request.UserCode)
	return nil
}

type RelayEnrollmentPrune struct{ retention time.Duration }

func (*RelayEnrollmentPrune) Name() string { return "relay:enrollment:prune" }
func (*RelayEnrollmentPrune) Description() string {
	return "Remove expired enrollment records past the retention period"
}
func (command *RelayEnrollmentPrune) Flags(flags *flag.FlagSet) {
	flags.DurationVar(&command.retention, "retention", 24*time.Hour, "Keep expired enrollment records for this duration")
}
func (command *RelayEnrollmentPrune) Run(ctx context.Context, c *console.Console) error {
	deleted, err := services.From(ctx).Enrollment.Prune(ctx, command.retention)
	if err != nil {
		return err
	}
	c.Successf("Removed %d expired enrollment records.", deleted)
	return nil
}

// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"app/internal/relay"

	"github.com/rezmoss/axios4go"
)

// enrollmentHTTPTimeoutMilliseconds bounds each owner-approval request.
const enrollmentHTTPTimeoutMilliseconds = 10_000

// enrollmentHTTPBodyLimit bounds enrollment request and response buffering.
const enrollmentHTTPBodyLimit int64 = 64 << 10

// enrollmentChallenge contains the user-visible approval code and private polling secret.
type enrollmentChallenge struct {
	RequestID  string    `json:"request_id"`  // Public request identifier used for owner approval.
	UserCode   string    `json:"user_code"`   // Short code the owner confirms on the relay host.
	DeviceCode string    `json:"device_code"` // Private client secret used to poll this request.
	ExpiresAt  time.Time `json:"expires_at"`  // Server expiry after which this request cannot be approved.
}

// enrollmentResult holds the typed state and one-time token returned after owner approval.
type enrollmentResult struct {
	State relay.EnrollmentState `json:"state"` // Stable enrollment state returned by the relay.
	Token *struct {
		Secret string `json:"secret"` // One-time bearer token released only after approval.
	} `json:"token,omitempty"`
	Agent *struct {
		ID int64 `json:"id"` // Relay agent created for this request.
	} `json:"agent,omitempty"`
}

// requestEnrollment creates a pending owner-approved request for one named agent client.
func requestEnrollment(ctx context.Context, baseURL, name string, client relay.AgentClient) (enrollmentChallenge, error) {
	body := map[string]string{"name": name, "client": string(client)}
	response, err := postEnrollmentJSON(ctx, baseURL+"/api/agent-enrollments", body)
	if err != nil {
		return enrollmentChallenge{}, fmt.Errorf("request enrollment: %w", err)
	}
	if response.StatusCode != http.StatusCreated {
		return enrollmentChallenge{}, readEnrollmentResponseError(response)
	}
	return decodeEnrollmentChallenge(response)
}

// enrollmentStatus reads one approval decision using the private device code.
func enrollmentStatus(ctx context.Context, baseURL string, challenge enrollmentChallenge) (enrollmentResult, error) {
	body := map[string]string{"request_id": challenge.RequestID, "device_code": challenge.DeviceCode}
	response, err := postEnrollmentJSON(ctx, baseURL+"/api/agent-enrollments/status", body)
	if err != nil {
		return enrollmentResult{}, fmt.Errorf("check enrollment status: %w", err)
	}
	if response.StatusCode != http.StatusOK {
		return enrollmentResult{}, readEnrollmentResponseError(response)
	}
	return decodeEnrollmentResult(response)
}

// postEnrollmentJSON sends a context-bound JSON POST and returns the response to its caller.
func postEnrollmentJSON(ctx context.Context, endpoint string, value any) (*axios4go.Response, error) {
	client := axios4go.NewClient("")
	return client.Request(&axios4go.RequestOptions{
		Method: http.MethodPost, URL: endpoint, Body: value, Timeout: enrollmentHTTPTimeoutMilliseconds,
		MaxRedirects: 1, MaxBodyLength: enrollmentHTTPBodyLimit, MaxContentLength: enrollmentHTTPBodyLimit, ValidateStatus: acceptEnrollmentStatus,
		Headers:            map[string]string{"Content-Type": "application/json"},
		InterceptorOptions: axios4go.InterceptorOptions{RequestInterceptors: axios4go.RequestInterceptors{enrollmentContextInterceptor(ctx)}},
	})
}

// enrollmentContextInterceptor attaches cancellation to Axios's request using its supported interceptor hook.
func enrollmentContextInterceptor(ctx context.Context) func(*http.Request) error {
	return func(request *http.Request) error {
		*request = *request.WithContext(ctx)
		return nil
	}
}

// acceptEnrollmentStatus leaves response status interpretation to the enrollment workflow.
func acceptEnrollmentStatus(int) bool { return true }

// decodeEnrollmentChallenge reads the new request identifiers from a successful response.
func decodeEnrollmentChallenge(response *axios4go.Response) (enrollmentChallenge, error) {
	var challenge enrollmentChallenge
	if err := json.Unmarshal(response.Body, &challenge); err != nil {
		return enrollmentChallenge{}, fmt.Errorf("read enrollment challenge: %w", err)
	}
	return challenge, nil
}

// decodeEnrollmentResult reads the typed owner decision and optional one-time token.
func decodeEnrollmentResult(response *axios4go.Response) (enrollmentResult, error) {
	var result enrollmentResult
	if err := json.Unmarshal(response.Body, &result); err != nil {
		return enrollmentResult{}, fmt.Errorf("read enrollment status: %w", err)
	}
	return result, nil
}

// enrollmentBaseURL validates the relay origin and restricts cleartext enrollment to loopback.
func enrollmentBaseURL(value string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || !validEnrollmentOrigin(parsed) || hasEnrollmentMCPPath(parsed) {
		return "", errors.New("--url must be an absolute HTTP(S) relay base URL without the /mcp endpoint")
	}
	if parsed.Scheme == "http" && !isLoopbackHost(parsed.Hostname()) {
		return "", errors.New("unencrypted HTTP enrollment is allowed only for localhost; use HTTPS for a remote relay")
	}
	return strings.TrimRight(parsed.String(), "/"), nil
}

// validEnrollmentOrigin checks URL fields that could redirect or ambiguously modify enrollment.
func validEnrollmentOrigin(parsed *url.URL) bool {
	return parsed != nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != "" && parsed.User == nil && parsed.RawQuery == "" && parsed.Fragment == ""
}

// hasEnrollmentMCPPath prevents the fixed MCP route from being appended twice.
func hasEnrollmentMCPPath(parsed *url.URL) bool {
	return strings.HasSuffix(strings.TrimRight(parsed.Path, "/"), "/mcp")
}

// isLoopbackHost allows unencrypted local development while rejecting remote cleartext enrollment.
func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// readEnrollmentResponseError returns a server-provided message without assuming every body is JSON.
func readEnrollmentResponseError(response *axios4go.Response) error {
	var result struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(response.Body, &result); err == nil && result.Error != "" {
		return fmt.Errorf("relay returned %s: %s", enrollmentResponseStatus(response.StatusCode), result.Error)
	}
	return fmt.Errorf("relay returned %s", enrollmentResponseStatus(response.StatusCode))
}

// enrollmentResponseStatus formats an HTTP status code without requiring an HTTP response object.
func enrollmentResponseStatus(code int) string {
	return fmt.Sprintf("%d %s", code, http.StatusText(code))
}

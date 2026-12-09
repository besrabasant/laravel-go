package relay

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/date"
)

type EnrollmentState string

const (
	EnrollmentPending   EnrollmentState = "pending"
	EnrollmentApproved  EnrollmentState = "approved"
	EnrollmentRejected  EnrollmentState = "rejected"
	EnrollmentCompleted EnrollmentState = "completed"
	EnrollmentExpired   EnrollmentState = "expired"
)

type EnrollmentRequest struct {
	ID       string      `json:"id" db:"request_id"`
	Name     string      `json:"name"`
	Client   AgentClient `json:"client"`
	UserCode string      `json:"user_code"`
	// GroupID is the ID of the request leading this one's group, or empty:
	// approving or rejecting the leader decides the whole group.
	GroupID   string          `json:"group_id,omitempty" db:"group_id"`
	State     EnrollmentState `json:"state"`
	AgentID   *int64          `json:"agent_id,omitempty"`
	ExpiresAt time.Time       `json:"expires_at"`
	CreatedAt time.Time       `json:"created_at"`
}

type EnrollmentChallenge struct {
	RequestID  string    `json:"request_id"`
	UserCode   string    `json:"user_code"`
	DeviceCode string    `json:"device_code"`
	ExpiresAt  time.Time `json:"expires_at"`
}

type EnrollmentResult struct {
	State EnrollmentState `json:"state"`
	Agent *Agent          `json:"agent,omitempty"`
	Token *IssuedToken    `json:"token,omitempty"`
}

type EnrollmentStore interface {
	CreateEnrollment(context.Context, EnrollmentRequest, string) error
	Enrollment(context.Context, string, string) (EnrollmentRequest, error)
	ApproveEnrollment(context.Context, string, time.Time) (EnrollmentRequest, error)
	RejectEnrollment(context.Context, string, time.Time) (EnrollmentRequest, error)
	ExpireEnrollment(context.Context, string, string, time.Time) error
	CompleteEnrollment(context.Context, string, string, string, time.Time) (Agent, int64, error)
	PruneEnrollments(context.Context, time.Time, time.Time) (int64, error)
	PendingEnrollments(context.Context, time.Time) ([]EnrollmentRequest, error)
}

type EnrollmentService struct {
	store    EnrollmentStore
	activity ActivityObserver
}

func NewEnrollmentService(store EnrollmentStore) *EnrollmentService {
	return &EnrollmentService{store: store}
}

func (s *EnrollmentService) Status(ctx context.Context, requestID, deviceCode string) (EnrollmentResult, error) {
	if requestID == "" || deviceCode == "" {
		return EnrollmentResult{}, ErrNotFound
	}
	request, err := s.store.Enrollment(ctx, requestID, hashSecret(deviceCode))
	if err != nil {
		return EnrollmentResult{}, err
	}
	if (request.State == EnrollmentPending || request.State == EnrollmentApproved) && !request.ExpiresAt.After(date.Now(ctx)) {
		if err := s.store.ExpireEnrollment(ctx, request.ID, hashSecret(deviceCode), date.Now(ctx)); err != nil {
			return EnrollmentResult{}, err
		}
		return EnrollmentResult{State: EnrollmentExpired}, nil
	}
	if request.State != EnrollmentApproved {
		return EnrollmentResult{State: request.State}, nil
	}

	secret, tokenHash, err := newToken()
	if err != nil {
		return EnrollmentResult{}, fmt.Errorf("generate agent token: %w", err)
	}
	agent, tokenID, err := s.store.CompleteEnrollment(ctx, request.ID, hashSecret(deviceCode), tokenHash, date.Now(ctx))
	if err != nil {
		return EnrollmentResult{}, err
	}
	token := IssuedToken{ID: tokenID, AgentID: agent.ID, Secret: secret}
	return EnrollmentResult{State: EnrollmentCompleted, Agent: &agent, Token: &token}, nil
}

func (s *EnrollmentService) Pending(ctx context.Context) ([]EnrollmentRequest, error) {
	return s.store.PendingEnrollments(ctx, date.Now(ctx))
}

func (s *EnrollmentService) Approve(ctx context.Context, userCode string) (EnrollmentRequest, error) {
	request, err := s.decideGroup(ctx, userCode, s.store.ApproveEnrollment)
	return request, s.observed(ctx, ActivityEnrollmentDecided, err)
}

func (s *EnrollmentService) Reject(ctx context.Context, userCode string) (EnrollmentRequest, error) {
	request, err := s.decideGroup(ctx, userCode, s.store.RejectEnrollment)
	return request, s.observed(ctx, ActivityEnrollmentDecided, err)
}

func (s *EnrollmentService) Prune(ctx context.Context, retention time.Duration) (int64, error) {
	if retention <= 0 || retention > 365*24*time.Hour {
		return 0, fmt.Errorf("%w: enrollment retention must be between 1 hour and 365 days", ErrInvalid)
	}
	now := date.Now(ctx)
	return s.store.PruneEnrollments(ctx, now, now.Add(-retention))
}

func (s *EnrollmentService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.URL.Path == "/api/agent-enrollments/status" {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var input struct {
			RequestID  string `json:"request_id"`
			DeviceCode string `json:"device_code"`
		}
		if err := decodeEnrollmentBody(w, r, &input); err != nil {
			writeEnrollmentError(w, http.StatusBadRequest, err)
			return
		}
		result, err := s.Status(r.Context(), input.RequestID, input.DeviceCode)
		if err != nil {
			writeEnrollmentError(w, enrollmentStatus(err), err)
			return
		}
		_ = json.NewEncoder(w).Encode(result)
		return
	}
	if r.URL.Path != "/api/agent-enrollments" || r.Method != http.MethodPost {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	var input enrollmentInput
	if err := decodeEnrollmentBody(w, r, &input); err != nil {
		writeEnrollmentError(w, http.StatusBadRequest, err)
		return
	}
	challenge, err := s.requestFor(r.Context(), input)
	if err != nil {
		writeEnrollmentError(w, enrollmentStatus(err), err)
		return
	}
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(challenge)
}

func decodeEnrollmentBody(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain one JSON object")
	}
	return nil
}

func writeEnrollmentError(w http.ResponseWriter, status int, err error) {
	w.WriteHeader(status)
	if status >= http.StatusInternalServerError {
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "enrollment operation failed"})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func enrollmentStatus(err error) int {
	switch {
	case errors.Is(err, ErrInvalid):
		return http.StatusBadRequest
	case errors.Is(err, ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, ErrConflict):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

func randomText(size int) (string, error) {
	bytes := make([]byte, size)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(bytes), nil
}

func randomUserCode() (string, error) {
	bytes := make([]byte, 5)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(bytes), nil
}

func hashSecret(secret string) string {
	hash := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(hash[:])
}

func normalizeUserCode(code string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))
}

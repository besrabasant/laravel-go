// SPDX-License-Identifier: MIT
// Version: 1.0.0

package relay

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"
)

// OpenSessionRequest records that the caller's session asked, with the
// already sent question message, the user of the session it targeted.
// Repeating it with the same correlation ID and question is safe.
func (s *Service) OpenSessionRequest(ctx context.Context, agentID, sessionID, questionMessageID int64, correlationID string, expiresIn time.Duration) (SessionRequest, error) {
	correlationID, err := checkedCorrelation(sessionID, correlationID)
	if err != nil {
		return SessionRequest{}, err
	}
	var opened SessionRequest
	err = s.underBudgetLock(ctx, agentID, func(ctx context.Context) (err error) {
		opened, err = s.openWithinBudget(ctx, agentID, sessionID, questionMessageID, correlationID, expiresIn)
		return err
	})
	if err != nil {
		return SessionRequest{}, err
	}
	s.publishActivity(ctx, ActivityRequestOpened)
	return s.asReported(ctx, opened)
}

// askable returns the caller session's targeted question, within its
// hourly ask budget.
func (s *Service) askable(ctx context.Context, agentID, sessionID, questionMessageID int64) (RoutedMessage, error) {
	question, err := s.sentBy(ctx, agentID, sessionID, questionMessageID)
	if err != nil || question.TargetSessionID == nil {
		return RoutedMessage{}, errorOr(err, fmt.Errorf("%w: the question must target one session", ErrInvalid))
	}
	return question, s.withinAskBudget(ctx, question)
}

// openWithinBudget opens the request for a question the session sent,
// within its asking budget.
func (s *Service) openWithinBudget(ctx context.Context, agentID, sessionID, questionMessageID int64, correlationID string, expiresIn time.Duration) (SessionRequest, error) {
	question, err := s.askable(ctx, agentID, sessionID, questionMessageID)
	if err != nil {
		return SessionRequest{}, err
	}
	return s.openFor(ctx, question, correlationID, expiresIn)
}

// requestFor returns the open request the caller session must answer for
// questionMessageID; any other session finds none.
func (s *Service) requestFor(ctx context.Context, agentID, sessionID, questionMessageID int64) (SessionRequest, error) {
	request, err := s.requests.RequestByQuestion(ctx, questionMessageID)
	if err != nil || request.RequesterSessionID != sessionID || request.RequesterAgentID != agentID {
		return SessionRequest{}, errorOr(err, ErrNotFound)
	}
	return request, answerable(ctx, request)
}

// openFor stores the request for question, asking its target session's user.
func (s *Service) openFor(ctx context.Context, question RoutedMessage, correlationID string, expiresIn time.Duration) (SessionRequest, error) {
	requester, err := s.sessions.SessionCredential(ctx, *question.TargetSessionID)
	if err != nil {
		return SessionRequest{}, err
	}
	return s.requests.OpenRequest(ctx, newRequest(ctx, question, requester, correlationID).expiringIn(expiresIn))
}

// newRequest describes a pending request for question, asked by its
// sending session of the user of requester.
func newRequest(ctx context.Context, question RoutedMessage, requester SessionCredential, correlationID string) SessionRequest {
	return SessionRequest{
		ConversationID: question.ConversationID, ExecutorAgentID: question.SenderID, ExecutorSessionID: *question.SenderSessionID,
		RequesterAgentID: requester.AgentID, RequesterSessionID: requester.ID, CorrelationID: correlationID,
		QuestionMessageID: question.ID, Status: RequestPending, CreatedAt: date.Now(ctx),
	}
}

// AnswerSessionRequest binds the caller's answer message to the request of
// questionMessageID. Only the requester session may answer, only with a
// message it sent to the executor session in the same conversation, and
// only once; repeating the same answer is safe.
func (s *Service) AnswerSessionRequest(ctx context.Context, agentID, sessionID, questionMessageID, answerMessageID int64) (SessionRequest, error) {
	request, err := s.requestFor(ctx, agentID, sessionID, questionMessageID)
	if err != nil {
		return SessionRequest{}, err
	}
	answer, err := s.sentBy(ctx, agentID, sessionID, answerMessageID)
	if err != nil || !answers(answer, request) {
		return SessionRequest{}, errorOr(err, fmt.Errorf("%w: the answer must go to the asking session in the same conversation", ErrInvalid))
	}
	answered, err := s.requests.AnswerRequest(ctx, request.ID, answer.ID, date.Now(ctx))
	if err != nil {
		return SessionRequest{}, err
	}
	s.publishActivity(ctx, ActivityRequestAnswered)
	return s.asReported(ctx, answered)
}

// answers reports whether message is a reply to request's executor session.
func answers(message RoutedMessage, request SessionRequest) bool {
	return message.ConversationID == request.ConversationID && message.TargetSessionID != nil &&
		*message.TargetSessionID == request.ExecutorSessionID
}

// sentBy reads a message the caller's session sent.
func (s *Service) sentBy(ctx context.Context, agentID, sessionID, messageID int64) (RoutedMessage, error) {
	message, err := s.requests.RoutedMessage(ctx, messageID)
	if err != nil {
		return RoutedMessage{}, err
	}
	if message.SenderID != agentID || message.SenderSessionID == nil || *message.SenderSessionID != sessionID {
		return RoutedMessage{}, fmt.Errorf("%w: the message was not sent by this session", ErrForbidden)
	}
	return message, nil
}

// errorOr returns err, or fallback when err is nil.
func errorOr(err, fallback error) error {
	if err != nil {
		return err
	}
	return fallback
}

// checkedCorrelation requires a session and a correlation ID of 1 to 128 characters.
func checkedCorrelation(sessionID int64, correlationID string) (string, error) {
	correlationID = strings.TrimSpace(correlationID)
	if sessionID == 0 || correlationID == "" || len(correlationID) > 128 {
		return "", fmt.Errorf("%w: a registered session and a correlation ID of 1 to 128 characters are required", ErrInvalid)
	}
	return correlationID, nil
}

// answerable refuses a request that was cancelled or expired; an answered
// one passes, so repeating its answer stays safe.
func answerable(ctx context.Context, request SessionRequest) error {
	if request.Status != RequestAnswered && !request.open(date.Now(ctx)) {
		return fmt.Errorf("%w: the request was cancelled or expired", ErrConflict)
	}
	return nil
}

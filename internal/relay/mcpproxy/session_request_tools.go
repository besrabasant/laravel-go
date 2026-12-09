// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// sessionRequestTools asks a peer session's user and answers such a
// question: each encrypts its message locally, sends it to exactly one
// session, and binds it at the relay.
type sessionRequestTools struct {
	remote *mcp.ClientSession
	crypto MLSClient
	lock   *sync.Mutex
}

// registerSessionRequestTools adds ask_session_user and answer_session_question.
func registerSessionRequestTools(server *mcp.Server, remote *mcp.ClientSession, crypto MLSClient, lock *sync.Mutex) {
	tools := sessionRequestTools{remote: remote, crypto: crypto, lock: lock}
	mcp.AddTool[sessionQuestion, map[string]any](server, &mcp.Tool{Name: "ask_session_user", Description: askToolDescription}, tools.ask)
	mcp.AddTool[sessionAnswer, map[string]any](server, &mcp.Tool{Name: "answer_session_question", Description: answerToolDescription}, tools.answer)
}

// ask sends the question to the requester session and opens its request.
func (tools sessionRequestTools) ask(ctx context.Context, _ *mcp.CallToolRequest, question sessionQuestion) (*mcp.CallToolResult, map[string]any, error) {
	if err := errors.Join(question.validate(), requireOwnSession()); err != nil {
		return nil, nil, err
	}
	questionID, err := tools.send(ctx, question.sendInput())
	if err != nil {
		return nil, nil, err
	}
	request, err := callStructured(ctx, tools.remote, "open_session_request", map[string]any{
		"question_message_id": questionID, "correlation_id": strings.TrimSpace(question.CorrelationID), "expires_in_minutes": question.ExpiresInMinutes,
	})
	return nil, request, err
}

// answer sends the user's answer to the asking session and binds it.
func (tools sessionRequestTools) answer(ctx context.Context, _ *mcp.CallToolRequest, answer sessionAnswer) (*mcp.CallToolResult, map[string]any, error) {
	if err := errors.Join(answer.validate(), requireOwnSession()); err != nil {
		return nil, nil, err
	}
	request, err := callStructured(ctx, tools.remote, "get_session_request", map[string]any{"question_message_id": answer.QuestionMessageID})
	executor, ok := jsonInteger(request["executor_session_id"])
	if err != nil || !ok {
		return nil, nil, errors.Join(err, errors.New("this session has no such question"))
	}
	answerID, err := tools.send(ctx, answer.sendInput(executor))
	if err != nil {
		return nil, nil, err
	}
	bound, err := callStructured(ctx, tools.remote, "answer_session_request", map[string]any{"question_message_id": answer.QuestionMessageID, "answer_message_id": answerID})
	return nil, bound, err
}

// send encrypts and delivers one message under the bridge's send lock.
func (tools sessionRequestTools) send(ctx context.Context, input encryptedSendInput) (int64, error) {
	tools.lock.Lock()
	defer tools.lock.Unlock()
	result, err := encryptAndDeliverApplicationMessage(ctx, tools.remote, tools.crypto, input)
	if err != nil {
		return 0, err
	}
	return acceptedApplicationMessageID(result)
}

// requireOwnSession refuses when this bridge has no registered session.
func requireOwnSession() error {
	if ownSessionID() == 0 {
		return errors.New("this window has no registered relay session yet; try again shortly")
	}
	return nil
}

// callStructured calls a relay tool and returns its structured result.
func callStructured(ctx context.Context, remote *mcp.ClientSession, name string, arguments map[string]any) (map[string]any, error) {
	result, err := remote.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		return nil, err
	}
	if result.IsError {
		return nil, fmt.Errorf("the relay refused %s: %s", name, toolText(result))
	}
	var fields map[string]any
	encoded, _ := json.Marshal(result.StructuredContent)
	return fields, json.Unmarshal(encoded, &fields)
}

// toolText joins a result's text content.
func toolText(result *mcp.CallToolResult) string {
	var parts []string
	for _, content := range result.Content {
		if text, ok := content.(*mcp.TextContent); ok {
			parts = append(parts, text.Text)
		}
	}
	return strings.Join(parts, " ")
}

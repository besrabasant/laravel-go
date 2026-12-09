// SPDX-License-Identifier: MIT
// Version: 1.0.0

package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"

	"app/internal/relay"
)

// Store implements the relay persistence ports using the application's SQL database.
type Store struct{}

// NewSQLStore constructs the SQL persistence adapter for relay operations.
func NewSQLStore() *Store {
	return &Store{}
}

func (*Store) PublishKeyPackage(ctx context.Context, agentID int64, hash, encoded string, expiresAt, now time.Time) (relay.MLSKeyPackage, error) {
	var result relay.MLSKeyPackage
	err := db.Transaction(ctx, func(ctx context.Context) error {
		stored, err := db.Table("relay_key_packages").WhereEq("package_hash", hash).First[relay.MLSKeyPackage](ctx)
		if err == nil {
			if stored.AgentID != agentID || stored.ConsumedAt != nil || !stored.ExpiresAt.After(now) {
				return relay.ErrConflict
			}
			result = stored
			return nil
		}
		if !errors.Is(mapNotFound(err), relay.ErrNotFound) {
			return err
		}

		id, err := db.Table("relay_key_packages").InsertGetID(ctx, db.Values{
			"agent_id": agentID, "package_hash": hash, "key_package": encoded,
			"expires_at": expiresAt, "created_at": now, "updated_at": now,
		})
		if err != nil {
			return err
		}
		result = relay.MLSKeyPackage{ID: id, AgentID: agentID, KeyPackage: encoded, ExpiresAt: expiresAt, CreatedAt: now}
		return nil
	})
	if err != nil {
		if errors.Is(err, relay.ErrConflict) {
			return relay.MLSKeyPackage{}, err
		}
		return relay.MLSKeyPackage{}, fmt.Errorf("publish relay MLS key package: %w", err)
	}
	return result, nil
}

func (*Store) ReplaceKeyPackage(ctx context.Context, agentID int64, hash, encoded string, expiresAt, now time.Time) (relay.MLSKeyPackage, error) {
	var result relay.MLSKeyPackage
	err := db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := db.Table("relay_key_packages").
			WhereEq("agent_id", agentID).
			WhereNull("consumed_at").
			Delete(ctx); err != nil {
			return err
		}
		id, err := db.Table("relay_key_packages").InsertGetID(ctx, db.Values{
			"agent_id": agentID, "package_hash": hash, "key_package": encoded,
			"expires_at": expiresAt, "created_at": now, "updated_at": now,
		})
		if err != nil {
			return err
		}
		result = relay.MLSKeyPackage{ID: id, AgentID: agentID, KeyPackage: encoded, ExpiresAt: expiresAt, CreatedAt: now}
		return nil
	})
	if err != nil {
		return relay.MLSKeyPackage{}, fmt.Errorf("replace relay MLS KeyPackage: %w", err)
	}
	return result, nil
}

func (*Store) ConsumeKeyPackageRequest(ctx context.Context, requesterID, conversationID, targetAgentID int64, requestID string, now time.Time) (relay.MLSKeyPackage, error) {
	var result relay.MLSKeyPackage
	err := db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		stored, err := db.Table("relay_key_packages").WhereEq("consumption_request_id", requestID).First[relay.MLSKeyPackage](ctx)
		if err == nil {
			if stored.AgentID != targetAgentID || stored.ConsumedBy == nil || *stored.ConsumedBy != requesterID || stored.ConsumedConversation == nil || *stored.ConsumedConversation != conversationID {
				return relay.ErrConflict
			}
			if stored.ExpiresAt.After(now) {
				result = stored
				return nil
			}
			released, err := db.Table("relay_key_packages").
				WhereEq("id", stored.ID).
				WhereEq("consumption_request_id", requestID).
				Where("expires_at", "<=", now).
				Update(ctx, db.Values{"consumption_request_id": nil, "updated_at": now})
			if err != nil {
				return err
			}
			if released == 0 {
				return relay.ErrConflict
			}
		} else if !errors.Is(mapNotFound(err), relay.ErrNotFound) {
			return err
		}

		keyPackage, err := db.Table("relay_key_packages").WhereEq("agent_id", targetAgentID).
			WhereNull("consumed_at").Where("expires_at", ">", now).OrderBy("id").LockForUpdate().
			First[relay.MLSKeyPackage](ctx)
		if err != nil {
			return mapNotFound(err)
		}
		updated, err := db.Table("relay_key_packages").WhereEq("id", keyPackage.ID).WhereNull("consumed_at").Update(ctx, db.Values{
			"consumed_at": now, "consumed_by": requesterID, "consumed_conversation_id": conversationID,
			"consumption_request_id": requestID, "updated_at": now,
		})
		if err != nil {
			return err
		}
		if updated == 0 {
			return relay.ErrConflict
		}
		keyPackage.ConsumedAt = &now
		keyPackage.ConsumedBy = &requesterID
		keyPackage.ConsumedConversation = &conversationID
		keyPackage.ConsumptionRequestID = &requestID
		result = keyPackage
		return nil
	})
	if err != nil {
		if errors.Is(err, relay.ErrNotFound) || errors.Is(err, relay.ErrConflict) {
			return relay.MLSKeyPackage{}, err
		}
		return relay.MLSKeyPackage{}, fmt.Errorf("consume relay MLS KeyPackage with request ID: %w", err)
	}
	return result, nil
}

func (*Store) PruneKeyPackages(ctx context.Context, expiredBefore time.Time) (int64, error) {
	deleted, err := db.Table("relay_key_packages").WhereLt("expires_at", expiredBefore).Delete(ctx)
	if err != nil {
		return 0, fmt.Errorf("prune expired relay MLS key packages: %w", err)
	}
	return deleted, nil
}

func (*Store) CreateEnrollment(ctx context.Context, request relay.EnrollmentRequest, deviceHash string) error {
	_, err := db.Table("relay_agent_enrollments").InsertGetID(ctx, db.Values{
		"request_id": request.ID, "name": request.Name, "client": request.Client,
		"user_code": request.UserCode, "device_code_hash": deviceHash, "state": request.State, "group_id": request.GroupID,
		"expires_at": request.ExpiresAt, "created_at": request.CreatedAt, "updated_at": request.CreatedAt,
	})
	if err != nil {
		return fmt.Errorf("create agent enrollment: %w", err)
	}
	return nil
}

func (*Store) Enrollment(ctx context.Context, requestID, deviceHash string) (relay.EnrollmentRequest, error) {
	request, err := db.Table("relay_agent_enrollments").WhereEq("request_id", requestID).
		WhereEq("device_code_hash", deviceHash).First[relay.EnrollmentRequest](ctx)
	return request, mapNotFound(err)
}

func (*Store) PendingEnrollments(ctx context.Context, now time.Time) ([]relay.EnrollmentRequest, error) {
	requests, err := db.Table("relay_agent_enrollments").WhereEq("state", relay.EnrollmentPending).
		Where("expires_at", ">", now).OrderBy("created_at").Get[relay.EnrollmentRequest](ctx)
	if err != nil {
		return nil, fmt.Errorf("list pending agent enrollments: %w", err)
	}
	return requests, nil
}

func (*Store) ApproveEnrollment(ctx context.Context, code string, now time.Time) (relay.EnrollmentRequest, error) {
	return updateEnrollmentState(ctx, code, relay.EnrollmentApproved, now)
}

func (*Store) RejectEnrollment(ctx context.Context, code string, now time.Time) (relay.EnrollmentRequest, error) {
	return updateEnrollmentState(ctx, code, relay.EnrollmentRejected, now)
}

func (*Store) ExpireEnrollment(ctx context.Context, requestID, deviceHash string, now time.Time) error {
	request, err := db.Table("relay_agent_enrollments").WhereEq("request_id", requestID).
		WhereEq("device_code_hash", deviceHash).First[relay.EnrollmentRequest](ctx)
	if err != nil {
		return mapNotFound(err)
	}
	updated, err := db.Table("relay_agent_enrollments").WhereEq("request_id", requestID).
		WhereEq("device_code_hash", deviceHash).WhereEq("state", request.State).
		Update(ctx, db.Values{"state": relay.EnrollmentExpired, "updated_at": now})
	if err != nil {
		return fmt.Errorf("expire agent enrollment: %w", err)
	}
	if updated == 0 {
		return relay.ErrConflict
	}
	return nil
}

func (*Store) CompleteEnrollment(ctx context.Context, requestID, deviceHash, tokenHash string, now time.Time) (relay.Agent, int64, error) {
	var agent relay.Agent
	var tokenID int64
	err := db.Transaction(ctx, func(ctx context.Context) error {
		request, err := db.Table("relay_agent_enrollments").WhereEq("request_id", requestID).
			WhereEq("device_code_hash", deviceHash).WhereEq("state", relay.EnrollmentApproved).
			Where("expires_at", ">", now).First[relay.EnrollmentRequest](ctx)
		if err != nil {
			return mapNotFound(err)
		}
		agent, err = db.Table("relay_agents").WhereEq("name", request.Name).First[relay.Agent](ctx)
		if err != nil && !errors.Is(mapNotFound(err), relay.ErrNotFound) {
			return err
		}
		if agent.ID == 0 {
			agentID, createErr := db.Table("relay_agents").InsertGetID(ctx, db.Values{
				"name": request.Name, "created_at": now, "updated_at": now,
			})
			if createErr != nil {
				return createErr
			}
			agent = relay.Agent{ID: agentID, Name: request.Name, CreatedAt: now}
		}
		tokenID, err = db.Table("relay_agent_tokens").InsertGetID(ctx, db.Values{
			"agent_id": agent.ID, "token_hash": tokenHash, "created_at": now, "updated_at": now,
		})
		if err != nil {
			return err
		}
		updated, err := db.Table("relay_agent_enrollments").WhereEq("request_id", requestID).
			WhereEq("state", relay.EnrollmentApproved).Update(ctx, db.Values{
			"state": relay.EnrollmentCompleted, "agent_id": agent.ID, "updated_at": now,
		})
		if err != nil {
			return err
		}
		if updated == 0 {
			return relay.ErrConflict
		}
		return nil
	})
	if err != nil {
		return relay.Agent{}, 0, fmt.Errorf("complete agent enrollment: %w", err)
	}
	return agent, tokenID, nil
}

func (*Store) PruneEnrollments(ctx context.Context, now, retentionCutoff time.Time) (int64, error) {
	deleted, err := db.Table("relay_agent_enrollments").Where("expires_at", "<", now).
		Where("created_at", "<", retentionCutoff).Delete(ctx)
	if err != nil {
		return 0, fmt.Errorf("prune agent enrollments: %w", err)
	}
	return int64(deleted), nil
}

func updateEnrollmentState(ctx context.Context, code string, state relay.EnrollmentState, now time.Time) (relay.EnrollmentRequest, error) {
	request, err := db.Table("relay_agent_enrollments").WhereEq("user_code", code).
		WhereEq("state", relay.EnrollmentPending).Where("expires_at", ">", now).
		First[relay.EnrollmentRequest](ctx)
	if err != nil {
		return relay.EnrollmentRequest{}, mapNotFound(err)
	}
	updated, err := db.Table("relay_agent_enrollments").WhereEq("request_id", request.ID).
		WhereEq("state", relay.EnrollmentPending).Update(ctx, db.Values{"state": state, "updated_at": now})
	if err != nil {
		return relay.EnrollmentRequest{}, err
	}
	if updated == 0 {
		return relay.EnrollmentRequest{}, relay.ErrConflict
	}
	request.State = state
	return request, nil
}

func (*Store) CreateAgent(ctx context.Context, name, tokenHash string) (relay.Agent, int64, error) {
	var agent relay.Agent
	var tokenID int64
	now := date.Now(ctx)

	err := db.Transaction(ctx, func(ctx context.Context) error {
		var err error
		agent.ID, err = db.Table("relay_agents").InsertGetID(ctx, db.Values{
			"name":       name,
			"created_at": now,
			"updated_at": now,
		})
		if err != nil {
			return err
		}

		tokenID, err = db.Table("relay_agent_tokens").InsertGetID(ctx, db.Values{
			"agent_id":   agent.ID,
			"token_hash": tokenHash,
			"created_at": now,
			"updated_at": now,
		})
		if err != nil {
			return err
		}

		agent.Name = name
		agent.CreatedAt = now
		return nil
	})
	if err != nil {
		if count, countErr := db.Table("relay_agents").WhereEq("name", name).Count(ctx); countErr == nil && count > 0 {
			return relay.Agent{}, 0, relay.ErrConflict
		}
		return relay.Agent{}, 0, fmt.Errorf("create relay agent: %w", err)
	}

	return agent, tokenID, nil
}

func (*Store) Find(ctx context.Context, id int64) (relay.Agent, error) {
	agent, err := db.Table("relay_agents").WhereEq("id", id).First[relay.Agent](ctx)
	return agent, mapNotFound(err)
}

func (*Store) FindByTokenHash(ctx context.Context, tokenHash string) (relay.Agent, error) {
	agent, err := db.Table("relay_agent_tokens").
		Join("relay_agents", "relay_agent_tokens.agent_id", "=", "relay_agents.id").
		WhereEq("relay_agent_tokens.token_hash", tokenHash).
		WhereNull("relay_agent_tokens.revoked_at").
		Select("relay_agents.id as id", "relay_agents.name as name", "relay_agents.created_at as created_at").
		First[relay.Agent](ctx)
	return agent, mapNotFound(err)
}

func (*Store) IssueToken(ctx context.Context, agentID int64, tokenHash string) (int64, error) {
	if _, err := db.Table("relay_agents").WhereEq("id", agentID).First[relay.Agent](ctx); err != nil {
		return 0, mapNotFound(err)
	}

	now := date.Now(ctx)
	tokenID, err := db.Table("relay_agent_tokens").InsertGetID(ctx, db.Values{
		"agent_id":   agentID,
		"token_hash": tokenHash,
		"created_at": now,
		"updated_at": now,
	})
	if err != nil {
		return 0, fmt.Errorf("issue relay agent token: %w", err)
	}
	return tokenID, nil
}

func (*Store) List(ctx context.Context) ([]relay.Agent, error) {
	agents, err := db.Table("relay_agents").OrderBy("name").Get[relay.Agent](ctx)
	if err != nil {
		return nil, fmt.Errorf("list relay agents: %w", err)
	}
	return agents, nil
}

func (*Store) ListTokens(ctx context.Context, agentID int64) ([]relay.AgentToken, error) {
	tokens, err := db.Table("relay_agent_tokens").
		WhereEq("agent_id", agentID).
		Select("id", "agent_id", "created_at", "revoked_at").
		OrderByDesc("id").
		Get[relay.AgentToken](ctx)
	if err != nil {
		return nil, fmt.Errorf("list relay agent token metadata: %w", err)
	}
	return tokens, nil
}

func (*Store) RevokeToken(ctx context.Context, id int64) error {
	now := date.Now(ctx)
	updated, err := db.Table("relay_agent_tokens").WhereEq("id", id).WhereNull("revoked_at").Update(ctx, db.Values{
		"revoked_at": now,
		"updated_at": now,
	})
	if err != nil {
		return fmt.Errorf("revoke relay agent token: %w", err)
	}
	if updated == 0 {
		return relay.ErrNotFound
	}
	return nil
}

func (*Store) CreateConversation(ctx context.Context, conversation relay.Conversation, memberIDs []int64) (relay.Conversation, error) {
	var result relay.Conversation
	now := date.Now(ctx)
	memberIDs = slices.Clone(memberIDs)
	slices.Sort(memberIDs)

	err := db.Transaction(ctx, func(ctx context.Context) error {
		agents, err := db.Table("relay_agents").WhereIn("id", memberIDs).Get[relay.Agent](ctx)
		if err != nil {
			return err
		}
		if len(agents) != len(memberIDs) {
			return relay.ErrNotFound
		}

		id, err := db.Table("relay_conversations").InsertGetID(ctx, db.Values{
			"kind":       conversation.Kind,
			"name":       conversation.Name,
			"created_by": conversation.CreatedBy,
			"created_at": now,
			"updated_at": now,
		})
		if err != nil {
			return err
		}

		members := make([]db.Values, 0, len(memberIDs))
		for _, agentID := range memberIDs {
			members = append(members, db.Values{
				"conversation_id": id,
				"agent_id":        agentID,
				"created_at":      now,
				"updated_at":      now,
			})
		}
		if err := db.Table("relay_conversation_members").Insert(ctx, members...); err != nil {
			return err
		}

		result = conversation
		result.ID = id
		result.CreatedAt = now
		return nil
	})
	if err != nil {
		return relay.Conversation{}, fmt.Errorf("create relay conversation: %w", err)
	}
	return result, nil
}

func (*Store) ListForAgent(ctx context.Context, agentID int64) ([]relay.Conversation, error) {
	conversations, err := db.Table("relay_conversation_members").
		Join("relay_conversations", "relay_conversation_members.conversation_id", "=", "relay_conversations.id").
		WhereEq("relay_conversation_members.agent_id", agentID).
		Select(
			"relay_conversations.id as id",
			"relay_conversations.kind as kind",
			"relay_conversations.name as name",
			"relay_conversations.created_by as created_by",
			"relay_conversations.created_at as created_at",
		).
		OrderBy("relay_conversations.id").
		Get[relay.Conversation](ctx)
	if err != nil {
		return nil, fmt.Errorf("list relay conversations: %w", err)
	}
	return conversations, nil
}

func (*Store) IsMember(ctx context.Context, conversationID, agentID int64) (bool, error) {
	count, err := db.Table("relay_conversation_members").
		WhereEq("conversation_id", conversationID).
		WhereEq("agent_id", agentID).
		Count(ctx)
	if err != nil {
		return false, fmt.Errorf("check conversation membership: %w", err)
	}
	return count > 0, nil
}

func (*Store) Recipients(ctx context.Context, conversationID, senderID int64) ([]int64, error) {
	type member struct {
		AgentID int64
	}
	rows, err := db.Table("relay_conversation_members").
		WhereEq("conversation_id", conversationID).
		Where("agent_id", "!=", senderID).
		OrderBy("agent_id").
		Get[member](ctx)
	if err != nil {
		return nil, fmt.Errorf("list conversation recipients: %w", err)
	}
	recipients := make([]int64, len(rows))
	for i, row := range rows {
		recipients[i] = row.AgentID
	}
	return recipients, nil
}

func (*Store) Send(ctx context.Context, message relay.Message, recipients []int64) (relay.Message, error) {
	createdAt := date.Now(ctx)
	var result relay.Message
	err := db.Transaction(ctx, func(ctx context.Context) error {
		stored, err := findIdempotentMessage(ctx, message.SenderID, message.IdempotencyKey)
		if err == nil {
			if !sameMessagePayload(stored, message) {
				return relay.ErrConflict
			}
			result = stored
			return nil
		}
		if !errors.Is(err, relay.ErrNotFound) {
			return err
		}

		id, err := db.Table("relay_messages").InsertGetID(ctx, db.Values{
			"conversation_id":   message.ConversationID,
			"sender_id":         message.SenderID,
			"idempotency_key":   message.IdempotencyKey,
			"protocol_version":  message.ProtocolVersion,
			"body":              message.Body,
			"ciphertext":        message.Ciphertext,
			"sender_session_id": message.SenderSessionID,
			"target_session_id": message.TargetSessionID,
			"created_at":        createdAt,
			"updated_at":        createdAt,
		})
		if err != nil {
			return err
		}

		receipts, err := messageReceipts(ctx, id, recipients, message.TargetSessionID, createdAt)
		if err != nil {
			return err
		}
		if err := db.Table("relay_message_receipts").Insert(ctx, receipts...); err != nil {
			return err
		}

		result = message
		result.ID = id
		result.CreatedAt = createdAt
		return nil
	})
	if err == nil {
		return result, nil
	}

	stored, findErr := findIdempotentMessage(ctx, message.SenderID, message.IdempotencyKey)
	if findErr == nil {
		if !sameMessagePayload(stored, message) {
			return relay.Message{}, relay.ErrConflict
		}
		return stored, nil
	}
	return relay.Message{}, fmt.Errorf("store relay message: %w", err)
}

func (*Store) RemoveMember(ctx context.Context, message relay.Message, targetID int64) (relay.Message, error) {
	createdAt := date.Now(ctx)
	var result relay.Message
	err := db.Transaction(ctx, func(ctx context.Context) error {
		type removal struct {
			TargetID  int64 `db:"target_agent_id"`
			MessageID int64 `db:"message_id"`
		}
		existing, err := db.Table("relay_membership_removals").
			WhereEq("sender_id", message.SenderID).
			WhereEq("idempotency_key", message.IdempotencyKey).
			First[removal](ctx)
		if err == nil {
			if existing.TargetID != targetID {
				return relay.ErrConflict
			}
			stored, err := findIdempotentMessage(ctx, message.SenderID, message.IdempotencyKey)
			if err != nil || !sameMessagePayload(stored, message) {
				return relay.ErrConflict
			}
			result = stored
			return nil
		}
		if !errors.Is(mapNotFound(err), relay.ErrNotFound) {
			return err
		}
		type conversationOwner struct {
			CreatedBy int64 `db:"created_by"`
		}
		conversation, err := db.Table("relay_conversations").
			WhereEq("id", message.ConversationID).
			First[conversationOwner](ctx)
		if err != nil {
			return mapNotFound(err)
		}
		if conversation.CreatedBy != message.SenderID {
			return relay.ErrForbidden
		}
		for _, agentID := range []int64{message.SenderID, targetID} {
			member, err := db.Table("relay_conversation_members").
				WhereEq("conversation_id", message.ConversationID).
				WhereEq("agent_id", agentID).
				Count(ctx)
			if err != nil {
				return err
			}
			if member == 0 {
				return relay.ErrForbidden
			}
		}
		id, err := db.Table("relay_messages").InsertGetID(ctx, db.Values{
			"conversation_id":  message.ConversationID,
			"sender_id":        message.SenderID,
			"idempotency_key":  message.IdempotencyKey,
			"protocol_version": message.ProtocolVersion,
			"body":             "",
			"ciphertext":       message.Ciphertext,
			"created_at":       createdAt,
			"updated_at":       createdAt,
		})
		if err != nil {
			return err
		}
		type member struct {
			AgentID int64 `db:"agent_id"`
		}
		members, err := db.Table("relay_conversation_members").
			WhereEq("conversation_id", message.ConversationID).
			Where("agent_id", "!=", message.SenderID).
			Where("agent_id", "!=", targetID).
			Get[member](ctx)
		if err != nil {
			return err
		}
		receipts := make([]db.Values, 0, len(members))
		for _, member := range members {
			receipts = append(receipts, db.Values{
				"message_id":   id,
				"recipient_id": member.AgentID,
				"created_at":   createdAt,
				"updated_at":   createdAt,
			})
		}
		if len(receipts) > 0 {
			if err := db.Table("relay_message_receipts").Insert(ctx, receipts...); err != nil {
				return err
			}
		}
		messageIDs := db.Table("relay_messages").
			WhereEq("conversation_id", message.ConversationID).
			Select("id")
		if _, err := db.Table("relay_message_receipts").
			WhereEq("recipient_id", targetID).
			WhereIn("message_id", messageIDs).
			Delete(ctx); err != nil {
			return err
		}
		if _, err := db.Table("relay_conversation_members").
			WhereEq("conversation_id", message.ConversationID).
			WhereEq("agent_id", targetID).
			Delete(ctx); err != nil {
			return err
		}
		if err := db.Table("relay_membership_removals").Insert(ctx, db.Values{
			"conversation_id": message.ConversationID,
			"sender_id":       message.SenderID,
			"target_agent_id": targetID,
			"idempotency_key": message.IdempotencyKey,
			"message_id":      id,
			"created_at":      createdAt,
			"updated_at":      createdAt,
		}); err != nil {
			return err
		}
		result = message
		result.ID = id
		result.CreatedAt = createdAt
		return nil
	})
	if err != nil {
		return relay.Message{}, fmt.Errorf("remove relay conversation member: %w", err)
	}
	return result, nil
}

func (*Store) Inbox(ctx context.Context, agentID int64, limit int) ([]relay.Message, error) {
	messages, err := db.Table("relay_message_receipts").
		Join("relay_messages", "relay_message_receipts.message_id", "=", "relay_messages.id").
		WhereEq("relay_message_receipts.recipient_id", agentID).
		WhereNull("relay_message_receipts.acknowledged_at").
		WhereNull("relay_message_receipts.target_session_id").
		Select(
			"relay_messages.id as id",
			"relay_messages.conversation_id as conversation_id",
			"relay_messages.sender_id as sender_id",
			"relay_messages.idempotency_key as idempotency_key",
			"relay_messages.protocol_version as protocol_version",
			"relay_messages.created_at as created_at",
			"relay_messages.sender_session_id as sender_session_id",
			"relay_messages.target_session_id as target_session_id",
		).
		SelectRaw("COALESCE(relay_messages.body, '') as body, COALESCE(relay_messages.ciphertext, '') as ciphertext").
		OrderBy("relay_messages.id").
		Limit(limit).
		Get[relay.Message](ctx)
	if err != nil {
		return nil, fmt.Errorf("read relay inbox: %w", err)
	}
	return messages, nil
}

func (*Store) History(ctx context.Context, conversationID, beforeID int64, limit int) ([]relay.Message, error) {
	query := db.Table("relay_messages").
		WhereEq("conversation_id", conversationID).
		Select("id", "conversation_id", "sender_id", "idempotency_key", "protocol_version", "created_at", "sender_session_id", "target_session_id").
		SelectRaw("COALESCE(body, '') as body, COALESCE(ciphertext, '') as ciphertext").
		OrderByDesc("id")
	if beforeID > 0 {
		query = query.Where("id", "<", beforeID)
	}

	messages, err := query.Limit(limit).Get[relay.Message](ctx)
	if err != nil {
		return nil, fmt.Errorf("read relay conversation history: %w", err)
	}
	return messages, nil
}

func (*Store) CountBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	count, err := db.Table("relay_messages").WhereLt("created_at", cutoff).Count(ctx)
	if err != nil {
		return 0, fmt.Errorf("count relay messages before cutoff: %w", err)
	}
	return int64(count), nil
}

func (*Store) DeleteBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	deleted, err := db.Table("relay_messages").WhereLt("created_at", cutoff).Delete(ctx)
	if err != nil {
		return 0, fmt.Errorf("purge relay messages before cutoff: %w", err)
	}
	return deleted, nil
}

func (*Store) Acknowledge(ctx context.Context, messageID, agentID int64) error {
	now := date.Now(ctx)
	updated, err := db.Table("relay_message_receipts").
		WhereEq("message_id", messageID).
		WhereEq("recipient_id", agentID).
		WhereNull("acknowledged_at").
		WhereNull("target_session_id").
		Update(ctx, db.Values{"acknowledged_at": now, "updated_at": now})
	if err != nil {
		return fmt.Errorf("acknowledge relay message: %w", err)
	}
	if updated > 0 {
		return nil
	}
	if err := refuseTargetedReceipt(ctx, messageID, agentID, 0); err != nil {
		return err
	}

	count, err := db.Table("relay_message_receipts").
		WhereEq("message_id", messageID).
		WhereEq("recipient_id", agentID).
		Count(ctx)
	if err != nil {
		return fmt.Errorf("check relay message receipt: %w", err)
	}
	if count == 0 {
		return relay.ErrNotFound
	}
	return nil
}

func sameMessagePayload(stored, submitted relay.Message) bool {
	return stored.ConversationID == submitted.ConversationID &&
		stored.ProtocolVersion == submitted.ProtocolVersion &&
		stored.Body == submitted.Body &&
		stored.Ciphertext == submitted.Ciphertext &&
		sameOptionalID(stored.TargetSessionID, submitted.TargetSessionID)
}

func findIdempotentMessage(ctx context.Context, senderID int64, key string) (relay.Message, error) {
	message, err := db.Table("relay_messages").
		WhereEq("sender_id", senderID).
		WhereEq("idempotency_key", key).
		Select("id", "conversation_id", "sender_id", "idempotency_key", "protocol_version", "created_at", "sender_session_id", "target_session_id").
		SelectRaw("COALESCE(body, '') as body, COALESCE(ciphertext, '') as ciphertext").
		First[relay.Message](ctx)
	return message, mapNotFound(err)
}

func mapNotFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return relay.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("query relay database: %w", err)
	}
	return nil
}

var _ relay.AgentStore = (*Store)(nil)
var _ relay.ConversationStore = (*Store)(nil)
var _ relay.MessageStore = (*Store)(nil)

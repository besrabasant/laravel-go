package relaydashboard

import (
	"net"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

type Agent struct {
	ID                int64       `json:"id"`
	Name              string      `json:"name"`
	CreatedAt         time.Time   `json:"createdAt"`
	PendingInboxCount int64       `json:"pendingInboxCount"`
	Inbox             []InboxItem `json:"inbox"`
}

type InboxItem struct {
	ID             int64     `json:"id"`
	ConversationID int64     `json:"conversationId"`
	Sender         string    `json:"sender"`
	CreatedAt      time.Time `json:"createdAt"`
}

type Conversation struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	Members []string `json:"members"`
}

type Message struct {
	ID             int64              `json:"id"`
	ConversationID int64              `json:"conversationId"`
	SenderID       int64              `json:"senderId"`
	Sender         string             `json:"sender"`
	Protocol       string             `json:"protocol"`
	CreatedAt      time.Time          `json:"createdAt"`
	PendingCount   int64              `json:"pendingCount"`
	Recipients     []MessageRecipient `json:"recipients"`
}

type MessageRecipient struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Acknowledged bool   `json:"acknowledged"`
}

type dashboardData struct {
	Agents        []Agent        `json:"agents"`
	Conversations []Conversation `json:"conversations"`
	Messages      []Message      `json:"messages"`
}

type agentRow struct {
	ID        int64     `db:"id"`
	Name      string    `db:"name"`
	CreatedAt time.Time `db:"created_at"`
}

type countRow struct {
	AgentID int64 `db:"agent_id"`
	Count   int64 `db:"count"`
}

type conversationRow struct {
	ID   int64  `db:"id"`
	Name string `db:"name"`
	Kind string `db:"kind"`
}

type memberRow struct {
	ConversationID int64  `db:"conversation_id"`
	Name           string `db:"name"`
}

type messageRow struct {
	ID             int64     `db:"id"`
	ConversationID int64     `db:"conversation_id"`
	SenderID       int64     `db:"sender_id"`
	Sender         string    `db:"sender"`
	Protocol       string    `db:"protocol"`
	CreatedAt      time.Time `db:"created_at"`
}

type receiptRow struct {
	MessageID int64 `db:"message_id"`
	Pending   int64 `db:"pending"`
}

type messageRecipientRow struct {
	MessageID      int64      `db:"message_id"`
	ID             int64      `db:"id"`
	Name           string     `db:"name"`
	AcknowledgedAt *time.Time `db:"acknowledged_at"`
}

type inboxRow struct {
	RecipientID    int64     `db:"recipient_id"`
	ID             int64     `db:"id"`
	ConversationID int64     `db:"conversation_id"`
	Sender         string    `db:"sender"`
	CreatedAt      time.Time `db:"created_at"`
}

func Show(r *web.Request) *web.Response {
	ctx := r.Context()
	data := dashboardData{
		Agents:        make([]Agent, 0),
		Conversations: make([]Conversation, 0),
		Messages:      make([]Message, 0),
	}

	agents, err := db.Table("relay_agents").Select("id", "name", "created_at").OrderBy("name").Get[agentRow](ctx)
	if err != nil {
		return web.Fail(err)
	}
	pending, err := db.Table("relay_message_receipts").Select("recipient_id as agent_id").SelectRaw("count(*) as count").WhereNull("acknowledged_at").GroupBy("recipient_id").Get[countRow](ctx)
	if err != nil {
		return web.Fail(err)
	}
	pendingByAgent := make(map[int64]int64, len(pending))
	for _, count := range pending {
		pendingByAgent[count.AgentID] = count.Count
	}
	inboxRows, err := db.Table("relay_message_receipts").
		Join("relay_messages", "relay_messages.id", "=", "relay_message_receipts.message_id").
		Join("relay_agents", "relay_agents.id", "=", "relay_messages.sender_id").
		Select("relay_message_receipts.recipient_id", "relay_messages.id", "relay_messages.conversation_id", "relay_agents.name as sender", "relay_messages.created_at").
		WhereNull("relay_message_receipts.acknowledged_at").
		OrderByDesc("relay_message_receipts.id").
		Limit(100).
		Get[inboxRow](ctx)
	if err != nil {
		return web.Fail(err)
	}
	inboxesByAgent := make(map[int64][]InboxItem)
	for _, item := range inboxRows {
		inboxesByAgent[item.RecipientID] = append(inboxesByAgent[item.RecipientID], InboxItem{ID: item.ID, ConversationID: item.ConversationID, Sender: item.Sender, CreatedAt: item.CreatedAt})
	}
	for _, agent := range agents {
		data.Agents = append(data.Agents, Agent{ID: agent.ID, Name: agent.Name, CreatedAt: agent.CreatedAt, PendingInboxCount: pendingByAgent[agent.ID], Inbox: inboxesByAgent[agent.ID]})
	}

	conversations, err := db.Table("relay_conversations").Select("id", "name", "kind").OrderByDesc("id").Get[conversationRow](ctx)
	if err != nil {
		return web.Fail(err)
	}
	members, err := db.Table("relay_conversation_members").Join("relay_agents", "relay_agents.id", "=", "relay_conversation_members.agent_id").Select("relay_conversation_members.conversation_id", "relay_agents.name").OrderBy("relay_agents.name").Get[memberRow](ctx)
	if err != nil {
		return web.Fail(err)
	}
	membersByConversation := make(map[int64][]string, len(conversations))
	for _, member := range members {
		membersByConversation[member.ConversationID] = append(membersByConversation[member.ConversationID], member.Name)
	}
	for _, conversation := range conversations {
		data.Conversations = append(data.Conversations, Conversation{ID: conversation.ID, Name: conversation.Name, Kind: conversation.Kind, Members: membersByConversation[conversation.ID]})
	}

	messages, err := db.Table("relay_messages").Join("relay_agents", "relay_agents.id", "=", "relay_messages.sender_id").Select("relay_messages.id", "relay_messages.conversation_id", "relay_messages.sender_id", "relay_agents.name as sender", "relay_messages.protocol_version as protocol", "relay_messages.created_at").OrderByDesc("relay_messages.id").Limit(50).Get[messageRow](ctx)
	if err != nil {
		return web.Fail(err)
	}
	if len(messages) > 0 {
		ids := make([]int64, 0, len(messages))
		for _, message := range messages {
			ids = append(ids, message.ID)
		}
		receipts, err := db.Table("relay_message_receipts").Select("message_id").SelectRaw("sum(case when acknowledged_at is null then 1 else 0 end) as pending").WhereIn("message_id", ids).GroupBy("message_id").Get[receiptRow](ctx)
		if err != nil {
			return web.Fail(err)
		}
		pendingByMessage := make(map[int64]int64, len(receipts))
		for _, receipt := range receipts {
			pendingByMessage[receipt.MessageID] = receipt.Pending
		}
		recipients, err := db.Table("relay_message_receipts").
			Join("relay_agents", "relay_agents.id", "=", "relay_message_receipts.recipient_id").
			Select("relay_message_receipts.message_id", "relay_agents.id", "relay_agents.name", "relay_message_receipts.acknowledged_at").
			WhereIn("relay_message_receipts.message_id", ids).
			Get[messageRecipientRow](ctx)
		if err != nil {
			return web.Fail(err)
		}
		recipientsByMessage := make(map[int64][]MessageRecipient)
		for _, recipient := range recipients {
			recipientsByMessage[recipient.MessageID] = append(recipientsByMessage[recipient.MessageID], MessageRecipient{
				ID:           recipient.ID,
				Name:         recipient.Name,
				Acknowledged: recipient.AcknowledgedAt != nil,
			})
		}
		for _, message := range messages {
			messageRecipients := make([]MessageRecipient, 0, len(recipientsByMessage[message.ID]))
			messageRecipients = append(messageRecipients, recipientsByMessage[message.ID]...)
			data.Messages = append(data.Messages, Message{ID: message.ID, ConversationID: message.ConversationID, SenderID: message.SenderID, Sender: message.Sender, Protocol: message.Protocol, CreatedAt: message.CreatedAt, PendingCount: pendingByMessage[message.ID], Recipients: messageRecipients})
		}
	}

	return inertia.Render("Relay/Index", inertia.Props{"dashboard": data})
}

func LoopbackOnly(r *web.Request, next web.Next) *web.Response {
	clientIP := net.ParseIP(r.IP())
	if clientIP == nil || !clientIP.IsLoopback() {
		return web.Abort(404)
	}
	return next(r)
}

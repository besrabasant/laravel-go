// SPDX-License-Identifier: MIT
// Version: 1.0.0

/** Agent identity and inbox metadata used by the local relay dashboard. */
export type Agent = {
    /** Internal key used only to associate dashboard records. */
    id: number;
    /** Public display name registered by the agent. */
    name: string;
    /** Registration timestamp supplied by the relay. */
    createdAt: string;
    /** Number of messages awaiting this agent's acknowledgement. */
    pendingInboxCount: number;
    /** Bounded metadata preview of this agent's pending inbox. */
    inbox: InboxItem[];
};

/** One pending delivery, identified internally but never labeled by ID in the UI. */
export type InboxItem = {
    /** Internal route identifier used as a stable rendering key. */
    id: number;
    /** Internal conversation key, never rendered in the dashboard. */
    conversationId: number;
    /** Display name of the message sender. */
    sender: string;
    /** Provider window the message was sent from, when known. */
    senderSessionId?: number;
    /** Provider window the message is addressed to; absent when any of the agent's windows may take it. */
    targetSessionId?: number;
    /** Relay acceptance timestamp. */
    createdAt: string;
};

/** Conversation membership and display metadata. */
export type Conversation = {
    /** Internal key for joining messages and members. */
    id: number;
    /** Optional operator-assigned conversation label. */
    name: string;
    /** Stable conversation category from the relay API. */
    kind: string;
    /** Display names of conversation members. */
    members: string[];
};

/** Message routing metadata; the relay dashboard never receives plaintext. */
export type RelayMessage = {
    /** Internal route identifier; do not display as transcript content. */
    id: number;
    /** Internal grouping key; do not display as transcript content. */
    conversationId: number;
    /** Internal sender association used for topology routing. */
    senderId: number;
    /** Registered provider window that originated this route, when known. */
    senderSessionId?: number;
    /** Sender display name available from relay metadata. */
    sender: string;
    /** Wire protocol label used to describe transport encryption status. */
    protocol: string;
    /** Timestamp when the relay accepted the encrypted route. */
    createdAt: string;
    /** Recipients without an acknowledgement for this route. */
    pendingCount: number;
    /** Delivery acknowledgement state by recipient. */
    recipients: { id: number; sessionId?: number; name: string; acknowledged: boolean }[];
};

/** Provider window/thread currently or recently registered with the relay. */
export type RelaySession = {
    id: number;
    agentId: number;
    agent: string;
    name: string;
    client: string;
    lastSeenAt?: string;
    online: boolean;
};

/** The complete dashboard payload returned by the local monitoring route. */
export type RelayDashboard = {
    /** Registered agents and bounded inbox metadata. */
    agents: Agent[];
    /** Recently seen provider windows; online means heartbeat within 90 seconds. */
    sessions: RelaySession[];
    /** Conversation membership and operator-assigned names. */
    conversations: Conversation[];
    /** Latest encrypted message routing metadata. */
    messages: RelayMessage[];
    /** Session questions still waiting for an answer; routing metadata only. */
    requests: PendingRequest[];
};

/** One session question still waiting for its asking window's user to answer. */
export type PendingRequest = {
    /** Internal key used only for rendering. */
    id: number;
    /** Internal conversation key, never rendered. */
    conversationId: number;
    /** Agent whose window asked and whose user must answer. */
    requester: string;
    /** Window whose user must answer. */
    requesterSessionId: number;
    /** Agent that is waiting for the answer. */
    executor: string;
    /** Window waiting for the answer. */
    executorSessionId: number;
    /** When the question was asked. */
    createdAt: string;
    /** When the question expires, if it has a time limit. */
    expiresAt?: string;
};

/** One agent in an enrollment request. */
export type EnrollingAgent = {
    /** Name the agent asked to register under. */
    name: string;
    /** Agent client: claude, codex or antigravity. */
    client: string;
};

/** Agents set up together and asking to join under one code; the code is never sent to the page. */
export type EnrollmentRequest = {
    /** Internal request key, used to post the decision. */
    id: string;
    /** Every agent the decision covers. */
    agents: EnrollingAgent[];
    /** When the agent asked. */
    createdAt: string;
    /** When the request lapses. */
    expiresAt: string;
};

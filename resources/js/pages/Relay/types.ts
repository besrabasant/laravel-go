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
    /** Sender display name available from relay metadata. */
    sender: string;
    /** Wire protocol label used to describe transport encryption status. */
    protocol: string;
    /** Timestamp when the relay accepted the encrypted route. */
    createdAt: string;
    /** Recipients without an acknowledgement for this route. */
    pendingCount: number;
    /** Delivery acknowledgement state by recipient. */
    recipients: { id: number; name: string; acknowledged: boolean }[];
};

/** The complete dashboard payload returned by the local monitoring route. */
export type RelayDashboard = {
    /** Registered agents and bounded inbox metadata. */
    agents: Agent[];
    /** Conversation membership and operator-assigned names. */
    conversations: Conversation[];
    /** Latest encrypted message routing metadata. */
    messages: RelayMessage[];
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

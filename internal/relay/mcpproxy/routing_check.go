// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

// routedAsEncrypted reports whether the relay routed the message to the
// session the sender encrypted it for (none for an untargeted message).
func routedAsEncrypted(message map[string]any, encryptedTarget int64) bool {
	routed, _ := jsonInteger(message["target_session_id"])
	return routed == encryptedTarget
}

// refusedMessage withholds the text of a message the bridge will not
// show, recording why in its history status.
func refusedMessage(message map[string]any, decrypted DecryptedMessage, status string) map[string]any {
	message["body"] = ""
	message["history_status"] = status
	message[mlsSenderIdentityField] = decrypted.Sender.Identity
	message[mlsSenderFingerprintField] = decrypted.Sender.Fingerprint
	delete(message, "ciphertext")
	message["protocol_version"] = "mls-v1-refused"
	return message
}

// rememberReplyTarget records the session that sent the message.
func rememberReplyTarget(message map[string]any) {
	id, _ := jsonInteger(message["id"])
	session, _ := jsonInteger(message["sender_session_id"])
	replyTargets.Remember(id, session)
}

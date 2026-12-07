// SPDX-License-Identifier: MIT
// Version: 1.0.0

//! Read-only view of a conversation's MLS group membership, taken from this
//! installation's own authenticated group state rather than the relay.

use openmls_traits::OpenMlsProvider;

use crate::groups::{GroupError, load_conversation_group};

/// Returns the credential identity of every member of the conversation's
/// local MLS group, in leaf order. Agent Relay credentials are
/// `<client>:<agent name>`, for example `claude:alice`.
///
/// Fails with [`GroupError::GroupNotFound`] when this installation has no
/// group for the conversation, and with
/// [`GroupError::InvalidRecipientIdentity`] when a credential is not UTF-8,
/// so callers can fail closed.
///
/// ```ignore
/// let members = group_member_identities(&provider, 9)?;
/// assert_eq!(members, ["claude:alice", "codex:bob"]);
/// ```
pub fn group_member_identities<Provider: OpenMlsProvider>(
    provider: &Provider,
    conversation_id: u64,
) -> Result<Vec<String>, GroupError> {
    let group = load_conversation_group(provider, conversation_id)?;
    group
        .members()
        .map(|member| {
            String::from_utf8(member.credential.serialized_content().to_vec())
                .map_err(|_| GroupError::InvalidRecipientIdentity)
        })
        .collect()
}

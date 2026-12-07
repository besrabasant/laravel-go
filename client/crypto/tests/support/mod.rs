// SPDX-License-Identifier: MIT
// Version: 1.0.0

//! Shared support modules for Agent Relay MLS integration tests.

/// Provides encrypted agent state and expired invitation fixtures.
pub(crate) mod expired_invitation_fixture;

/// Completes invitations and verifies recovered group message delivery.
pub(crate) mod recovered_invitation;

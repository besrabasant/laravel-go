// SPDX-License-Identifier: MIT
// Version: 1.0.0

//! Covers durable MLS invitations that resume after a recipient's KeyPackage expires.

mod support;

use support::{expired_invitation_fixture, recovered_invitation};

/// TestExpiredKeyPackageRecoveryCompletesTheSamePinnedMLSInvitation exercises expiry through decryption.
#[test]
fn test_expired_key_package_recovery_completes_the_same_pinned_mls_invitation() {
    let scenario = expired_invitation_fixture::prepare_expired_invitation();
    recovered_invitation::verify_expired_invitation_recovery(&scenario);
}

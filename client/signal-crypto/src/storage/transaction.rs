// SPDX-License-Identifier: AGPL-3.0-only
// Version: 1.0.0

//! Transaction guard for atomic Signal ratchet and local outbox changes.

use std::rc::Rc;

use rusqlite::Connection;

/// Rolls back an unfinished protocol operation when the caller exits early or returns an error.
pub struct SignalStoreTransaction {
    /// Shares the SQLCipher connection used by all protocol storage trait clones.
    pub(super) connection: Rc<Connection>,
    /// Prevents Drop from rolling back after an explicit commit succeeded.
    completed: bool,
}

/// Begins an immediate write transaction to serialize state changes within the local bridge.
pub(super) fn begin_signal_transaction(
    connection: Rc<Connection>,
) -> Result<SignalStoreTransaction, rusqlite::Error> {
    connection.execute_batch("BEGIN IMMEDIATE")?;
    Ok(SignalStoreTransaction {
        connection,
        completed: false,
    })
}

impl SignalStoreTransaction {
    /// Commits ratchet, replay-protection, and outbox writes before network submission.
    pub fn commit(mut self) -> Result<(), rusqlite::Error> {
        self.connection.execute_batch("COMMIT")?;
        self.completed = true;
        Ok(())
    }
}

impl Drop for SignalStoreTransaction {
    /// Rolls back database changes whenever the caller did not complete the operation.
    fn drop(&mut self) {
        if !self.completed {
            let _ = self.connection.execute_batch("ROLLBACK");
        }
    }
}

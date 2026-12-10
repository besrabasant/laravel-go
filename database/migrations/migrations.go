// SPDX-License-Identifier: MIT
// Version: 1.0.0

package migrations

import "go.laravel.com/db"

// All lists the migrations in the order they run; names are their
// stable identity in the migrations table.
var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "0001_01_01_000003_create_relay_tables", Run: createRelayTables},
	{Name: "0001_01_01_000004_add_created_at_index_to_relay_messages", Run: addCreatedAtIndexToRelayMessages},
	{Name: "0001_01_01_000005_create_agent_enrollments_table", Run: createAgentEnrollmentsTable},
	{Name: "2026_12_03_155251_add_protocol_version_and_ciphertext_to_relay_messages", Run: addProtocolVersionAndCiphertextToRelayMessages},
	{Name: "2026_12_04_000000_create_relay_key_packages_table", Run: createRelayKeyPackagesTable},
	{Name: "2026_12_04_100000_add_idempotent_key_package_consumption", Run: addIdempotentKeyPackageConsumption},
	{Name: "2026_12_04_120000_create_relay_membership_removals", Run: createRelayMembershipRemovals},
	{Name: "2026_12_08_120000_create_relay_sessions", Run: createRelaySessions},
	{Name: "2026_12_09_090000_create_relay_session_requests", Run: createRelaySessionRequests},
	{Name: "2026_12_09_120000_add_enrollment_groups", Run: addEnrollmentGroups},
	{Name: "2026_12_10_120000_add_relay_session_request_indexes", Run: addRelaySessionRequestIndexes},
}

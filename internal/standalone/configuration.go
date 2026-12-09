// SPDX-License-Identifier: MIT
// Version: 1.0.0

package standalone

import (
	"path/filepath"
	"strings"
)

// configuration is the .env a standalone server starts with: production
// settings, SQLite in the data folder, and no background workers needed.
func configuration(directory, key string) string {
	lines := []string{
		"APP_NAME=\"Agent Relay\"",
		"APP_ENV=production",
		"APP_KEY=" + key,
		"APP_DEBUG=false",
		"APP_URL=http://127.0.0.1:8000",
		"LOG_CHANNEL=stderr",
		"LOG_LEVEL=info",
		"DATABASE_URL=sqlite:" + filepath.ToSlash(filepath.Join(directory, "database.sqlite")),
		"SESSION_DRIVER=database",
		"CACHE_STORE=database",
		"QUEUE_CONNECTION=sync",
		"BROADCAST_CONNECTION=log",
	}
	return strings.Join(lines, "\n") + "\n"
}

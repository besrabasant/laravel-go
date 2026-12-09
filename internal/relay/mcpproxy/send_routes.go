// SPDX-License-Identifier: MIT
// Version: 1.0.0

package mcpproxy

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// sendRouteLimit bounds the remembered routes.
const sendRouteLimit = 200

// sendRouteFile keeps each pending send's target session by idempotency
// key in an owner-only file, because the MLS outbox that retries a send
// stores only the ciphertext: a retry, even from another window's bridge,
// keeps the target the message was encrypted for.
type sendRouteFile struct {
	mu   sync.Mutex
	path string
}

// sendRoutes is set when the bridge starts.
var sendRoutes = &sendRouteFile{}

// useSendRoutes points the routes at the installation's file.
func useSendRoutes(installationID string) {
	offers, err := LiveOffersPath(installationID)
	if err != nil {
		return
	}
	sendRoutes.mu.Lock()
	sendRoutes.path = filepath.Join(filepath.Dir(offers), installationID+".send-routes.json")
	sendRoutes.mu.Unlock()
}

// sendRoute is one remembered target.
type sendRoute struct {
	Key    string `json:"key"`
	Target int64  `json:"target"`
}

// Put records the target of the send with key.
func (file *sendRouteFile) Put(key string, target int64) error {
	file.mu.Lock()
	defer file.mu.Unlock()
	if file.path == "" || target <= 0 {
		return nil
	}
	routes := append(file.load(), sendRoute{Key: key, Target: target})
	encoded, err := json.Marshal(routes[max(0, len(routes)-sendRouteLimit):])
	if err != nil {
		return err
	}
	return os.WriteFile(file.path, encoded, 0o600)
}

// Get returns the target recorded for key, or 0.
func (file *sendRouteFile) Get(key string) int64 {
	file.mu.Lock()
	defer file.mu.Unlock()
	routes := file.load()
	for index := len(routes) - 1; index >= 0; index-- {
		if routes[index].Key == key {
			return routes[index].Target
		}
	}
	return 0
}

// load reads the routes; a missing or unreadable file has none.
func (file *sendRouteFile) load() []sendRoute {
	var routes []sendRoute
	if data, err := os.ReadFile(file.path); err == nil {
		_ = json.Unmarshal(data, &routes)
	}
	return routes
}

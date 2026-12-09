// SPDX-License-Identifier: MIT
// Version: 1.0.0

package standalone

import "testing"

// TestAgentCommandsIgnoreAnotherProjectsEnvFile runs the bridge from a
// folder holding another application's .env with the data folder, and keeps
// server commands there on that .env.
func TestAgentCommandsIgnoreAnotherProjectsEnvFile(t *testing.T) {
	project := startPlace{hasEnvFile: true}
	cases := []struct {
		name  string
		place startPlace
		args  []string
		want  bool
	}{
		{"bridge in a Laravel project", project, []string{"relay:agent:proxy", "--client", "codex"}, true},
		{"server in its deployment folder", project, []string{"serve"}, false},
		{"agent admin in its deployment folder", project, []string{"relay:agent:create"}, false},
		{"bridge in the relay checkout", startPlace{inCheckout: true}, []string{"relay:agent:proxy"}, false},
		{"bridge with APP_KEY set", startPlace{hasAppKey: true}, []string{"relay:agent:proxy"}, false},
		{"server with no configuration", startPlace{}, []string{"serve"}, true},
	}
	for _, c := range cases {
		if got := usesDataFolder(c.place, c.args); got != c.want {
			t.Errorf("%s: usesDataFolder = %v, want %v", c.name, got, c.want)
		}
	}
}

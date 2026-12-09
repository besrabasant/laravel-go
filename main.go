// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Command agent-relay runs the relay server, its console commands and the
// agent-side bridge.
package main

import (
	"fmt"
	"os"

	laravel "go.laravel.com"

	"app/bootstrap"
	"app/internal/standalone"
)

// main starts the standalone data-folder mode outside a configured deployment,
// and the configured application otherwise.
func main() {
	if standalone.Applies(os.Args[1:]) {
		if err := standalone.Run(bootstrap.Options(), os.Args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, "agent-relay:", err)
			os.Exit(1)
		}
		return
	}
	laravel.Run(bootstrap.Options())
}

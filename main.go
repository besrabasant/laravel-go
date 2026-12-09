package main

import (
	"fmt"
	"os"

	laravel "go.laravel.com"

	"app/bootstrap"
	"app/internal/standalone"
)

func main() {
	if standalone.Applies() {
		if err := standalone.Run(bootstrap.Options(), os.Args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, "agent-relay:", err)
			os.Exit(1)
		}
		return
	}
	laravel.Run(bootstrap.Options())
}

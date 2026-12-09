// SPDX-License-Identifier: MIT
// Version: 1.0.0

package standalone

import (
	"context"
	"os"
	"path/filepath"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"

	"app/internal/buildinfo"
	"app/internal/webassets"
)

// Applies reports whether this start uses the standalone data folder: it
// runs outside a source checkout, with no .env in the working folder and no
// APP_KEY in the environment (as a deployment with its own configuration
// has).
func Applies() bool {
	_, inCheckout := os.Stat(filepath.Join(config.Root(), "go.mod"))
	_, hasEnv := os.Stat(".env")
	_, hasKey := os.LookupEnv("APP_KEY")
	return inCheckout != nil && hasEnv != nil && !hasKey
}

// Serving reports whether args start the server.
func Serving(args []string) bool { return len(args) == 0 || args[0] == "serve" }

// Run runs the command in args against the data folder: serve prepares the
// folder and applies migrations first; any other command uses the folder
// only when a server was set up there.
func Run(options laravel.Options, args []string) error {
	directory, err := DataFolder()
	if err != nil {
		return err
	}
	if Serving(args) {
		if err := NewServerHome(OSFiles{}, webassets.Public(), buildinfo.Version).Prepare(directory); err != nil {
			return err
		}
	}
	if err := useFolder(directory); err != nil {
		return err
	}
	return runApp(options, Serving(args))
}

// useFolder loads the folder's .env and makes it the base path, when it
// has one; the working directory is left unchanged.
func useFolder(directory string) error {
	if _, err := os.Stat(filepath.Join(directory, ".env")); err != nil {
		return nil
	}
	if err := config.ReadEnv(directory).Export(); err != nil {
		return err
	}
	return os.Setenv("APP_BASE_PATH", directory)
}

// runApp builds the application, migrates when serving, then runs the
// command line.
func runApp(options laravel.Options, serving bool) error {
	app, err := laravel.New(options)
	if err != nil {
		return err
	}
	defer app.Close()
	if serving {
		c := console.New(os.Stdin, os.Stdout, os.Stderr)
		if err := app.Call(context.Background(), c, "migrate", "--force"); err != nil {
			return err
		}
	}
	return app.Run(context.Background())
}

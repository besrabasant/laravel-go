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

// startPlace describes where the binary was started.
type startPlace struct {
	inCheckout bool // inside the relay's source checkout
	hasEnvFile bool // the working folder has a .env
	hasAppKey  bool // APP_KEY is set in the environment
}

// Applies reports whether the command in args uses the standalone data
// folder; see [usesDataFolder].
func Applies(args []string) bool {
	_, checkout := os.Stat(filepath.Join(config.Root(), "go.mod"))
	_, envFile := os.Stat(".env")
	_, appKey := os.LookupEnv("APP_KEY")
	place := startPlace{inCheckout: checkout == nil, hasEnvFile: envFile == nil, hasAppKey: appKey}
	return usesDataFolder(place, args)
}

// usesDataFolder is true outside a source checkout with no APP_KEY set (as a
// deployment with its own configuration has), unless the working folder has
// a .env for a server command. An agent-side command ignores a .env in the
// working folder: it is the project the agent was opened in, such as another
// Laravel application, not the relay's configuration.
func usesDataFolder(place startPlace, args []string) bool {
	if place.inCheckout || place.hasAppKey {
		return false
	}
	return !place.hasEnvFile || ClientCommand(args)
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
	return runApp(options, directory, Serving(args))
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

// runApp builds the application from the process environment and the data
// folder's .env, never a .env in the working folder, migrates when serving,
// then runs the command line.
func runApp(options laravel.Options, directory string, serving bool) error {
	options.Env = config.ReadEnv(directory)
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

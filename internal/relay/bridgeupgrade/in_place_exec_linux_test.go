// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build linux

package bridgeupgrade

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Environment of the helper bridge process.
const (
	helperBridgeEnvironment = "BRIDGEUPGRADE_TEST_HELPER_BRIDGE"
	generationEnvironment   = "BRIDGEUPGRADE_TEST_GENERATION"
)

// TestReplacedImageKeepsTheAgentSession runs a real bridge process, has it
// exec itself through [InPlaceUpgrade], and checks the same client session
// is then served by the new image under the same PID.
func TestReplacedImageKeepsTheAgentSession(t *testing.T) {
	session, wait := startHelperBridge(t)
	first := whoami(t, session)
	if _, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "upgrade"}); err != nil {
		t.Fatal(err)
	}
	second := awaitGeneration(t, session, "2")
	if first.Generation != "1" || second.PID != first.PID {
		t.Fatalf("before %+v, after %+v", first, second)
	}
	_ = session.Close()
	wait()
}

// TestExecHelperBridge is the helper bridge process, not a test of its own.
func TestExecHelperBridge(t *testing.T) {
	if os.Getenv(helperBridgeEnvironment) == "" {
		t.Skip("helper process for TestReplacedImageKeepsTheAgentSession")
	}
	resume, err := TakeResumeState()
	if err != nil {
		os.Exit(3)
	}
	transport := NewStdioTransport(resume)
	server := mcp.NewServer(&mcp.Implementation{Name: "helper-bridge", Version: "1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "whoami"}, whoamiTool)
	mcp.AddTool(server, &mcp.Tool{Name: "upgrade"}, upgradeTool(transport))
	_ = server.Run(context.Background(), transport)
	os.Exit(0)
}

// identity is what the helper bridge's whoami tool reports.
type identity struct {
	PID        int    `json:"pid"`
	Generation string `json:"generation"`
}

// startHelperBridge starts the helper as an agent would and connects to it.
func startHelperBridge(t *testing.T) (*mcp.ClientSession, func()) {
	t.Helper()
	command := exec.Command(os.Args[0], "-test.run=^TestExecHelperBridge$")
	command.Env = append(os.Environ(), helperBridgeEnvironment+"=1", generationEnvironment+"=1")
	command.Stderr = os.Stderr
	stdin, err := command.StdinPipe()
	stdout, err2 := command.StdoutPipe()
	if err := errors.Join(err, err2, command.Start()); err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "test-agent", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.IOTransport{Reader: stdout, Writer: stdin}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return session, func() { _ = command.Wait() }
}

// awaitGeneration calls whoami, with idle gaps for the upgrade, until the
// given image answers.
func awaitGeneration(t *testing.T, session *mcp.ClientSession, generation string) identity {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if current := whoami(t, session); current.Generation == generation {
			return current
		}
	}
	t.Fatalf("generation %s never answered", generation)
	return identity{}
}

// whoami calls the helper's whoami tool.
func whoami(t *testing.T, session *mcp.ClientSession) identity {
	t.Helper()
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "whoami"})
	if err != nil {
		t.Fatal(err)
	}
	structured, _ := result.StructuredContent.(map[string]any)
	pid, _ := structured["pid"].(float64)
	generation, _ := structured["generation"].(string)
	return identity{PID: int(pid), Generation: generation}
}

// whoamiTool reports the process and the image generation serving it.
func whoamiTool(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, identity, error) {
	return nil, identity{PID: os.Getpid(), Generation: os.Getenv(generationEnvironment)}, nil
}

// upgradeTool starts replacing the helper's image with the next generation
// once the session is idle; the answer goes out first.
func upgradeTool(transport *StdioTransport) mcp.ToolHandlerFor[struct{}, struct{}] {
	return func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, struct{}, error) {
		go replaceHelperImage(transport)
		return nil, struct{}{}, nil
	}
}

// replaceHelperImage retries while the session is busy; any other failure
// ends the helper, which fails the test.
func replaceHelperImage(transport *StdioTransport) {
	path, _ := os.Executable()
	upgrade := InPlaceUpgrade{Session: transport.Connection(), Store: InheritedResumeStore{},
		Image:       ProcessImage{Path: path, Args: os.Args},
		Environment: WithEnvironmentEntry(os.Environ(), generationEnvironment+"=2"), StopWorkers: func() {}}
	for errors.Is(upgrade.Replace(), ErrBusy) {
		time.Sleep(5 * time.Millisecond)
	}
	os.Exit(4)
}

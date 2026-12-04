package mcpproxy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type echoInput struct {
	Value string `json:"value"`
}

type echoOutput struct {
	Value string `json:"value"`
}

func TestBridgeForwardsToolsAndKeepsBearerAuthOnUpstream(t *testing.T) {
	backend := mcp.NewServer(&mcp.Implementation{Name: "test-relay", Version: "test"}, nil)
	mcp.AddTool[echoInput, echoOutput](backend, &mcp.Tool{Name: "echo", Description: "Echo a value"}, func(_ context.Context, _ *mcp.CallToolRequest, input echoInput) (*mcp.CallToolResult, echoOutput, error) {
		return nil, echoOutput{Value: input.Value}, nil
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return backend }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	httpServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer test-token" {
			http.Error(writer, "unauthorized", http.StatusUnauthorized)
			return
		}
		handler.ServeHTTP(writer, request)
	}))
	defer httpServer.Close()

	ctx := context.Background()
	remote, err := ConnectRemote(ctx, httpServer.URL, "test-token")
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()
	forwarder, err := NewForwardingServer(ctx, remote)
	if err != nil {
		t.Fatal(err)
	}

	localClientTransport, localServerTransport := mcp.NewInMemoryTransports()
	localServerSession, err := forwarder.Connect(ctx, localServerTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer localServerSession.Close()
	localClient := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "test"}, nil)
	localClientSession, err := localClient.Connect(ctx, localClientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer localClientSession.Close()

	listed, err := localClientSession.ListTools(ctx, &mcp.ListToolsParams{})
	if err != nil {
		t.Fatal(err)
	}
	if len(listed.Tools) != 1 || listed.Tools[0].Name != "echo" {
		t.Fatalf("local tool list = %+v", listed.Tools)
	}
	result, err := localClientSession.CallTool(ctx, &mcp.CallToolParams{Name: "echo", Arguments: map[string]string{"value": "hello"}})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError || result.StructuredContent == nil {
		t.Fatalf("tool result = %+v", result)
	}
	structured, ok := result.StructuredContent.(map[string]any)
	if !ok || structured["value"] != "hello" {
		t.Fatalf("structured tool result = %#v", result.StructuredContent)
	}
}

func TestMcpEndpointRequiresHttpsOutsideLoopback(t *testing.T) {
	if _, err := mcpEndpoint("http://relay.example.test"); err == nil {
		t.Fatal("mcpEndpoint() unexpectedly accepted a remote plaintext URL")
	}
	if endpoint, err := mcpEndpoint("http://127.0.0.1:8000/"); err != nil || endpoint != "http://127.0.0.1:8000/mcp" {
		t.Fatalf("mcpEndpoint() = (%q, %v)", endpoint, err)
	}
}

func TestPublishKeyPackageUsesAuthenticatedRelayTool(t *testing.T) {
	type publishInput struct {
		KeyPackage string `json:"key_package"`
	}
	var (
		mu        sync.Mutex
		published string
	)
	backend := mcp.NewServer(&mcp.Implementation{Name: "test-relay", Version: "test"}, nil)
	mcp.AddTool[publishInput, map[string]bool](backend, &mcp.Tool{Name: "publish_key_package"}, func(_ context.Context, _ *mcp.CallToolRequest, input publishInput) (*mcp.CallToolResult, map[string]bool, error) {
		mu.Lock()
		published = input.KeyPackage
		mu.Unlock()
		return nil, map[string]bool{"published": true}, nil
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return backend }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	httpServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer test-token" {
			http.Error(writer, "unauthorized", http.StatusUnauthorized)
			return
		}
		handler.ServeHTTP(writer, request)
	}))
	defer httpServer.Close()

	if err := PublishKeyPackage(context.Background(), httpServer.URL, "test-token", "c2lnbmVkLWtleS1wYWNrYWdl"); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if published != "c2lnbmVkLWtleS1wYWNrYWdl" {
		t.Fatalf("published package = %q", published)
	}
}

func TestReplaceKeyPackageUsesAuthenticatedRelayTool(t *testing.T) {
	type replaceInput struct {
		KeyPackage string `json:"key_package"`
	}
	var replaced string
	backend := mcp.NewServer(&mcp.Implementation{Name: "test-relay", Version: "test"}, nil)
	mcp.AddTool[replaceInput, map[string]bool](backend, &mcp.Tool{Name: "replace_key_package"}, func(_ context.Context, _ *mcp.CallToolRequest, input replaceInput) (*mcp.CallToolResult, map[string]bool, error) {
		replaced = input.KeyPackage
		return nil, map[string]bool{"replaced": true}, nil
	})
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return backend }, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	httpServer := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Header.Get("Authorization") != "Bearer test-token" {
			http.Error(writer, "unauthorized", http.StatusUnauthorized)
			return
		}
		handler.ServeHTTP(writer, request)
	}))
	defer httpServer.Close()

	if err := ReplaceKeyPackage(context.Background(), httpServer.URL, "test-token", "cHFfa2V5X3BhY2thZ2U="); err != nil {
		t.Fatal(err)
	}
	if replaced != "cHFfa2V5X3BhY2thZ2U=" {
		t.Fatalf("replacement package = %q", replaced)
	}
}

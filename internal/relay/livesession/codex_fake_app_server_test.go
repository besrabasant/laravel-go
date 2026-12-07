// SPDX-License-Identifier: MIT
// Version: 1.0.0

//go:build unix

package livesession

import (
	"encoding/json"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/gorilla/websocket"
)

// codexFrames are the redacted Codex 0.174.0 frames in testdata.
type codexFrames struct {
	Initialize       json.RawMessage   `json:"initialize"`
	Unsolicited      []json.RawMessage `json:"unsolicited"`
	ThreadLoadedList json.RawMessage   `json:"threadLoadedList"`
	ThreadRead       json.RawMessage   `json:"threadRead"`
	ThreadResume     json.RawMessage   `json:"threadResume"`
	TurnStart        json.RawMessage   `json:"turnStart"`
	ServerRequest    json.RawMessage   `json:"serverRequest"`
}

// loadCodexFrames reads testdata/codex-app-server/frames.json.
func loadCodexFrames(t *testing.T) codexFrames {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "codex-app-server", "frames.json"))
	var frames codexFrames
	if err == nil {
		err = json.Unmarshal(raw, &frames)
	}
	if err != nil {
		t.Fatal(err)
	}
	return frames
}

// fakeAppServer speaks the daemon's observed framing: WebSocket text
// frames of JSON-RPC without "jsonrpc", unsolicited notifications before
// the first reply, and an approval server request before the turn/start
// reply. results holds the result per method; unscripted methods get {}.
type fakeAppServer struct {
	socketPath string
	failures   map[string]string // Error message to answer per method.
	silentTurn bool              // Never answer turn/start, like a daemon that stalls.
	oversized  bool              // Answer initialize with a message over the read limit.
	frames     codexFrames
	results    map[string]any
	cwds       map[string]string // thread/read cwd per thread ID, over the scripted one.
	mu         sync.Mutex
	received   []map[string]any
}

// attendedThreads is the default daemon state from the sample frames: both
// test threads are loaded, take direct input, and ask the user.
func attendedThreads(frames codexFrames) map[string]any {
	return map[string]any{
		"initialize":         frames.Initialize,
		"thread/loaded/list": frames.ThreadLoadedList,
		"thread/read":        threadReadResult(frames, "/home/user/project", true),
		"thread/resume":      frames.ThreadResume,
		"turn/start":         frames.TurnStart,
	}
}

// threadReadResult is the sample thread/read reply with cwd and
// canAcceptDirectInput set.
func threadReadResult(frames codexFrames, cwd string, direct bool) map[string]any {
	var reply map[string]map[string]any
	_ = json.Unmarshal(frames.ThreadRead, &reply)
	reply["thread"]["cwd"], reply["thread"]["canAcceptDirectInput"] = cwd, direct
	return map[string]any{"thread": reply["thread"]}
}

// windows is a [CodexAttendance] that finds a fixed number of Codex
// windows in every directory.
type windows int

// Clients returns the fixed count.
func (count windows) Clients(string, string) (int, error) { return int(count), nil }

// startFakeAppServer listens in a fresh owner-only directory.
func startFakeAppServer(t *testing.T) *fakeAppServer {
	t.Helper()
	frames := loadCodexFrames(t)
	server := &fakeAppServer{socketPath: filepath.Join(shortTempDir(t), "app-server-control.sock"), frames: frames, results: attendedThreads(frames), failures: map[string]string{},
		cwds: map[string]string{"019a5c1e-7a6b-7c2d-9e0f-112233445566": "/home/user/main"}}
	listener, err := net.Listen("unix", server.socketPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() { _ = http.Serve(listener, http.HandlerFunc(server.serve)) }()
	return server
}

// serve upgrades the connection and answers each message in order.
func (server *fakeAppServer) serve(writer http.ResponseWriter, request *http.Request) {
	conn, err := (&websocket.Upgrader{}).Upgrade(writer, request, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	for server.answerNext(conn) {
	}
}

// answerNext reads one message and writes its frames; false ends the
// connection.
func (server *fakeAppServer) answerNext(conn *websocket.Conn) bool {
	var message map[string]any
	if conn.ReadJSON(&message) != nil {
		return false
	}
	server.record(message)
	for _, frame := range server.replies(message) {
		if conn.WriteMessage(websocket.TextMessage, frame) != nil {
			return false
		}
	}
	return true
}

// record keeps one received message.
func (server *fakeAppServer) record(message map[string]any) {
	server.mu.Lock()
	defer server.mu.Unlock()
	server.received = append(server.received, message)
}

// messages returns a copy of what the server received so far.
func (server *fakeAppServer) messages() []map[string]any {
	server.mu.Lock()
	defer server.mu.Unlock()
	return append([]map[string]any(nil), server.received...)
}

// replies returns the frames sent for one message: notifications get none;
// initialize is preceded by the unsolicited notifications and turn/start by
// the approval server request.
func (server *fakeAppServer) replies(message map[string]any) [][]byte {
	method, _ := message["method"].(string)
	if message["id"] == nil || method == "" || (method == "turn/start" && server.silentTurn) {
		return nil
	}
	var frames [][]byte
	switch method {
	case "initialize":
		frames = asFrames(server.frames.Unsolicited)
	case "turn/start":
		frames = [][]byte{server.frames.ServerRequest}
	}
	return append(frames, server.reply(message["id"], method, server.resultFor(method, message["params"])))
}

// resultFor is the scripted result; a thread/read reply names the thread
// asked for and its cwd from cwds when set.
func (server *fakeAppServer) resultFor(method string, params any) any {
	result, scripted := server.results[method]
	if method != "thread/read" || !scripted {
		return result
	}
	id, _ := params.(map[string]any)["threadId"].(string)
	thread := maps.Clone(result.(map[string]any)["thread"].(map[string]any))
	thread["id"] = id
	if cwd, set := server.cwds[id]; set {
		thread["cwd"] = cwd
	}
	return map[string]any{"thread": thread}
}

// reply encodes the response to request id for method.
func (server *fakeAppServer) reply(id any, method string, result any) []byte {
	response := map[string]any{"id": id, "result": map[string]any{}}
	if result != nil {
		response["result"] = result
	}
	if method == "initialize" && server.oversized {
		response["result"] = map[string]any{"padding": strings.Repeat("x", appServerReadLimit)}
	}
	if message, fails := server.failures[method]; fails {
		response = map[string]any{"id": id, "error": map[string]any{"code": -32600, "message": message}}
	}
	frame, _ := json.Marshal(response)
	return frame
}

// asFrames converts raw JSON messages to frame payloads.
func asFrames(messages []json.RawMessage) [][]byte {
	frames := make([][]byte, 0, len(messages))
	for _, message := range messages {
		frames = append(frames, message)
	}
	return frames
}

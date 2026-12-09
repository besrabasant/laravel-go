// SPDX-License-Identifier: MIT
// Version: 1.0.0

package bridgeupgrade

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
)

// resumeStateFormat is the version of the encoded [ResumeState]. A new image
// refuses any other version rather than guessing at a session it cannot
// replay.
const resumeStateFormat = 1

// errNotAnOpeningRequest refuses a saved handshake that does not start with
// initialize or server/discover.
var errNotAnOpeningRequest = errors.New("the saved handshake does not start with initialize or server/discover")

// ResumeState is what an image passes to the image that replaces it: the
// agent's handshake, replayed into the new server and answered there, and
// the bytes the old image read from the agent but had not processed yet.
type ResumeState struct {
	// Format is [resumeStateFormat].
	Format int `json:"format"`
	// Opening is the agent's initialize or server/discover request as it
	// arrived; empty when the agent sent neither.
	Opening json.RawMessage `json:"opening,omitempty"`
	// Initialized is the agent's notifications/initialized, when it sent one.
	Initialized json.RawMessage `json:"initialized,omitempty"`
	// Unread is the agent's input the old image read but never handed to its
	// server, possibly ending in an incomplete line.
	Unread []byte `json:"unread,omitempty"`
}

// NewResumeState records the handshake, whose parts may be nil, and the
// unread input.
func NewResumeState(opening, initialized *jsonrpc.Request, unread []byte) (ResumeState, error) {
	state := ResumeState{Format: resumeStateFormat, Unread: unread}
	var err error
	if opening != nil {
		state.Opening, err = jsonrpc.EncodeMessage(opening)
	}
	if err == nil && initialized != nil {
		state.Initialized, err = jsonrpc.EncodeMessage(initialized)
	}
	if err != nil {
		return ResumeState{}, fmt.Errorf("encode the MCP handshake: %w", err)
	}
	return state, nil
}

// decodeResumeState reads an encoded state and checks it can be replayed.
func decodeResumeState(data []byte) (ResumeState, error) {
	var state ResumeState
	if err := json.Unmarshal(data, &state); err != nil {
		return ResumeState{}, fmt.Errorf("decode the saved MCP session: %w", err)
	}
	if state.Format != resumeStateFormat {
		return ResumeState{}, fmt.Errorf("saved MCP session has format %d, want %d", state.Format, resumeStateFormat)
	}
	if _, err := state.openingID(); err != nil {
		return ResumeState{}, err
	}
	return state, nil
}

// primedInput is the input the new image reads first: the handshake, one
// compacted message per line (so it holds no newline of its own), then the
// unread bytes as they arrived.
func (state ResumeState) primedInput() ([]byte, error) {
	var input bytes.Buffer
	for _, message := range []json.RawMessage{state.Opening, state.Initialized} {
		if len(message) == 0 {
			continue
		}
		if err := json.Compact(&input, message); err != nil {
			return nil, fmt.Errorf("compact the saved handshake: %w", err)
		}
		input.WriteByte('\n')
	}
	input.Write(state.Unread)
	return input.Bytes(), nil
}

// openingID is the ID of the replayed opening request, whose answer the new
// image keeps from the agent, which already has one; invalid when there is
// no opening request.
func (state ResumeState) openingID() (jsonrpc.ID, error) {
	if len(state.Opening) == 0 {
		return jsonrpc.ID{}, nil
	}
	message, err := jsonrpc.DecodeMessage(state.Opening)
	if err != nil {
		return jsonrpc.ID{}, fmt.Errorf("decode the saved handshake: %w", err)
	}
	request, ok := message.(*jsonrpc.Request)
	if !ok || (request.Method != initializeMethod && request.Method != discoverMethod) || !request.ID.IsValid() {
		return jsonrpc.ID{}, errNotAnOpeningRequest
	}
	return request.ID, nil
}

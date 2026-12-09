// SPDX-License-Identifier: MIT
// Version: 1.0.0

package bridgeupgrade

import (
	"encoding/json"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
)

// cancelledNotification is how an agent withdraws a request it no longer
// waits for; the server then may never answer it.
const cancelledNotification = "notifications/cancelled"

// pendingRequests are the agent's requests still waiting for an answer, by
// ID. A request leaves when it is answered or the agent cancels it, so a
// cancelled request cannot keep the bridge from ever being idle.
type pendingRequests map[jsonrpc.ID]struct{}

// observe adds a request that needs an answer, or removes one the agent
// cancelled.
func (pending pendingRequests) observe(request *jsonrpc.Request) {
	if request.ID.IsValid() {
		pending[request.ID] = struct{}{}
		return
	}
	if request.Method == cancelledNotification {
		delete(pending, cancelledRequestID(request.Params))
	}
}

// answered removes the request a response answers.
func (pending pendingRequests) answered(response *jsonrpc.Response) {
	delete(pending, response.ID)
}

// cancelledRequestID reads the requestId of a cancellation; an unreadable
// one gives the zero ID, which no pending request has.
func cancelledRequestID(params json.RawMessage) jsonrpc.ID {
	var cancellation struct {
		RequestID any `json:"requestId"`
	}
	if json.Unmarshal(params, &cancellation) != nil {
		return jsonrpc.ID{}
	}
	id, _ := jsonrpc.MakeID(cancellation.RequestID)
	return id
}

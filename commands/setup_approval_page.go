// SPDX-License-Identifier: MIT
// Version: 1.0.0

package commands

import (
	"context"
	"net/http"
	"time"
)

// httpApprovalPage (adapter) checks the approval page answers 200.
type httpApprovalPage struct{}

// Available fetches the page within five seconds.
func (httpApprovalPage) Available(ctx context.Context, url string) bool {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return false
	}
	response.Body.Close()
	return response.StatusCode == http.StatusOK
}

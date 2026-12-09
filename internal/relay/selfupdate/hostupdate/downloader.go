// SPDX-License-Identifier: MIT
// Version: 1.0.0

package hostupdate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ErrNotFound means the URL answered 404.
var ErrNotFound = errors.New("not found")

// maxDownloadBytes bounds any download; release archives are far smaller.
const maxDownloadBytes = 256 << 20

// Downloader (adapter) fetches HTTPS URLs.
type Downloader struct {
	Client *http.Client
}

// NewDownloader is a downloader with a five-minute limit per request.
func NewDownloader() Downloader { return Downloader{Client: &http.Client{Timeout: 5 * time.Minute}} }

// Fetch returns the body of an HTTPS URL that answered 200.
func (downloader Downloader) Fetch(ctx context.Context, url string) ([]byte, error) {
	if !strings.HasPrefix(url, "https://") {
		return nil, errors.New("refusing to download over plain HTTP: " + url)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "agent-relay-update")
	response, err := downloader.Client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	return readBody(response)
}

// readBody reads a successful, bounded body.
func readBody(response *http.Response) ([]byte, error) {
	if response.StatusCode == http.StatusNotFound {
		return nil, ErrNotFound
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %s", response.Request.URL.Host, response.Status)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, maxDownloadBytes+1))
	if len(body) > maxDownloadBytes {
		return nil, errors.New("download is larger than expected")
	}
	return body, err
}

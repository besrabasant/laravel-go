// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package hostupdate holds the adapters `agent-relay update` uses on a real
// machine: GitHub releases, HTTPS downloads, release archives and the
// installed files.
package hostupdate

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"app/internal/relay/selfupdate"
)

// GitHubReleases (adapter) reads releases from the GitHub REST API.
type GitHubReleases struct {
	Repository string
	Download   Downloader
}

// githubRelease is the part of the API response the updater needs.
type githubRelease struct {
	TagName string `json:"tag_name"`
	Assets  []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

// Latest is the newest published, non-draft, non-pre-release release.
func (releases GitHubReleases) Latest(ctx context.Context) (selfupdate.Release, error) {
	return releases.read(ctx, "https://api.github.com/repos/"+releases.Repository+"/releases/latest")
}

// Tagged is the release tagged v<version>.
func (releases GitHubReleases) Tagged(ctx context.Context, version selfupdate.Version) (selfupdate.Release, error) {
	return releases.read(ctx, "https://api.github.com/repos/"+releases.Repository+"/releases/tags/v"+version.String())
}

// read fetches and converts one release.
func (releases GitHubReleases) read(ctx context.Context, url string) (selfupdate.Release, error) {
	body, err := releases.Download.Fetch(ctx, url)
	if errors.Is(err, ErrNotFound) {
		return selfupdate.Release{}, errors.New("no such Agent Relay release is published at github.com/" + releases.Repository +
			" (pre-releases are installed only by name, for example --version 1.2.0-rc.1)")
	}
	if err != nil {
		return selfupdate.Release{}, fmt.Errorf("find the release: %w", err)
	}
	var published githubRelease
	if err := json.Unmarshal(body, &published); err != nil {
		return selfupdate.Release{}, fmt.Errorf("read the release: %w", err)
	}
	return published.release()
}

// release converts the API response.
func (published githubRelease) release() (selfupdate.Release, error) {
	version, err := selfupdate.ParseVersion(published.TagName)
	assets := make(map[string]string, len(published.Assets))
	for _, asset := range published.Assets {
		assets[asset.Name] = asset.URL
	}
	return selfupdate.Release{Version: version, Assets: assets}, err
}

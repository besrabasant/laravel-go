// SPDX-License-Identifier: MIT
// Version: 1.0.0

package selfupdate

import (
	"context"
	"errors"
)

// ErrNoBuildForPlatform means the release has no archive for this machine.
var ErrNoBuildForPlatform = errors.New("this release has no build for this operating system and CPU")

// Plan is what an update would do.
type Plan struct {
	Current  string
	Target   Release
	Archive  string
	UpToDate bool
}

// Updater finds, verifies and installs releases. Build it with [New].
type Updater struct {
	releases Releases
	download Downloader
	unpack   Unpacker
	install  Installer
	platform Platform
	current  string
}

// New is an updater for the running build (current is its version, or
// "dev" for a source build) on platform.
func New(releases Releases, download Downloader, unpack Unpacker, install Installer, platform Platform, current string) *Updater {
	return &Updater{releases: releases, download: download, unpack: unpack, install: install, platform: platform, current: current}
}

// Check plans an update to pinned, or to the latest release when nil.
func (updater *Updater) Check(ctx context.Context, pinned *Version) (Plan, error) {
	release, err := updater.find(ctx, pinned)
	if err != nil {
		return Plan{}, err
	}
	plan := Plan{Current: updater.current, Target: release, Archive: updater.platform.ArchiveName(release.Version)}
	if _, ok := release.Assets[plan.Archive]; !ok {
		return plan, ErrNoBuildForPlatform
	}
	plan.UpToDate = updater.has(release.Version, pinned != nil)
	return plan, nil
}

// has reports whether the running build needs no change: the pinned
// version is the running one, or nothing newer is published.
func (updater *Updater) has(target Version, pinned bool) bool {
	current, err := ParseVersion(updater.current)
	if err != nil {
		return false
	}
	if pinned {
		return current.String() == target.String()
	}
	return !target.Newer(current)
}

// find is the pinned or latest release.
func (updater *Updater) find(ctx context.Context, pinned *Version) (Release, error) {
	if pinned != nil {
		return updater.releases.Tagged(ctx, *pinned)
	}
	return updater.releases.Latest(ctx)
}

// Apply downloads, verifies and installs the planned archive, returning
// where the bridge was installed.
func (updater *Updater) Apply(ctx context.Context, plan Plan) (string, error) {
	archive, err := updater.verifiedArchive(ctx, plan)
	if err != nil {
		return "", err
	}
	payload, err := updater.unpack.Unpack(archive, plan.Archive)
	if err != nil {
		return "", err
	}
	return updater.install.Install(payload)
}

// verifiedArchive downloads the archive and checks it against SHA256SUMS.
func (updater *Updater) verifiedArchive(ctx context.Context, plan Plan) ([]byte, error) {
	sumsURL, ok := plan.Target.Assets[ChecksumsAsset]
	if !ok {
		return nil, errors.New("the release has no " + ChecksumsAsset + "; nothing was installed")
	}
	sums, err := updater.download.Fetch(ctx, sumsURL)
	if err != nil {
		return nil, err
	}
	archive, err := updater.download.Fetch(ctx, plan.Target.Assets[plan.Archive])
	if err != nil {
		return nil, err
	}
	return archive, verifyChecksum(sums, plan.Archive, archive)
}

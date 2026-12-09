// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package selfupdate is the core of `agent-relay update`: it finds the
// newest release, downloads this platform's archive, checks it against the
// release's SHA256SUMS and installs the bridge and MLS helper from it. The
// release host, the download, the archive format and the files on disk are
// adapters behind the ports below.
package selfupdate

import "context"

// Release is one published release and the download URL of each asset.
type Release struct {
	Version Version
	Assets  map[string]string
}

// Platform names the archive built for one operating system and CPU.
type Platform struct {
	OS, Arch string
}

// ArchiveName is the release asset for this platform and version.
func (platform Platform) ArchiveName(version Version) string {
	extension := ".tar.gz"
	if platform.OS == "windows" {
		extension = ".zip"
	}
	return "agent-relay_" + version.String() + "_" + platform.OS + "_" + platform.Arch + extension
}

// Releases (port) finds a release: the latest, or a given tag.
type Releases interface {
	Latest(ctx context.Context) (Release, error)
	Tagged(ctx context.Context, version Version) (Release, error)
}

// Downloader (port) fetches a URL's bytes.
type Downloader interface {
	Fetch(ctx context.Context, url string) ([]byte, error)
}

// Unpacker (port) reads the bridge and helper out of an archive.
type Unpacker interface {
	Unpack(archive []byte, archiveName string) (Payload, error)
}

// Payload is the two programs a release archive carries.
type Payload struct {
	Bridge, Helper []byte
}

// Installer (port) replaces the installed bridge and helper.
type Installer interface {
	Install(payload Payload) (string, error)
}

// SPDX-License-Identifier: MIT
// Version: 1.0.0

package hostupdate

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"testing"
)

// releaseFiles are the archive entries both tests pack.
var releaseFiles = map[string]string{"agent-relay_1.0.0/agent-relay": "bridge", "agent-relay_1.0.0/agent-relay-crypto": "helper", "agent-relay_1.0.0/README.md": "docs"}

// tarGzip packs files as a release .tar.gz.
func tarGzip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	compressed := gzip.NewWriter(&buffer)
	writer := tar.NewWriter(compressed)
	for name, content := range files {
		_ = writer.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(content)), Typeflag: tar.TypeReg})
		_, _ = writer.Write([]byte(content))
	}
	_ = writer.Close()
	_ = compressed.Close()
	return buffer.Bytes()
}

// zipped packs files as a Windows release .zip with .exe names.
func zipped(t *testing.T) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, name := range []string{"agent-relay.exe", "agent-relay-crypto.exe"} {
		file, _ := writer.Create("agent-relay_1.0.0/" + name)
		_, _ = file.Write([]byte(name))
	}
	_ = writer.Close()
	return buffer.Bytes()
}

// TestUnpackFindsBothProgramsInEitherFormat ignores other entries.
func TestUnpackFindsBothProgramsInEitherFormat(t *testing.T) {
	unix, err := ArchiveUnpacker{}.Unpack(tarGzip(t, releaseFiles), "agent-relay_1.0.0_linux_amd64.tar.gz")
	if err != nil || string(unix.Bridge) != "bridge" || string(unix.Helper) != "helper" {
		t.Fatalf("tar: %v %q %q", err, unix.Bridge, unix.Helper)
	}
	windows, err := ArchiveUnpacker{}.Unpack(zipped(t), "agent-relay_1.0.0_windows_amd64.zip")
	if err != nil || string(windows.Helper) != "agent-relay-crypto.exe" {
		t.Fatalf("zip: %v %q", err, windows.Helper)
	}
}

// TestUnpackRejectsAnArchiveWithoutTheHelper names what is missing.
func TestUnpackRejectsAnArchiveWithoutTheHelper(t *testing.T) {
	archive := tarGzip(t, map[string]string{"agent-relay": "bridge"})
	if _, err := (ArchiveUnpacker{}).Unpack(archive, "x.tar.gz"); err == nil {
		t.Fatal("accepted an archive without the helper")
	}
}

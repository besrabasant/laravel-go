// SPDX-License-Identifier: MIT
// Version: 1.0.0

package hostupdate

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"path"
	"strings"

	"app/internal/relay/selfupdate"
)

// maxProgramBytes bounds each program read from an archive.
const maxProgramBytes = 128 << 20

// ArchiveUnpacker (adapter) reads the two programs from a release archive:
// a .tar.gz on Unix, a .zip on Windows.
type ArchiveUnpacker struct{}

// Unpack picks the bridge and helper by file name.
func (ArchiveUnpacker) Unpack(archive []byte, archiveName string) (selfupdate.Payload, error) {
	files, err := readArchive(archive, strings.HasSuffix(archiveName, ".zip"))
	if err != nil {
		return selfupdate.Payload{}, err
	}
	payload := selfupdate.Payload{Bridge: files["agent-relay"], Helper: files["agent-relay-crypto"]}
	if payload.Bridge == nil || payload.Helper == nil {
		return selfupdate.Payload{}, errors.New("the release archive does not hold agent-relay and agent-relay-crypto")
	}
	return payload, nil
}

// readArchive returns the wanted files keyed by name without ".exe".
func readArchive(archive []byte, isZip bool) (map[string][]byte, error) {
	if isZip {
		return readZip(archive)
	}
	return readTarGzip(archive)
}

// readTarGzip reads a gzip-compressed tar archive.
func readTarGzip(archive []byte) (map[string][]byte, error) {
	compressed, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	reader, files := tar.NewReader(compressed), map[string][]byte{}
	for header, err := reader.Next(); err != io.EOF; header, err = reader.Next() {
		if err != nil {
			return nil, err
		}
		if err := keepWanted(files, header.Name, header.Typeflag == tar.TypeReg, reader); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// readZip reads a zip archive.
func readZip(archive []byte) (map[string][]byte, error) {
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for _, file := range reader.File {
		if err := keepZipEntry(files, file); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// keepZipEntry stores one zip entry if it is wanted.
func keepZipEntry(files map[string][]byte, file *zip.File) error {
	content, err := file.Open()
	if err != nil {
		return err
	}
	defer content.Close()
	return keepWanted(files, file.Name, file.Mode().IsRegular(), content)
}

// keepWanted stores a regular file named agent-relay or agent-relay-crypto.
func keepWanted(files map[string][]byte, name string, regular bool, content io.Reader) error {
	base := strings.TrimSuffix(path.Base(name), ".exe")
	if !regular || (base != "agent-relay" && base != "agent-relay-crypto") {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(content, maxProgramBytes+1))
	if len(data) > maxProgramBytes {
		return errors.New(name + " in the release archive is larger than expected")
	}
	files[base] = data
	return err
}

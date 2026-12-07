// SPDX-License-Identifier: MIT
// Version: 1.0.0

// Package main drives independent Rust and Go PQ MLS clients over JSON pipes.
package main

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"

	"github.com/tmc/mls"
)

// goCiphersuite selects the pure PQ group suite for this interoperability probe.
const goCiphersuite = mls.MLKEM1024AES256GCMSHA384MLDSA87

// probeRequest carries serialized MLS fixtures between the two test processes.
type probeRequest struct {
	// KeyPackageHex carries the serialized Go package or Rust reply ciphertext.
	KeyPackageHex string `json:"key_package_hex"`
	// ReplyHex carries the Go MLS application reply for the Rust peer.
	ReplyHex string `json:"reply_hex,omitempty"`
}

// probeResponse carries serialized MLS output and the final test plaintext.
type probeResponse struct {
	// WelcomeHex carries the Rust-generated group Welcome.
	WelcomeHex string `json:"welcome_hex"`
	// MessageHex carries the first Rust application message.
	MessageHex string `json:"message_hex"`
	// ReplyPlaintext carries only the response to this disposable probe.
	ReplyPlaintext *string `json:"reply_plaintext"`
}

// probeSession owns one Go client and the child Rust test process.
type probeSession struct {
	// client retains Go's private init and signing keys through the Welcome join.
	client *mls.Client
	// command owns the Rust process for the lifetime of this exchange.
	command *exec.Cmd
	// inputPipe closes the Rust process input during cleanup.
	inputPipe io.WriteCloser
	// input writes the two protocol request lines.
	input *bufio.Writer
	// output reads Rust's two response lines.
	output *bufio.Reader
}

// main reports a failing compatibility check to the caller.
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// run creates a Go peer and exchanges an encrypted message in both directions.
func run() error {
	session, err := startProbe()
	if err != nil {
		return err
	}
	defer session.stop()
	first, err := readResponse(session.output)
	if err != nil {
		return err
	}
	group, err := joinWelcome(session.client, first.WelcomeHex)
	if err != nil {
		return err
	}
	if err = receiveOpenMlsMessage(group, first.MessageHex); err != nil {
		return err
	}
	if err = sendGoReply(group, session.input); err != nil {
		return err
	}
	return verifyRustReply(session.output)
}

// startProbe prepares the Go peer and starts the test-only Rust process.
func startProbe() (*probeSession, error) {
	client, keyPackage, err := createGoClient()
	if err != nil {
		return nil, err
	}
	command, inputPipe, input, output, err := startRustPeer()
	if err != nil {
		return nil, err
	}
	session := &probeSession{client: client, command: command, inputPipe: inputPipe, input: input, output: output}
	if err = writeJSON(input, probeRequest{KeyPackageHex: hex.EncodeToString(keyPackage)}); err != nil {
		session.stop()
		return nil, err
	}
	return session, nil
}

// stop closes the Rust input and waits for the child process to exit.
func (session *probeSession) stop() {
	_ = session.input.Flush()
	_ = session.inputPipe.Close()
	_ = session.command.Wait()
}

// createGoClient builds a one-hour Go PQ client and serializes its signed package.
func createGoClient() (*mls.Client, []byte, error) {
	client, err := mls.NewClient(goCiphersuite, mls.Credential{Type: mls.CredentialTypeBasic, Identity: []byte("go-peer")}, time.Hour)
	if err != nil {
		return nil, nil, err
	}
	keyPackage, err := mls.Marshal(client.KeyPackage)
	return client, keyPackage, err
}

// startRustPeer launches the Rust candidate and returns its line-based pipes.
func startRustPeer() (*exec.Cmd, io.WriteCloser, *bufio.Writer, *bufio.Reader, error) {
	command := exec.Command("cargo", "run", "--quiet", "--locked", "--manifest-path", "../rust/Cargo.toml")
	command.Stderr = os.Stderr
	input, err := command.StdinPipe()
	if err != nil {
		return nil, nil, nil, nil, err
	}
	output, err := command.StdoutPipe()
	if err != nil {
		return nil, nil, nil, nil, err
	}
	if err = command.Start(); err != nil {
		return nil, nil, nil, nil, err
	}
	return command, input, bufio.NewWriter(input), bufio.NewReader(output), nil
}

// joinWelcome parses the Welcome and joins the OpenMLS-created group.
func joinWelcome(client *mls.Client, welcomeHex string) (*mls.Group, error) {
	data, err := hex.DecodeString(welcomeHex)
	if err != nil {
		return nil, err
	}
	var message mls.Message
	if err = mls.Unmarshal(data, &message); err != nil {
		return nil, err
	}
	return client.Join(message.Welcome, nil)
}

// receiveOpenMlsMessage decrypts and checks the first direction of the exchange.
func receiveOpenMlsMessage(group *mls.Group, messageHex string) error {
	data, err := hex.DecodeString(messageHex)
	if err != nil {
		return err
	}
	var message mls.Message
	if err = mls.Unmarshal(data, &message); err != nil {
		return err
	}
	_, content, err := group.Handle(&message)
	if err != nil {
		return err
	}
	if !bytes.Equal(content.Content.ApplicationData, []byte("openmls-to-go")) {
		return fmt.Errorf("unexpected OpenMLS plaintext: %q", content.Content.ApplicationData)
	}
	fmt.Println("Go joined OpenMLS Welcome and decrypted its message")
	return nil
}

// sendGoReply encrypts the response with the independently implemented Go client.
func sendGoReply(group *mls.Group, input *bufio.Writer) error {
	message, err := group.Protect(nil, []byte("go-to-openmls"))
	if err != nil {
		return err
	}
	data, err := mls.Marshal(message)
	if err != nil {
		return err
	}
	return writeJSON(input, probeRequest{ReplyHex: hex.EncodeToString(data)})
}

// verifyRustReply checks OpenMLS decrypted the Go application message.
func verifyRustReply(output *bufio.Reader) error {
	response, err := readResponse(output)
	if err != nil {
		return err
	}
	if response.ReplyPlaintext == nil || *response.ReplyPlaintext != "go-to-openmls" {
		return fmt.Errorf("OpenMLS reply plaintext mismatch: %v", response.ReplyPlaintext)
	}
	fmt.Println("OpenMLS decrypted Go reply")
	return nil
}

// writeJSON encodes and flushes a single request line for the Rust peer.
func writeJSON(output *bufio.Writer, value probeRequest) error {
	if err := json.NewEncoder(output).Encode(value); err != nil {
		return err
	}
	return output.Flush()
}

// readResponse decodes one complete Rust response line.
func readResponse(input *bufio.Reader) (probeResponse, error) {
	var response probeResponse
	err := json.NewDecoder(input).Decode(&response)
	return response, err
}

package enrollclient

import (
	"errors"
	"fmt"

	"github.com/zalando/go-keyring"
)

const credentialService = "com.agent-relay.access-token"

var ErrCredentialNotFound = errors.New("relay credential not found")

type CredentialStore interface {
	Set(account, token string) error
	Get(account string) (string, error)
	Delete(account string) error
}

type SystemCredentialStore struct{}

func (SystemCredentialStore) Set(account, token string) error {
	if err := keyring.Set(credentialService, account, token); err != nil {
		return fmt.Errorf("store relay credential in OS keyring: %w", err)
	}
	return nil
}

func (SystemCredentialStore) Get(account string) (string, error) {
	token, err := keyring.Get(credentialService, account)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrCredentialNotFound
	}
	if err != nil {
		return "", fmt.Errorf("read relay credential from OS keyring: %w", err)
	}
	return token, nil
}

func (SystemCredentialStore) Delete(account string) error {
	if err := keyring.Delete(credentialService, account); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return fmt.Errorf("delete relay credential from OS keyring: %w", err)
	}
	return nil
}

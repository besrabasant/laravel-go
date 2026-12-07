// SPDX-License-Identifier: MIT
// Version: 1.0.0

package enrollclient

// memoryCredentialStore isolates credential writes in client configuration tests.
type memoryCredentialStore map[string]string

// Set stores a test token under its opaque account identifier.
func (store memoryCredentialStore) Set(account, token string) error {
	store[account] = token
	return nil
}

// Get returns the test token or the package's missing-credential sentinel.
func (store memoryCredentialStore) Get(account string) (string, error) {
	token, ok := store[account]
	if !ok {
		return "", ErrCredentialNotFound
	}
	return token, nil
}

// Delete removes a test token as a credential-store rollback would.
func (store memoryCredentialStore) Delete(account string) error {
	delete(store, account)
	return nil
}

package token

import (
	"errors"

	"github.com/zalando/go-keyring"
)

const serviceName = "actual-tui"

// keyringStore is a keyring-backed token store using go-keyring.
// The service name is "actual-tui" and the serverURL is used as the account.
type keyringStore struct{}

func newKeyringStore() *keyringStore {
	return &keyringStore{}
}

func (k *keyringStore) Get(serverURL string) (string, error) {
	tok, err := keyring.Get(serviceName, serverURL)
	if err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return "", ErrNotFound
		}
		return "", err
	}
	return tok, nil
}

func (k *keyringStore) Set(serverURL, token string) error {
	return keyring.Set(serviceName, serverURL, token)
}

func (k *keyringStore) Delete(serverURL string) error {
	err := keyring.Delete(serviceName, serverURL)
	if err != nil {
		if errors.Is(err, keyring.ErrNotFound) {
			return nil
		}
		return err
	}
	return nil
}

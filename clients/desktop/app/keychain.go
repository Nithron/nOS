package app

import (
	"errors"

	"github.com/zalando/go-keyring"
)

// keychainService names the device's tokens in the OS keychain.
const keychainService = "nOS NithronSync"

// keychain keeps the device's tokens in the OS keychain (macOS Keychain,
// Windows Credential Manager, the Secret Service on Linux) instead of the
// configuration file (pre-v1 #78).
type keychain struct{ service string }

func (k keychain) Get(key string) (string, error) {
	v, err := keyring.Get(k.service, key)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	return v, err
}

func (k keychain) Set(key, value string) error { return keyring.Set(k.service, key, value) }

func (k keychain) Delete(key string) error {
	if err := keyring.Delete(k.service, key); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	return nil
}

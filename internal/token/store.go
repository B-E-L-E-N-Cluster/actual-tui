// Package token provides secure token storage keyed by server URL.
// Tokens are stored in the system keyring when available, with a file-backed
// fallback. The token value is never written to logs or stdout.
package token

import "errors"

// ErrNotFound is returned by Store.Get when no token is stored for the given server URL.
var ErrNotFound = errors.New("token not found")

// Store manages session tokens keyed by server URL.
type Store interface {
	// Get retrieves the token for the given server URL.
	// Returns ErrNotFound when nothing is stored for that server.
	Get(serverURL string) (string, error)

	// Set stores or replaces the token for the given server URL.
	Set(serverURL, token string) error

	// Delete removes the token for the given server URL.
	// A missing token is treated as a no-op (nil error).
	Delete(serverURL string) error
}

// Default returns the best available Store for this system.
// It prefers the keyring-backed store; falls back to file-backed on error.
func Default() Store {
	ks := newKeyringStore()
	// Probe by attempting a round-trip on a throwaway entry.
	const probeKey = "__actual-tui-probe__"
	const probeVal = "probe"
	if err := ks.Set(probeKey, probeVal); err != nil {
		return defaultFileStore()
	}
	if _, err := ks.Get(probeKey); err != nil {
		return defaultFileStore()
	}
	_ = ks.Delete(probeKey) // best-effort cleanup
	return ks
}

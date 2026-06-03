package token

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
)

// fileStore is a file-backed token store. One file per server URL,
// named by the hex-encoded SHA-256 of the server URL. Directory mode
// 0700; file mode 0600.
type fileStore struct {
	baseDir string
}

// newFileStore creates a fileStore rooted at baseDir. Exported for tests
// via the package-level alias below.
func newFileStore(baseDir string) *fileStore {
	return &fileStore{baseDir: baseDir}
}

// defaultFileStore returns a fileStore using the OS user config directory.
func defaultFileStore() Store {
	dir, err := os.UserConfigDir()
	if err != nil {
		// Fallback to home dir when UserConfigDir is unavailable.
		dir, _ = os.UserHomeDir()
	}
	return newFileStore(filepath.Join(dir, "actual-tui", "tokens"))
}

func (f *fileStore) tokenPath(serverURL string) string {
	sum := sha256.Sum256([]byte(serverURL))
	return filepath.Join(f.baseDir, hex.EncodeToString(sum[:]))
}

func (f *fileStore) Get(serverURL string) (string, error) {
	data, err := os.ReadFile(f.tokenPath(serverURL))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", ErrNotFound
		}
		return "", err
	}
	return string(data), nil
}

func (f *fileStore) Set(serverURL, token string) error {
	if err := os.MkdirAll(f.baseDir, 0700); err != nil {
		return err
	}
	return os.WriteFile(f.tokenPath(serverURL), []byte(token), 0600)
}

func (f *fileStore) Delete(serverURL string) error {
	err := os.Remove(f.tokenPath(serverURL))
	if err != nil && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

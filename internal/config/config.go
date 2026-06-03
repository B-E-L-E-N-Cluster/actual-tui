// Package config provides configuration loading from environment variables.
// The env var names deliberately match those of the official @actual-app/cli
// so the two tools interoperate.
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Config holds the runtime configuration for actual-tui.
type Config struct {
	ServerURL   string
	SyncID      string
	E2EPassword string // optional; only for end-to-end-encrypted budgets
}

// Load reads configuration from environment variables.
func Load() Config {
	return Config{
		ServerURL:   os.Getenv("ACTUAL_SERVER_URL"),
		SyncID:      os.Getenv("ACTUAL_SYNC_ID"),
		E2EPassword: os.Getenv("ACTUAL_E2E_PASSWORD"),
	}
}

// RequireServer returns an error if ServerURL is empty.
func (c Config) RequireServer() error {
	if c.ServerURL == "" {
		return errors.New("ACTUAL_SERVER_URL is required but not set")
	}
	return nil
}

// RequireBudget returns an error if ServerURL or SyncID is empty.
func (c Config) RequireBudget() error {
	if c.ServerURL == "" {
		return errors.New("ACTUAL_SERVER_URL is required but not set")
	}
	if c.SyncID == "" {
		return errors.New("ACTUAL_SYNC_ID is required but not set")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Context — persisted active server + budget
// ---------------------------------------------------------------------------

// Context holds the currently active server URL and sync ID. It is persisted
// to a JSON file so commands and the TUI can pick up the last-used session.
type Context struct {
	ServerURL string `json:"serverURL"`
	SyncID    string `json:"syncID"`
}

// contextPath returns the path to the context.json file. The base directory is
// ACTUAL_TUI_CONFIG_DIR if set; otherwise os.UserConfigDir().
func contextPath() (string, error) {
	base := os.Getenv("ACTUAL_TUI_CONFIG_DIR")
	if base == "" {
		var err error
		base, err = os.UserConfigDir()
		if err != nil {
			return "", err
		}
	}
	return filepath.Join(base, "actual-tui", "context.json"), nil
}

// SaveContext persists ctx to disk (mode 0600). The parent directory is
// created automatically (mode 0700).
func SaveContext(ctx Context) error {
	path, err := contextPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	data, err := json.Marshal(ctx)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

// LoadContext reads the persisted context. If the file does not exist, a
// zero-value Context is returned with a nil error.
func LoadContext() (Context, error) {
	path, err := contextPath()
	if err != nil {
		return Context{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Context{}, nil
		}
		return Context{}, err
	}
	var ctx Context
	if err := json.Unmarshal(data, &ctx); err != nil {
		return Context{}, err
	}
	return ctx, nil
}

package config_test

import (
	"testing"

	"github.com/B-E-L-E-N-Cluster/actual-tui/internal/config"
)

// ---------------------------------------------------------------------------
// SaveContext / LoadContext
// ---------------------------------------------------------------------------

func TestSaveAndLoadContext_RoundTrip(t *testing.T) {
	t.Setenv("ACTUAL_TUI_CONFIG_DIR", t.TempDir())

	ctx := config.Context{
		ServerURL: "http://localhost:5006",
		SyncID:    "budget-abc",
	}
	if err := config.SaveContext(ctx); err != nil {
		t.Fatalf("SaveContext() error: %v", err)
	}

	got, err := config.LoadContext()
	if err != nil {
		t.Fatalf("LoadContext() error: %v", err)
	}
	if got.ServerURL != ctx.ServerURL {
		t.Errorf("ServerURL = %q; want %q", got.ServerURL, ctx.ServerURL)
	}
	if got.SyncID != ctx.SyncID {
		t.Errorf("SyncID = %q; want %q", got.SyncID, ctx.SyncID)
	}
}

func TestLoadContext_MissingFile_ReturnsZeroValue(t *testing.T) {
	t.Setenv("ACTUAL_TUI_CONFIG_DIR", t.TempDir())

	got, err := config.LoadContext()
	if err != nil {
		t.Fatalf("LoadContext() on missing file should return nil error, got: %v", err)
	}
	if got.ServerURL != "" || got.SyncID != "" {
		t.Errorf("expected zero-value Context, got %+v", got)
	}
}

func TestLoad_ReadsEnvVars(t *testing.T) {
	t.Setenv("ACTUAL_SERVER_URL", "http://localhost:5006")
	t.Setenv("ACTUAL_SYNC_ID", "test-sync-id")
	t.Setenv("ACTUAL_E2E_PASSWORD", "secret")

	c := config.Load()

	if c.ServerURL != "http://localhost:5006" {
		t.Errorf("ServerURL = %q; want %q", c.ServerURL, "http://localhost:5006")
	}
	if c.SyncID != "test-sync-id" {
		t.Errorf("SyncID = %q; want %q", c.SyncID, "test-sync-id")
	}
	if c.E2EPassword != "secret" {
		t.Errorf("E2EPassword = %q; want %q", c.E2EPassword, "secret")
	}
}

func TestLoad_EmptyWhenEnvUnset(t *testing.T) {
	t.Setenv("ACTUAL_SERVER_URL", "")
	t.Setenv("ACTUAL_SYNC_ID", "")
	t.Setenv("ACTUAL_E2E_PASSWORD", "")

	c := config.Load()

	if c.ServerURL != "" {
		t.Errorf("ServerURL = %q; want empty", c.ServerURL)
	}
	if c.SyncID != "" {
		t.Errorf("SyncID = %q; want empty", c.SyncID)
	}
	if c.E2EPassword != "" {
		t.Errorf("E2EPassword = %q; want empty", c.E2EPassword)
	}
}

func TestRequireServer_NilWhenSet(t *testing.T) {
	c := config.Config{ServerURL: "http://localhost:5006"}
	if err := c.RequireServer(); err != nil {
		t.Errorf("RequireServer() = %v; want nil", err)
	}
}

func TestRequireServer_ErrorWhenEmpty(t *testing.T) {
	c := config.Config{}
	if err := c.RequireServer(); err == nil {
		t.Error("RequireServer() = nil; want non-nil error")
	}
}

func TestRequireBudget_NilWhenBothSet(t *testing.T) {
	c := config.Config{ServerURL: "http://localhost:5006", SyncID: "abc"}
	if err := c.RequireBudget(); err != nil {
		t.Errorf("RequireBudget() = %v; want nil", err)
	}
}

func TestRequireBudget_ErrorWhenServerEmpty(t *testing.T) {
	c := config.Config{SyncID: "abc"}
	if err := c.RequireBudget(); err == nil {
		t.Error("RequireBudget() = nil; want non-nil error for missing ServerURL")
	}
}

func TestRequireBudget_ErrorWhenSyncIDEmpty(t *testing.T) {
	c := config.Config{ServerURL: "http://localhost:5006"}
	if err := c.RequireBudget(); err == nil {
		t.Error("RequireBudget() = nil; want non-nil error for missing SyncID")
	}
}

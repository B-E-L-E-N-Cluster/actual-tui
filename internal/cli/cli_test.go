package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/B-E-L-E-N-Cluster/actual-tui/internal/config"
	"github.com/B-E-L-E-N-Cluster/actual-tui/internal/token"
)

// ---------------------------------------------------------------------------
// Fake token store
// ---------------------------------------------------------------------------

type fakeStore struct {
	m map[string]string
}

func newFakeStore() *fakeStore {
	return &fakeStore{m: make(map[string]string)}
}

func (f *fakeStore) Get(serverURL string) (string, error) {
	v, ok := f.m[serverURL]
	if !ok {
		return "", token.ErrNotFound
	}
	return v, nil
}

func (f *fakeStore) Set(serverURL, tok string) error {
	f.m[serverURL] = tok
	return nil
}

func (f *fakeStore) Delete(serverURL string) error {
	delete(f.m, serverURL)
	return nil
}

// ---------------------------------------------------------------------------
// Helpers to build a test deps
// ---------------------------------------------------------------------------

func testDeps(store *fakeStore, out *bytes.Buffer) deps {
	return deps{
		loginMethods: func(ctx context.Context, server string) ([]string, error) {
			return []string{"openid", "password"}, nil
		},
		loginOpenID: func(ctx context.Context, server string) (string, error) {
			return "tok-openid", nil
		},
		loginPassword: func(ctx context.Context, server, password string) (string, error) {
			return "tok-password", nil
		},
		promptPassword: func() (string, error) {
			return "prompted-pw", nil
		},
		store: store,
		out:   out,
	}
}

// ---------------------------------------------------------------------------
// Test: login auto-detect → openid
// ---------------------------------------------------------------------------

func TestLogin_AutoDetect_OpenID(t *testing.T) {
	t.Setenv("ACTUAL_TUI_CONFIG_DIR", t.TempDir())
	t.Setenv("ACTUAL_PASSWORD", "")

	store := newFakeStore()
	out := &bytes.Buffer{}
	d := testDeps(store, out)
	// loginMethods returns ["openid","password"] — prefer openid.

	cmd := newRootCmd(d)
	cmd.SetArgs([]string{"login", "--server", "http://actual.test", "--budget", "bgt-1"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute() error: %v", err)
	}

	tok, err := store.Get("http://actual.test")
	if err != nil {
		t.Fatalf("store.Get: %v", err)
	}
	if tok != "tok-openid" {
		t.Errorf("expected tok-openid, got %q", tok)
	}
	if !contains(out.String(), "http://actual.test") {
		t.Errorf("output missing server URL; got: %q", out.String())
	}
	if !contains(out.String(), "openid") {
		t.Errorf("output missing method 'openid'; got: %q", out.String())
	}

	// Verify context was saved with correct server + budget.
	ctx, err := config.LoadContext()
	if err != nil {
		t.Fatalf("LoadContext() error: %v", err)
	}
	if ctx.ServerURL != "http://actual.test" {
		t.Errorf("saved context ServerURL = %q; want %q", ctx.ServerURL, "http://actual.test")
	}
	if ctx.SyncID != "bgt-1" {
		t.Errorf("saved context SyncID = %q; want %q", ctx.SyncID, "bgt-1")
	}
}

// ---------------------------------------------------------------------------
// Test: login --password uses promptPassword
// ---------------------------------------------------------------------------

func TestLogin_PasswordFlag_UsesPrompt(t *testing.T) {
	t.Setenv("ACTUAL_TUI_CONFIG_DIR", t.TempDir())
	t.Setenv("ACTUAL_PASSWORD", "") // ensure env var doesn't interfere

	store := newFakeStore()
	out := &bytes.Buffer{}
	d := testDeps(store, out)

	var capturedPW string
	d.loginPassword = func(ctx context.Context, server, password string) (string, error) {
		capturedPW = password
		return "tok-pw", nil
	}

	cmd := newRootCmd(d)
	cmd.SetArgs([]string{"login", "--server", "http://actual.test", "--password"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute() error: %v", err)
	}

	tok, err := store.Get("http://actual.test")
	if err != nil {
		t.Fatalf("store.Get: %v", err)
	}
	if tok != "tok-pw" {
		t.Errorf("expected tok-pw, got %q", tok)
	}
	if capturedPW != "prompted-pw" {
		t.Errorf("expected prompted-pw from promptPassword, got %q", capturedPW)
	}
}

// ---------------------------------------------------------------------------
// Test: login with no server → error
// ---------------------------------------------------------------------------

func TestLogin_NoServer_ReturnsError(t *testing.T) {
	t.Setenv("ACTUAL_TUI_CONFIG_DIR", t.TempDir())
	t.Setenv("ACTUAL_SERVER_URL", "")

	store := newFakeStore()
	out := &bytes.Buffer{}
	d := testDeps(store, out)

	cmd := newRootCmd(d)
	errBuf := &bytes.Buffer{}
	cmd.SetErr(errBuf)
	cmd.SetArgs([]string{"login"}) // no --server, env empty
	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error when no server specified")
	}
	if !contains(err.Error(), "server required") {
		t.Errorf("expected 'server required' in error, got: %v", err)
	}
}

// ---------------------------------------------------------------------------
// Test: whoami after login
// ---------------------------------------------------------------------------

func TestWhoami_AfterLogin(t *testing.T) {
	t.Setenv("ACTUAL_TUI_CONFIG_DIR", t.TempDir())
	t.Setenv("ACTUAL_PASSWORD", "")

	store := newFakeStore()
	out := &bytes.Buffer{}
	d := testDeps(store, out)

	// Login first.
	cmd := newRootCmd(d)
	cmd.SetArgs([]string{"login", "--server", "http://actual.test", "--budget", "bgt-99"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("login Execute() error: %v", err)
	}

	// Now whoami.
	out.Reset()
	cmd2 := newRootCmd(d)
	cmd2.SetArgs([]string{"whoami"})
	if err := cmd2.Execute(); err != nil {
		t.Fatalf("whoami Execute() error: %v", err)
	}

	output := out.String()
	if !contains(output, "http://actual.test") {
		t.Errorf("whoami output missing server; got: %q", output)
	}
	if !contains(output, "true") {
		t.Errorf("whoami output should show loggedIn=true; got: %q", output)
	}
}

func TestWhoami_JSON_AfterLogin(t *testing.T) {
	t.Setenv("ACTUAL_TUI_CONFIG_DIR", t.TempDir())
	t.Setenv("ACTUAL_PASSWORD", "")

	store := newFakeStore()
	out := &bytes.Buffer{}
	d := testDeps(store, out)

	// Login first.
	cmd := newRootCmd(d)
	cmd.SetArgs([]string{"login", "--server", "http://actual.test", "--budget", "bgt-42"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("login Execute() error: %v", err)
	}

	out.Reset()
	cmd2 := newRootCmd(d)
	cmd2.SetArgs([]string{"whoami", "--json"})
	if err := cmd2.Execute(); err != nil {
		t.Fatalf("whoami --json Execute() error: %v", err)
	}

	var result map[string]interface{}
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatalf("failed to parse JSON output: %v\nraw: %q", err, out.String())
	}
	if result["server"] != "http://actual.test" {
		t.Errorf("JSON server = %q; want %q", result["server"], "http://actual.test")
	}
	if result["loggedIn"] != true {
		t.Errorf("JSON loggedIn = %v; want true", result["loggedIn"])
	}
	// Token must NOT appear.
	if _, ok := result["token"]; ok {
		t.Error("JSON output must not contain token field")
	}
}

// ---------------------------------------------------------------------------
// Test: logout deletes token
// ---------------------------------------------------------------------------

func TestLogout_DeletesToken(t *testing.T) {
	t.Setenv("ACTUAL_TUI_CONFIG_DIR", t.TempDir())
	t.Setenv("ACTUAL_PASSWORD", "")

	store := newFakeStore()
	out := &bytes.Buffer{}
	d := testDeps(store, out)

	// Login first.
	cmd := newRootCmd(d)
	cmd.SetArgs([]string{"login", "--server", "http://actual.test"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("login Execute() error: %v", err)
	}

	// Verify token is stored.
	if _, err := store.Get("http://actual.test"); err != nil {
		t.Fatalf("expected token after login, got error: %v", err)
	}

	// Logout.
	out.Reset()
	cmd2 := newRootCmd(d)
	cmd2.SetArgs([]string{"logout", "--server", "http://actual.test"})
	if err := cmd2.Execute(); err != nil {
		t.Fatalf("logout Execute() error: %v", err)
	}

	// Token should be gone.
	_, err := store.Get("http://actual.test")
	if !errors.Is(err, token.ErrNotFound) {
		t.Errorf("expected ErrNotFound after logout, got: %v", err)
	}
	if !contains(out.String(), "http://actual.test") {
		t.Errorf("logout output missing server; got: %q", out.String())
	}
}

// ---------------------------------------------------------------------------
// Test: bare command (TUI) without login prints a hint
// ---------------------------------------------------------------------------

func TestRoot_NoContext_PrintsLoginHint(t *testing.T) {
	t.Setenv("ACTUAL_TUI_CONFIG_DIR", t.TempDir()) // empty config dir → no context

	store := newFakeStore()
	out := &bytes.Buffer{}
	d := testDeps(store, out)

	cmd := newRootCmd(d)
	cmd.SetArgs([]string{}) // bare invocation → root RunE → runTUI
	if err := cmd.Execute(); err != nil {
		t.Fatalf("bare Execute() error: %v", err)
	}
	if !contains(out.String(), "run 'actual-tui login' first") {
		t.Errorf("expected login hint, got: %q", out.String())
	}
}

func TestRoot_ContextButNoToken_PrintsLoginHint(t *testing.T) {
	t.Setenv("ACTUAL_TUI_CONFIG_DIR", t.TempDir())

	// Save a context (server set) but store no token.
	if err := config.SaveContext(config.Context{ServerURL: "http://actual.test", SyncID: "b1"}); err != nil {
		t.Fatalf("SaveContext: %v", err)
	}

	store := newFakeStore() // empty: store.Get returns ErrNotFound
	out := &bytes.Buffer{}
	d := testDeps(store, out)

	cmd := newRootCmd(d)
	cmd.SetArgs([]string{})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("bare Execute() error: %v", err)
	}
	if !contains(out.String(), "run 'actual-tui login' first") {
		t.Errorf("expected login hint when token missing, got: %q", out.String())
	}
}

// contains is a thin wrapper around strings.Contains for readability.
func contains(s, sub string) bool {
	return strings.Contains(s, sub)
}

func TestPrepareExec_BuildsBinArgvEnv(t *testing.T) {
	t.Setenv("ACTUAL_TUI_CONFIG_DIR", t.TempDir())
	t.Setenv("ACTUAL_CLI_PATH", "/bin/echo") // a real, resolvable path
	if err := config.SaveContext(config.Context{ServerURL: "http://actual.test", SyncID: "sync-9"}); err != nil {
		t.Fatalf("SaveContext: %v", err)
	}
	store := newFakeStore()
	_ = store.Set("http://actual.test", "tok-secret")
	d := testDeps(store, &bytes.Buffer{})

	bin, argv, env, err := prepareExec(d, []string{"accounts", "list"})
	if err != nil {
		t.Fatalf("prepareExec: %v", err)
	}
	if bin != "/bin/echo" {
		t.Errorf("bin = %q, want /bin/echo", bin)
	}
	if len(argv) != 3 || argv[0] != "echo" || argv[1] != "accounts" || argv[2] != "list" {
		t.Errorf("argv = %v", argv)
	}
	want := map[string]bool{
		"ACTUAL_SERVER_URL=http://actual.test": false,
		"ACTUAL_SYNC_ID=sync-9":                false,
		"ACTUAL_SESSION_TOKEN=tok-secret":      false,
	}
	for _, e := range env {
		if _, ok := want[e]; ok {
			want[e] = true
		}
	}
	for k, seen := range want {
		if !seen {
			t.Errorf("env missing %q", k)
		}
	}
}

func TestPrepareExec_NotLoggedIn(t *testing.T) {
	t.Setenv("ACTUAL_TUI_CONFIG_DIR", t.TempDir()) // no context saved
	t.Setenv("ACTUAL_CLI_PATH", "/bin/echo")
	d := testDeps(newFakeStore(), &bytes.Buffer{})
	if _, _, _, err := prepareExec(d, []string{"accounts", "list"}); err == nil {
		t.Fatal("expected error when not logged in")
	}
}

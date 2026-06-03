// Package auth provides authentication helpers for Actual Budget servers.
// It supports two login methods: password and OpenID (browser loopback flow).
// Tokens are returned as opaque strings and are never logged or printed.
package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"strings"
)

// openBrowser is a package-level variable so tests can stub it.
// The default implementation opens the URL in the OS default browser.
var openBrowser = func(url string) error {
	var name string
	var args []string
	switch runtime.GOOS {
	case "darwin":
		name, args = "open", []string{url}
	case "windows":
		name, args = "rundll32", []string{"url.dll,FileProtocolHandler", url}
	default:
		name, args = "xdg-open", []string{url}
	}
	return exec.Command(name, args...).Start()
}

// baseURL trims any trailing slash from the server URL.
func baseURL(serverURL string) string {
	return strings.TrimRight(serverURL, "/")
}

// ---------------------------------------------------------------------------
// LoginMethods
// ---------------------------------------------------------------------------

// LoginMethods fetches the login methods the given Actual Budget server has
// ENABLED. The real server response (verified) is:
//
//	{"status":"ok","methods":[{"method":"openid","active":1,"displayName":"OpenID"},
//	                          {"method":"password","active":0,"displayName":"Password"}]}
//
// `methods` is top-level (not nested under `data`), and `active` (1/0 or true/false)
// marks which methods are actually usable. LoginMethods returns the names of the
// ACTIVE methods (e.g. ["openid"]). If the server lists methods without any active
// flag (older shapes / string lists), all listed methods are returned.
func LoginMethods(ctx context.Context, serverURL string) ([]string, error) {
	base := baseURL(serverURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/account/login-methods", nil)
	if err != nil {
		return nil, fmt.Errorf("auth: build request: %w", err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("auth: GET /account/login-methods: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("auth: read body: %w", err)
	}

	methods, err := parseLoginMethods(raw)
	if err != nil {
		return nil, fmt.Errorf("auth: login-methods (HTTP %d): %w", resp.StatusCode, err)
	}
	return methods, nil
}

// parseLoginMethods extracts active login method names from a /account/login-methods
// body. It accepts `methods` at the top level (real shape) or nested under `data`
// (older guessed shape), each being either []string or []object{method|name, active}.
func parseLoginMethods(raw []byte) ([]string, error) {
	var env struct {
		Status  string          `json:"status"`
		Reason  string          `json:"reason"`
		Methods json.RawMessage `json:"methods"`
		Data    struct {
			Methods json.RawMessage `json:"methods"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}

	methodsRaw := env.Methods
	if len(methodsRaw) == 0 {
		methodsRaw = env.Data.Methods
	}
	if len(methodsRaw) == 0 {
		return nil, fmt.Errorf("no methods in response (status=%s)", env.Status)
	}

	// Plain string list: no active info available, return all.
	var strs []string
	if err := json.Unmarshal(methodsRaw, &strs); err == nil {
		return strs, nil
	}

	// Object list with optional method/name + active flag.
	var objs []struct {
		Method string          `json:"method"`
		Name   string          `json:"name"`
		Active json.RawMessage `json:"active"`
	}
	if err := json.Unmarshal(methodsRaw, &objs); err != nil {
		return nil, fmt.Errorf("methods is neither []string nor []object: %w", err)
	}

	var active, all []string
	for _, o := range objs {
		name := o.Method
		if name == "" {
			name = o.Name
		}
		if name == "" {
			continue
		}
		all = append(all, name)
		if isActiveFlag(o.Active) {
			active = append(active, name)
		}
	}
	if len(active) > 0 {
		return active, nil
	}
	// No method carried an active flag — fall back to everything listed.
	return all, nil
}

// isActiveFlag interprets the JSON `active` value (1/0 or true/false) as a bool.
func isActiveFlag(raw json.RawMessage) bool {
	switch strings.TrimSpace(string(raw)) {
	case "1", "true":
		return true
	default:
		return false
	}
}

// ---------------------------------------------------------------------------
// LoginPassword
// ---------------------------------------------------------------------------

// LoginPassword authenticates against the Actual server using a password and
// returns the session token. It returns a descriptive error on failure.
func LoginPassword(ctx context.Context, serverURL, password string) (string, error) {
	base := baseURL(serverURL)

	payload, err := json.Marshal(map[string]string{
		"loginMethod": "password",
		"password":    password,
	})
	if err != nil {
		return "", fmt.Errorf("auth: marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/account/login", bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("auth: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("auth: POST /account/login: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("auth: read body: %w", err)
	}

	var parsed struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
		Data   struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", fmt.Errorf("auth: parse login response (HTTP %d): %w", resp.StatusCode, err)
	}
	if parsed.Status != "ok" {
		if parsed.Reason != "" {
			return "", fmt.Errorf("auth: login failed (HTTP %d): %s", resp.StatusCode, parsed.Reason)
		}
		return "", fmt.Errorf("auth: login failed (HTTP %d, status=%q)", resp.StatusCode, parsed.Status)
	}
	if parsed.Data.Token == "" {
		return "", fmt.Errorf("auth: login succeeded but no token in response")
	}
	return parsed.Data.Token, nil
}

// ---------------------------------------------------------------------------
// LoginOpenID
// ---------------------------------------------------------------------------

// newCaptureHandler returns an http.Handler that reads ?token= from the query
// string and sends it to tokenCh (non-blocking).
func newCaptureHandler(tokenCh chan<- string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := r.URL.Query().Get("token")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if tok == "" {
			w.WriteHeader(http.StatusBadRequest)
			io.WriteString(w, "<h2>No token in callback</h2><pre>"+r.URL.String()+"</pre>") //nolint:errcheck
			return
		}
		io.WriteString(w, "<h2>Login complete ✓</h2><p>You can close this tab and return to the terminal.</p>") //nolint:errcheck
		select {
		case tokenCh <- tok:
		default:
		}
	})
}

// LoginOpenID performs the browser loopback OpenID flow:
//  1. Starts an ephemeral loopback HTTP listener.
//  2. POSTs to /account/login with loginMethod=openid and the loopback returnUrl.
//  3. Opens the returned IdP auth URL in the browser.
//  4. Waits for the /openid-cb callback to deliver a token.
//
// The ctx controls the overall deadline; if cancelled or timed out before the
// token arrives, an error is returned.
func LoginOpenID(ctx context.Context, serverURL string) (string, error) {
	base := baseURL(serverURL)

	// 1. Ephemeral loopback listener.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("auth: open loopback listener: %w", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	returnURL := fmt.Sprintf("http://localhost:%d", port)

	tokenCh := make(chan string, 1)
	mux := http.NewServeMux()
	mux.Handle("/openid-cb", newCaptureHandler(tokenCh))
	mux.Handle("/", newCaptureHandler(tokenCh)) // defensive fallback
	loopbackSrv := &http.Server{Handler: mux}
	go func() { _ = loopbackSrv.Serve(ln) }()
	defer loopbackSrv.Close()

	// 2. Start the OpenID login and obtain the IdP auth URL.
	authURL, err := openIDLoginStart(ctx, base, returnURL)
	if err != nil {
		return "", err
	}

	// 3. Open the auth URL in the browser.
	if err := openBrowser(authURL); err != nil {
		// Non-fatal: the user can copy-paste the URL manually.
		_ = err
	}

	// 4. Wait for the token (respects ctx deadline/cancellation).
	select {
	case token := <-tokenCh:
		return token, nil
	case <-ctx.Done():
		return "", fmt.Errorf("auth: OpenID login: %w", ctx.Err())
	}
}

// openIDLoginStart POSTs the OpenID login-start request and returns the IdP auth URL.
func openIDLoginStart(ctx context.Context, base, returnURL string) (string, error) {
	payload, err := json.Marshal(map[string]string{
		"loginMethod": "openid",
		"returnUrl":   returnURL,
	})
	if err != nil {
		return "", fmt.Errorf("auth: marshal openid request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/account/login", bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("auth: build openid request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("auth: POST /account/login (openid): %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("auth: read body: %w", err)
	}

	var parsed struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
		Data   struct {
			ReturnURL string `json:"returnUrl"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", fmt.Errorf("auth: parse openid login response (HTTP %d): %w", resp.StatusCode, err)
	}
	if parsed.Status != "ok" || parsed.Data.ReturnURL == "" {
		if parsed.Reason != "" {
			return "", fmt.Errorf("auth: openid login start failed (HTTP %d): %s", resp.StatusCode, parsed.Reason)
		}
		return "", fmt.Errorf("auth: openid login start failed (HTTP %d, status=%q)", resp.StatusCode, parsed.Status)
	}
	return parsed.Data.ReturnURL, nil
}

package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// LoginMethods
// ---------------------------------------------------------------------------

func TestLoginMethods_ReturnsSlice(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if r.URL.Path != "/account/login-methods" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintln(w, `{"status":"ok","data":{"methods":["openid","password"]}}`)
	}))
	defer srv.Close()

	methods, err := LoginMethods(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(methods) != 2 {
		t.Fatalf("expected 2 methods, got %d: %v", len(methods), methods)
	}
	if methods[0] != "openid" || methods[1] != "password" {
		t.Errorf("unexpected methods: %v", methods)
	}
}

// Test that a trailing slash is stripped from the server URL.
func TestLoginMethods_TrimsTrailingSlash(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, `{"status":"ok","data":{"methods":["password"]}}`)
	}))
	defer srv.Close()

	methods, err := LoginMethods(context.Background(), srv.URL+"/")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(methods) != 1 || methods[0] != "password" {
		t.Errorf("unexpected methods: %v", methods)
	}
}

// Test that a methods array of objects is handled defensively.
func TestLoginMethods_ObjectShape(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, `{"status":"ok","data":{"methods":[{"method":"openid"},{"method":"password"}]}}`)
	}))
	defer srv.Close()

	methods, err := LoginMethods(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(methods) != 2 {
		t.Fatalf("expected 2 methods, got %d: %v", len(methods), methods)
	}
	if methods[0] != "openid" || methods[1] != "password" {
		t.Errorf("unexpected methods: %v", methods)
	}
}

// Real server shape (verified live): methods are top-level (not under data) and
// carry an `active` flag. Only active methods must be returned.
func TestLoginMethods_RealShape_ActiveOnly(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, `{"status":"ok","methods":[{"method":"password","active":0,"displayName":"Password"},{"method":"openid","active":1,"displayName":"OpenID"}]}`)
	}))
	defer srv.Close()

	methods, err := LoginMethods(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(methods) != 1 || methods[0] != "openid" {
		t.Fatalf("expected [openid] (only active), got %v", methods)
	}
}

func TestLoginMethods_ContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // pre-cancel

	_, err := LoginMethods(ctx, "http://127.0.0.1:9") // port 9 is discard; never reached
	if err == nil {
		t.Fatal("expected error from cancelled context")
	}
}

// ---------------------------------------------------------------------------
// LoginPassword
// ---------------------------------------------------------------------------

func TestLoginPassword_ReturnsToken(t *testing.T) {
	var gotBody map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/account/login" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("could not decode body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintln(w, `{"status":"ok","data":{"token":"tok123"}}`)
	}))
	defer srv.Close()

	token, err := LoginPassword(context.Background(), srv.URL, "s3cr3t")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if token != "tok123" {
		t.Errorf("expected tok123, got %q", token)
	}
	if gotBody["loginMethod"] != "password" {
		t.Errorf("expected loginMethod=password, got %q", gotBody["loginMethod"])
	}
	if gotBody["password"] != "s3cr3t" {
		t.Errorf("expected password=s3cr3t in body")
	}
}

func TestLoginPassword_NonOkStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprintln(w, `{"status":"error","reason":"invalid password"}`)
	}))
	defer srv.Close()

	_, err := LoginPassword(context.Background(), srv.URL, "wrong")
	if err == nil {
		t.Fatal("expected error for non-ok response")
	}
	if !strings.Contains(err.Error(), "invalid password") {
		t.Errorf("expected reason in error, got: %v", err)
	}
}

func TestLoginPassword_StatusOkButErrorField(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, `{"status":"error","reason":"bad credentials"}`)
	}))
	defer srv.Close()

	_, err := LoginPassword(context.Background(), srv.URL, "wrong")
	if err == nil {
		t.Fatal("expected error for status!=ok")
	}
	if !strings.Contains(err.Error(), "bad credentials") {
		t.Errorf("expected reason in error, got: %v", err)
	}
}

func TestLoginPassword_TrimsTrailingSlash(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, `{"status":"ok","data":{"token":"tok-trimmed"}}`)
	}))
	defer srv.Close()

	token, err := LoginPassword(context.Background(), srv.URL+"/", "pw")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if token != "tok-trimmed" {
		t.Errorf("expected tok-trimmed, got %q", token)
	}
}

func TestLoginPassword_ContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := LoginPassword(ctx, "http://127.0.0.1:9", "pw")
	if err == nil {
		t.Fatal("expected error from cancelled context")
	}
}

// ---------------------------------------------------------------------------
// newCaptureHandler unit tests
// ---------------------------------------------------------------------------

func TestCaptureHandler_CapturesToken(t *testing.T) {
	tokenCh := make(chan string, 1)
	h := newCaptureHandler(tokenCh)

	req := httptest.NewRequest(http.MethodGet, "/openid-cb?token=tok456", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}
	select {
	case tok := <-tokenCh:
		if tok != "tok456" {
			t.Errorf("expected tok456, got %q", tok)
		}
	default:
		t.Fatal("token not sent to channel")
	}
}

func TestCaptureHandler_MissingToken(t *testing.T) {
	tokenCh := make(chan string, 1)
	h := newCaptureHandler(tokenCh)

	req := httptest.NewRequest(http.MethodGet, "/openid-cb", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", w.Code)
	}
	select {
	case tok := <-tokenCh:
		t.Errorf("unexpected token in channel: %q", tok)
	default:
		// expected: nothing sent
	}
}

// ---------------------------------------------------------------------------
// LoginOpenID — full flow (stubbed browser)
// ---------------------------------------------------------------------------

func TestLoginOpenID_FullFlow(t *testing.T) {
	// loginStart httptest server: reads returnUrl from request body and echoes it
	// back as data.returnUrl (simulating the "IdP auth URL" the Actual server returns).
	loginSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/account/login" {
			t.Errorf("unexpected path: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		var body struct {
			LoginMethod string `json:"loginMethod"`
			ReturnURL   string `json:"returnUrl"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		if body.LoginMethod != "openid" {
			t.Errorf("expected loginMethod=openid, got %q", body.LoginMethod)
		}
		// Echo returnUrl back as the IdP auth URL — the stub will hit it directly.
		resp := fmt.Sprintf(`{"status":"ok","data":{"returnUrl":%q}}`, body.ReturnURL)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, resp)
	}))
	defer loginSrv.Close()

	// Stub openBrowser: receives the "auth URL" (==loopback returnUrl echoed above),
	// then performs a GET to simulate the browser completing OAuth and the server
	// redirecting to /openid-cb?token=tok456.
	old := openBrowser
	openBrowser = func(url string) error {
		cbURL := url + "/openid-cb?token=tok456"
		resp, err := http.Get(cbURL) //nolint:noctx
		if err != nil {
			t.Errorf("stub GET %s: %v", cbURL, err)
			return err
		}
		resp.Body.Close()
		return nil
	}
	defer func() { openBrowser = old }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	token, err := LoginOpenID(ctx, loginSrv.URL)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if token != "tok456" {
		t.Errorf("expected tok456, got %q", token)
	}
}

// ---------------------------------------------------------------------------
// LoginOpenID — context cancellation / timeout
// ---------------------------------------------------------------------------

func TestLoginOpenID_Timeout(t *testing.T) {
	// A login-start server that echoes the returnUrl but never delivers a callback.
	loginSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ReturnURL string `json:"returnUrl"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		resp := fmt.Sprintf(`{"status":"ok","data":{"returnUrl":%q}}`, body.ReturnURL)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, resp)
	}))
	defer loginSrv.Close()

	// Stub: open browser does nothing — no callback ever arrives.
	old := openBrowser
	openBrowser = func(url string) error { return nil }
	defer func() { openBrowser = old }()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	token, err := LoginOpenID(ctx, loginSrv.URL)
	if err == nil {
		t.Fatalf("expected timeout error, got token %q", token)
	}
	if token != "" {
		t.Errorf("expected empty token on timeout, got %q", token)
	}
}

func TestLoginOpenID_ContextAlreadyCancelled(t *testing.T) {
	old := openBrowser
	openBrowser = func(url string) error { return nil }
	defer func() { openBrowser = old }()

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // pre-cancel

	_, err := LoginOpenID(ctx, "http://127.0.0.1:9")
	if err == nil {
		t.Fatal("expected error from already-cancelled context")
	}
}

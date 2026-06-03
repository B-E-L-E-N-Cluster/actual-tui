package token

import (
	"errors"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestKeyringStore_SetGet_RoundTrip(t *testing.T) {
	keyring.MockInit()

	s := newKeyringStore()
	const (
		serverURL = "http://localhost:5006"
		tok       = "keyring-token"
	)

	if err := s.Set(serverURL, tok); err != nil {
		t.Fatalf("Set: %v", err)
	}

	got, err := s.Get(serverURL)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != tok {
		t.Errorf("Get = %q; want %q", got, tok)
	}
}

func TestKeyringStore_Get_UnknownServer_ReturnsErrNotFound(t *testing.T) {
	keyring.MockInit()

	s := newKeyringStore()

	_, err := s.Get("http://unknown.example")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("Get unknown = %v; want ErrNotFound", err)
	}
}

func TestKeyringStore_Delete_RemovesToken(t *testing.T) {
	keyring.MockInit()

	s := newKeyringStore()
	const serverURL = "http://localhost:5006"

	if err := s.Set(serverURL, "tok"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := s.Delete(serverURL); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	_, err := s.Get(serverURL)
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("Get after Delete = %v; want ErrNotFound", err)
	}
}

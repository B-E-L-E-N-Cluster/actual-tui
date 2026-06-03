package token

import (
	"errors"
	"os"
	"testing"
)

func TestFileStore_SetGet_RoundTrip(t *testing.T) {
	s := newFileStore(t.TempDir())
	const (
		serverURL = "http://localhost:5006"
		tok       = "my-secret-token"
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

func TestFileStore_Get_UnknownServer_ReturnsErrNotFound(t *testing.T) {
	s := newFileStore(t.TempDir())

	_, err := s.Get("http://unknown.example")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("Get unknown = %v; want ErrNotFound", err)
	}
}

func TestFileStore_TokenFile_IsMode0600(t *testing.T) {
	dir := t.TempDir()
	s := newFileStore(dir)
	const serverURL = "http://localhost:5006"

	if err := s.Set(serverURL, "tok"); err != nil {
		t.Fatalf("Set: %v", err)
	}

	// Walk dir to find the token file.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) == 0 {
		t.Fatal("expected at least one token file in dir")
	}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			t.Fatalf("Info: %v", err)
		}
		if info.Mode().Perm() != 0600 {
			t.Errorf("file %s mode = %04o; want 0600", e.Name(), info.Mode().Perm())
		}
	}
}

func TestFileStore_Delete_RemovesToken(t *testing.T) {
	s := newFileStore(t.TempDir())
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

func TestFileStore_Delete_MissingToken_IsNoop(t *testing.T) {
	s := newFileStore(t.TempDir())

	if err := s.Delete("http://unknown.example"); err != nil {
		t.Errorf("Delete missing = %v; want nil", err)
	}
}

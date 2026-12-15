package wv

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadIdentity(t *testing.T) {
	dir := t.TempDir()
	if err := loadIdentity(dir); !errors.Is(err, ErrNoDeviceIdentity) {
		t.Fatalf("empty dir: want ErrNoDeviceIdentity, got %v", err)
	}
	os.WriteFile(filepath.Join(dir, "device_private_key"), []byte("KEY"), 0o600)
	if err := loadIdentity(dir); !errors.Is(err, ErrNoDeviceIdentity) {
		t.Fatalf("missing client id: want ErrNoDeviceIdentity, got %v", err)
	}
	os.WriteFile(filepath.Join(dir, "device_client_id_blob"), []byte{1, 2}, 0o600)
	if err := loadIdentity(dir); err != nil {
		t.Fatal(err)
	}
	if DefaultPrivateKey != "KEY" || len(DefaultClientID) != 2 {
		t.Fatal("identity not loaded")
	}
}

func TestInitConstantsTakesTheAppIdentityWhenTheSDKHasNone(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	t.Setenv("MUSICKIT_WIDEVINE_DIR", "")
	app := filepath.Join(cfg, "adam", "adamplay")
	if err := os.MkdirAll(app, 0o700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(app, "device_private_key"), []byte("KEY"), 0o600)
	os.WriteFile(filepath.Join(app, "device_client_id_blob"), []byte("CID"), 0o600)
	prevKey, prevCID := DefaultPrivateKey, DefaultClientID
	t.Cleanup(func() { DefaultPrivateKey, DefaultClientID = prevKey, prevCID })

	InitConstants()
	if DefaultPrivateKey != "KEY" || string(DefaultClientID) != "CID" {
		t.Fatalf("app identity not used: %q %q", DefaultPrivateKey, DefaultClientID)
	}
	own := filepath.Join(cfg, "musickit-sdk-linux", "widevine", "device_private_key")
	if b, err := os.ReadFile(own); err != nil || string(b) != "KEY" {
		t.Errorf("identity was not copied into the SDK directory: %v %q", err, b)
	}
	if _, err := os.Stat(filepath.Join(app, "device_private_key")); err != nil {
		t.Errorf("the app's identity must stay where it was: %v", err)
	}

	// An explicit directory is never second-guessed.
	t.Setenv("MUSICKIT_WIDEVINE_DIR", t.TempDir())
	DefaultPrivateKey, DefaultClientID = "", nil
	InitConstants()
	if DefaultPrivateKey != "" {
		t.Error("an explicit empty identity dir must not fall back to the app's identity")
	}
}

func TestInitConstantsFallsBackToTheEmbeddedIdentity(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("MUSICKIT_WIDEVINE_DIR", "")
	prevKey, prevCID := DefaultPrivateKey, DefaultClientID
	t.Cleanup(func() { DefaultPrivateKey, DefaultClientID = prevKey, prevCID })
	DefaultPrivateKey, DefaultClientID = "", nil
	InitConstants()
	if !validPEMKey(DefaultPrivateKey) || len(DefaultClientID) == 0 {
		t.Fatalf("embedded identity not used (key %d bytes, client id %d bytes)", len(DefaultPrivateKey), len(DefaultClientID))
	}
}

func validPEMKey(s string) bool {
	b, _ := pem.Decode([]byte(s))
	if b == nil {
		return false
	}
	_, err := x509.ParsePKCS1PrivateKey(b.Bytes)
	return err == nil
}

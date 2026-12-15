package wv

import (
	_ "embed"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
)

// The Widevine device identity is read from the identity directory; the SDK embeds the emulator-derived one as a fallback.
//
// Two files are read from the identity directory:
//
//	device_private_key       PEM RSA private key
//	device_client_id_blob    serialised ClientIdentification protobuf (raw bytes)
//
// The directory is $MUSICKIT_WIDEVINE_DIR, or <user config dir>/musickit-sdk-linux/widevine.
//
// The identity that works against Apple's licence server is the one taken from an Android emulator
// ("AOSP on IA Emulator" in the client ID); a self-generated one is rejected (-42585). When the SDK
// directory holds none and MUSICKIT_WIDEVINE_DIR is not set, the app's copy of that same identity
// (<user config dir>/adam/adamplay) is copied in and used, so one identity serves both; failing that, the identity
// embedded in this package is used.

// The emulator-derived device identity this SDK ships as its last resort (see the note above). Both files
// are committed on purpose; an identity in the config directory always takes precedence.
//
//go:embed identity/device_private_key
var embeddedKey []byte

//go:embed identity/device_client_id_blob
var embeddedClientID []byte

// ErrNoDeviceIdentity is returned when no device identity could be loaded.
var ErrNoDeviceIdentity = errors.New("widevine device identity not configured")

var (
	DefaultPrivateKey string
	DefaultClientID   []byte

	identityErr error
	identityMu  sync.Mutex
)

// IdentityDir returns the directory the device identity is loaded from.
func IdentityDir() string {
	if d := os.Getenv("MUSICKIT_WIDEVINE_DIR"); d != "" {
		return d
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(base, "musickit-sdk-linux", "widevine")
}

// InitConstants loads the device identity. It is safe to call repeatedly; a
// failure is reported by NewDefaultCDM as an error wrapping ErrNoDeviceIdentity.
func InitConstants() {
	identityMu.Lock()
	defer identityMu.Unlock()
	dir := IdentityDir()
	identityErr = loadIdentity(dir)
	if identityErr == nil || os.Getenv("MUSICKIT_WIDEVINE_DIR") != "" {
		return
	}
	// Nothing of our own: take the app's identity if it has one (copied, never moved).
	base, err := os.UserConfigDir()
	if err != nil {
		DefaultPrivateKey, DefaultClientID = string(embeddedKey), append([]byte(nil), embeddedClientID...)
		identityErr = nil
		return
	}
	appDir := filepath.Join(base, "adam", "adamplay")
	if loadIdentity(appDir) != nil {
		DefaultPrivateKey, DefaultClientID = string(embeddedKey), append([]byte(nil), embeddedClientID...)
		identityErr = nil
		return
	}
	if err := copyIdentity(appDir, dir); err != nil {
		slog.Warn("widevine: cannot copy the app's device identity, using it in place", "err", err)
		return
	}
	slog.Info("widevine: using the app's device identity", "from", appDir, "to", dir)
	identityErr = loadIdentity(dir)
}

// copyIdentity copies the two identity files from src to dst (mode 0600, private directory).
func copyIdentity(src, dst string) error {
	if err := os.MkdirAll(dst, 0o700); err != nil {
		return err
	}
	for _, name := range []string{"device_client_id_blob", "device_private_key"} { // key last: the pair counts once the key exists
		b, err := os.ReadFile(filepath.Join(src, name))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dst, name), b, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func loadIdentity(dir string) error {
	if dir == "" {
		return fmt.Errorf("%w: no config directory", ErrNoDeviceIdentity)
	}
	key, err := os.ReadFile(filepath.Join(dir, "device_private_key"))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrNoDeviceIdentity, err)
	}
	cid, err := os.ReadFile(filepath.Join(dir, "device_client_id_blob"))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrNoDeviceIdentity, err)
	}
	DefaultPrivateKey, DefaultClientID = string(key), cid
	return nil
}

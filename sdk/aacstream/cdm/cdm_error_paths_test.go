package wv

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"testing"
)

func TestGetLicenseKeysRejectsAnUnusableSessionKey(t *testing.T) {
	c, key := newTestCDM(t)
	request, _ := c.GetLicenseRequest()
	good := []*License_KeyContainer{keyContainer("k", License_KeyContainer_CONTENT, []byte("0123456789ABCDEF"))}
	// A session key that unwraps fine but is not 16, 24 or 32 bytes cannot key AES.
	wrapped, err := rsa.EncryptOAEP(sha1.New(), rand.Reader, &key.PublicKey, []byte("short"), nil)
	if err != nil {
		t.Fatal(err)
	}
	resp := serverResponse(t, key, request, good, func(s *SignedLicense) { s.SessionKey = wrapped })
	if keys, err := c.GetLicenseKeys(request, resp); err == nil {
		t.Fatalf("a 5-byte session key must be an error, got %+v", keys)
	}
	// The response is not a signed licence at all.
	if _, err := c.GetLicenseKeys(request, []byte{0x0a, 0xff}); err == nil {
		t.Error("a truncated licence must be an error")
	}
}

package wv

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"time"

	"google.golang.org/protobuf/proto"
)

// generateIdentity makes a throwaway device key and client ID blob for the tests. The SDK itself never generates an
// identity (Apple rejects a self-made one); it loads the one the application configures.
func generateIdentity() (privateKeyPEM string, clientIDBlob []byte, err error) {
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return "", nil, fmt.Errorf("keygen: %w", err)
	}

	privateKeyPEM = string(pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(privKey),
	}))

	// PKCS1 DER-encoded public key — what Widevine's DeviceCertificate.PublicKey expects.
	pubKeyDER := x509.MarshalPKCS1PublicKey(&privKey.PublicKey)

	// Random serial number (16 bytes, crypto/rand).
	serial := make([]byte, 16)
	if _, err := rand.Read(serial); err != nil {
		return "", nil, fmt.Errorf("serial: %w", err)
	}

	certType := DeviceCertificate_USER_DEVICE
	sysID := uint32(0x1000)
	creationTime := uint32(time.Now().Unix())
	devCert := &DeviceCertificate{
		Type:                &certType,
		SerialNumber:        serial,
		CreationTimeSeconds: &creationTime,
		PublicKey:           pubKeyDER,
		SystemId:            &sysID,
	}
	certBytes, err := proto.Marshal(devCert)
	if err != nil {
		return "", nil, fmt.Errorf("marshal device cert: %w", err)
	}

	// Self-sign the DeviceCertificate with our own RSA key (PSS-SHA256).
	// Apple's license server does not verify the cert chain (evidenced by accepting
	// the emulator identity), so self-signing suffices for L3 software DRM.
	h := sha256.Sum256(certBytes)
	sig, err := rsa.SignPSS(rand.Reader, privKey, crypto.SHA256, h[:],
		&rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash})
	if err != nil {
		return "", nil, fmt.Errorf("sign cert: %w", err)
	}

	signedCert := &SignedDeviceCertificate{
		XDeviceCertificate: devCert,
		Signature:          sig,
	}

	cidType := ClientIdentification_DEVICE_CERTIFICATE
	cid := &ClientIdentification{
		Type:  &cidType,
		Token: signedCert,
	}

	blob, err := proto.Marshal(cid)
	if err != nil {
		return "", nil, fmt.Errorf("marshal client ID: %w", err)
	}
	return privateKeyPEM, blob, nil
}

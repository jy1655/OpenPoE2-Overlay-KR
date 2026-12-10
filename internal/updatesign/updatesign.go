// Package updatesign signs and verifies OpenPoE2 Overlay KR release executables.
//
// A release carries openpoe2-overlay-kr-windows-amd64.exe and a .sig file beside it. The
// signature is Ed25519 over a message that binds the release version to the
// executable's SHA-256, so a valid signature for one version cannot be reused
// to push another (older) file. The private key lives only in the
// repository's GitHub Actions secret OPENPOE2_UPDATE_SIGNING_KEY (base64 of
// the 32-byte seed); the public key is compiled into the app.
package updatesign

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// PublicKey is the release signing key (base64, 32 bytes). Tests replace it.
var PublicKey = "KMXAMeHiy8DKUywQIUPVY4zBbvDoNmJOt4AFz8N9A0E="

// Message is what gets signed for version and the executable's SHA-256 (hex).
func Message(version, sha256Hex string) []byte {
	return []byte(fmt.Sprintf("openpoe2-update-v1\n%s\n%s\n", strings.TrimPrefix(strings.TrimSpace(version), "v"), strings.ToLower(strings.TrimSpace(sha256Hex))))
}

// Sign returns the base64 signature for version and sha256Hex with the seed.
func Sign(seedB64, version, sha256Hex string) (string, error) {
	return sign(seedB64, sha256Hex, Message(version, sha256Hex))
}

func dataMessage(id, sum string) []byte {
	return []byte(fmt.Sprintf("openpoe2-data-v1\n%s\n%s\n", id, strings.ToLower(sum)))
}

func SignData(seed, id, sum string) (string, error) {
	return sign(seed, sum, dataMessage(id, sum))
}

func sign(seedB64, sha256Hex string, msg []byte) (string, error) {
	seed, err := base64.StdEncoding.DecodeString(strings.TrimSpace(seedB64))
	if err != nil || len(seed) != ed25519.SeedSize {
		return "", errors.New("signing key must be a base64 Ed25519 seed")
	}
	if _, err := hex.DecodeString(sha256Hex); err != nil || len(sha256Hex) != 64 {
		return "", errors.New("invalid SHA-256")
	}
	sig := ed25519.Sign(ed25519.NewKeyFromSeed(seed), msg)
	return base64.StdEncoding.EncodeToString(sig), nil
}

// Verify checks a base64 signature for version and sha256Hex.
func Verify(sigB64, version, sha256Hex string) error {
	return verify(sigB64, Message(version, sha256Hex))
}

func VerifyData(sig, id, sum string) error {
	return verify(sig, dataMessage(id, sum))
}

func verify(sigB64 string, msg []byte) error {
	pub, err := base64.StdEncoding.DecodeString(PublicKey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return errors.New("update public key is invalid")
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(sigB64))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return errors.New("update signature is malformed")
	}
	if !ed25519.Verify(ed25519.PublicKey(pub), msg, sig) {
		return errors.New("update signature does not match this release")
	}
	return nil
}

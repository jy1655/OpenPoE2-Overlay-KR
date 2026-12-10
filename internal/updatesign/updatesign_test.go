package updatesign

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"strings"
	"testing"
)

func testKey(t *testing.T) string {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	old := PublicKey
	PublicKey = base64.StdEncoding.EncodeToString(pub)
	t.Cleanup(func() { PublicKey = old })
	return base64.StdEncoding.EncodeToString(priv.Seed())
}

func TestSignVerify(t *testing.T) {
	seed := testKey(t)
	sum := strings.Repeat("ab", 32)
	sig, err := Sign(seed, "v0.2.0", sum)
	if err != nil {
		t.Fatal(err)
	}
	if err := Verify(sig, "0.2.0", strings.ToUpper(sum)); err != nil {
		t.Fatalf("valid signature rejected: %v", err)
	}
	// The signature is bound to the version and the file.
	if Verify(sig, "0.1.9", sum) == nil {
		t.Fatal("signature accepted for another version")
	}
	if Verify(sig, "0.2.0", strings.Repeat("cd", 32)) == nil {
		t.Fatal("signature accepted for another file")
	}
	if Verify("not base64!", "0.2.0", sum) == nil || Verify("", "0.2.0", sum) == nil {
		t.Fatal("malformed signature accepted")
	}
}

func TestSignRejectsBadInput(t *testing.T) {
	if _, err := Sign("short", "1.0.0", strings.Repeat("ab", 32)); err == nil {
		t.Fatal("bad seed accepted")
	}
	seed := testKey(t)
	if _, err := Sign(seed, "1.0.0", "xyz"); err == nil {
		t.Fatal("bad digest accepted")
	}
}

func TestSignatureDomains(t *testing.T) {
	seed := testKey(t)
	sum := strings.Repeat("ab", 32)
	app, _ := Sign(seed, "20261210", sum)
	data, err := SignData(seed, "20261210", sum)
	if err != nil || VerifyData(data, "20261210", sum) != nil || VerifyData(app, "20261210", sum) == nil || Verify(data, "20261210", sum) == nil {
		t.Fatal("signature domains overlap or valid pack rejected")
	}
}

func TestEmbeddedKeyIsValid(t *testing.T) {
	pub, err := base64.StdEncoding.DecodeString(PublicKey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		t.Fatal("embedded public key is not a 32-byte Ed25519 key")
	}
}

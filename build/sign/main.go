// Command sign writes the release signature for an executable. The signing
// key comes from the OPENPOE2_UPDATE_SIGNING_KEY environment variable and is
// never printed.
//
//	go run ./build/sign -version v0.2.0 -in openpoe2-overlay-kr-windows-amd64.exe -out openpoe2-overlay-kr-windows-amd64.exe.sig
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"os"

	"poe2filter/internal/updatesign"
)

func main() {
	version := flag.String("version", "", "release version (tag)")
	in := flag.String("in", "", "executable to sign")
	out := flag.String("out", "", "signature file to write")
	dataPack := flag.Bool("data-pack", false, "use data pack signature domain")
	flag.Parse()
	if err := run(*version, *in, *out, *dataPack); err != nil {
		fmt.Fprintln(os.Stderr, "sign:", err)
		os.Exit(1)
	}
}

func run(version, in, out string, dataPack bool) error {
	seed := os.Getenv("OPENPOE2_UPDATE_SIGNING_KEY")
	if version == "" || in == "" || out == "" || seed == "" {
		return fmt.Errorf("need -version, -in, -out and OPENPOE2_UPDATE_SIGNING_KEY")
	}
	f, err := os.Open(in)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	sum := hex.EncodeToString(h.Sum(nil))
	sign, verify := updatesign.Sign, updatesign.Verify
	if dataPack {
		sign, verify = updatesign.SignData, updatesign.VerifyData
	}
	sig, err := sign(seed, version, sum)
	if err != nil {
		return err
	}
	// Refuse to publish a signature the app would reject (wrong key in the
	// secret, or a stale public key in the source).
	if err := verify(sig, version, sum); err != nil {
		return fmt.Errorf("signature does not verify with the embedded public key: %w", err)
	}
	return os.WriteFile(out, []byte(sig+"\n"), 0o644)
}

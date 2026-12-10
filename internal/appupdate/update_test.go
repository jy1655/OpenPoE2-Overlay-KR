package appupdate

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"poe2filter/internal/updatesign"
)

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"1.8.0", "1.7.0", 1},
		{"v1.7.0", "1.7.0", 0},
		{"1.7.0", "1.8.0", -1},
		{"1.10.0", "1.9.9", 1},
		{"not-a-version", "1.0.0", 0},
	}
	for _, tt := range tests {
		if got := compareVersions(tt.a, tt.b); got != tt.want {
			t.Errorf("compareVersions(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

// signedServer serves a release whose executable is payload, advertising
// digest and signing (when sign is set) with a fresh test key.
func signedServer(t *testing.T, tag string, payload []byte, digest string, sig func(version, digest string) string) *httptest.Server {
	t.Helper()
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			assets := []githubAsset{{
				Name:               releaseAssetName,
				Size:               int64(len(payload)),
				Digest:             "sha256:" + digest,
				BrowserDownloadURL: server.URL + "/asset",
			}}
			if sig != nil {
				assets = append(assets, githubAsset{Name: releaseAssetName + signatureSuffix, Size: 90, BrowserDownloadURL: server.URL + "/sig"})
			}
			_ = json.NewEncoder(w).Encode(githubRelease{Body: "update notes", TagName: tag, HTMLURL: "https://github.com/jy1655/OpenPoE2-Overlay-KR/releases/tag/" + tag, Assets: assets})
		case "/asset":
			_, _ = w.Write(payload)
		case "/sig":
			_, _ = w.Write([]byte(sig(tag, digest) + "\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func testSigner(t *testing.T) func(version, digest string) string {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	old := updatesign.PublicKey
	updatesign.PublicKey = base64.StdEncoding.EncodeToString(pub)
	t.Cleanup(func() { updatesign.PublicKey = old })
	seed := base64.StdEncoding.EncodeToString(priv.Seed())
	return func(version, digest string) string {
		sig, err := updatesign.Sign(seed, version, digest)
		if err != nil {
			t.Fatal(err)
		}
		return sig
	}
}

func TestCheckAndVerifiedDownload(t *testing.T) {
	payload := []byte("a pretend windows executable")
	sum := sha256.Sum256(payload)
	server := signedServer(t, "v1.8.0", payload, hex.EncodeToString(sum[:]), testSigner(t))

	dir := t.TempDir()
	exe := filepath.Join(dir, "poe2filter.exe")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	m := New(Options{
		CurrentVersion: "1.7.0",
		DataDir:        dir,
		APIURL:         server.URL + "/latest",
		Client:         server.Client(),
		ExecutablePath: exe,
	})
	st, err := m.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.Status != "available" || st.LatestVersion != "1.8.0" || st.ReleaseNotes != "update notes" {
		t.Fatalf("unexpected check state: %+v", st)
	}
	st, err = m.Download(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.Status != "ready" || st.Progress != 100 {
		t.Fatalf("unexpected download state: %+v", st)
	}
	staged := filepath.Join(dir, "updates", "v1.8.0", releaseAssetName)
	downloaded, err := os.ReadFile(staged)
	if err != nil {
		t.Fatal(err)
	}
	if string(downloaded) != string(payload) {
		t.Fatal("downloaded payload changed")
	}

	// A new manager restores the cached result instead of forgetting the known
	// update during the daily no-request window.
	cached := New(Options{CurrentVersion: "1.7.0", DataDir: dir, ExecutablePath: exe})
	if got := cached.State(); got.Status != "ready" || got.LatestVersion != "1.8.0" || got.ReleaseNotes != "update notes" {
		t.Fatalf("cached state not restored: %+v", got)
	}

	// A staged file whose stored signature was tampered with is no longer
	// considered ready.
	if err := os.WriteFile(staged+signatureSuffix, []byte("AAAA"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := New(Options{CurrentVersion: "1.7.0", DataDir: dir, ExecutablePath: exe}).State(); got.Status == "ready" {
		t.Fatal("tampered signature still counted as ready")
	}
}

func TestCheckRejectsUnsignedRelease(t *testing.T) {
	payload := []byte("unsigned")
	sum := sha256.Sum256(payload)
	server := signedServer(t, "v1.8.0", payload, hex.EncodeToString(sum[:]), nil)
	m := New(Options{CurrentVersion: "1.7.0", DataDir: t.TempDir(), APIURL: server.URL + "/latest", Client: server.Client()})
	if _, err := m.Check(context.Background()); err == nil || !strings.Contains(err.Error(), "not signed") {
		t.Fatalf("unsigned release accepted: %v", err)
	}
}

func TestDownloadRejectsForeignSignature(t *testing.T) {
	payload := []byte("signed by someone else")
	sum := sha256.Sum256(payload)
	other := testSigner(t)   // signs with a key the app does not trust
	trusted := testSigner(t) // the key the app trusts (last one installed)
	_ = trusted
	server := signedServer(t, "v1.8.0", payload, hex.EncodeToString(sum[:]), other)
	dir := t.TempDir()
	m := New(Options{CurrentVersion: "1.7.0", DataDir: dir, APIURL: server.URL + "/latest", Client: server.Client()})
	if _, err := m.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Download(context.Background()); err == nil || !strings.Contains(err.Error(), "signature") {
		t.Fatalf("foreign signature accepted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "updates", "v1.8.0", releaseAssetName)); !os.IsNotExist(err) {
		t.Fatal("unverified update was kept")
	}
}

func TestDownloadRejectsDigestMismatch(t *testing.T) {
	// The signature matches the advertised digest, but the served bytes do
	// not: the SHA-256 check still refuses the file.
	payload := []byte("bad payload")
	server := signedServer(t, "v2.0.0", payload, strings.Repeat("0", 64), testSigner(t))

	dir := t.TempDir()
	m := New(Options{CurrentVersion: "1.7.0", DataDir: dir, APIURL: server.URL + "/latest", Client: server.Client()})
	if _, err := m.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Download(context.Background()); err == nil {
		t.Fatal("digest mismatch was accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, "updates", "v2.0.0", releaseAssetName)); !os.IsNotExist(err) {
		t.Fatal("unverified update was kept")
	}
}

func TestCopyFile(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source.exe")
	destination := filepath.Join(dir, "destination.exe")
	if err := os.WriteFile(source, []byte("new executable"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(source, destination); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(destination)
	if err != nil || string(got) != "new executable" {
		t.Fatalf("copy result = %q, %v", got, err)
	}
}

func TestRuntimeArgsPreserveTestOutput(t *testing.T) {
	got := runtimeArgs(`C:\data`, `C:\scratch\test.filter`, `C:\staged.exe`)
	want := []string{"-data", `C:\data`, "-out", `C:\scratch\test.filter`, "-cleanup-update", `C:\staged.exe`}
	if len(got) != len(want) {
		t.Fatalf("runtimeArgs = %#v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("runtimeArgs = %#v", got)
		}
	}
}

func TestWaitForCurrentProcessTimesOut(t *testing.T) {
	if err := waitForProcess(os.Getpid(), 20*time.Millisecond); err == nil {
		t.Fatal("waiting for the current process unexpectedly succeeded")
	}
}

func TestReleaseIdentity(t *testing.T) {
	const repo = "jy1655/OpenPoE2-Overlay-KR"
	const executable = "openpoe2-overlay-kr-windows-amd64.exe"
	if got := New(Options{DataDir: t.TempDir()}).apiURL; got != "https://api.github.com/repos/"+repo+"/releases/latest" {
		t.Errorf("unexpected updater API %q", got)
	}
	release := githubRelease{Assets: []githubAsset{{Name: executable}, {Name: executable + ".sig"}}}
	if ReleasePagePrefix != "https://github.com/"+repo+"/releases/" {
		t.Errorf("unexpected release page prefix %q", ReleasePagePrefix)
	}
	asset := findReleaseAsset(release)
	if asset.Name != executable || signatureAsset(release, asset).Name != executable+".sig" {
		t.Errorf("failed to select the signed release executable: %+v", asset)
	}
}

func TestFindReleaseAssetRejectsOldNames(t *testing.T) {
	for _, name := range []string{"openpoe2-windows-amd64.exe", "openpoe2-v1.8.0-windows-amd64.exe"} {
		if got := findReleaseAsset(githubRelease{Assets: []githubAsset{{Name: name}}}); got.Name != "" {
			t.Errorf("accepted old release asset %q", got.Name)
		}
	}
}

func TestFailedRefreshKeepsReadyUpdate(t *testing.T) {
	m := New(Options{CurrentVersion: "1.7.0", DataDir: t.TempDir()})
	m.state = State{Status: "ready", CurrentVersion: "1.7.0", LatestVersion: "1.8.0", ReleaseNotes: "update notes"}
	m.fallback = m.state
	st, err := m.fail(os.ErrDeadlineExceeded)
	if err == nil || st.Status != "ready" || st.LatestVersion != "1.8.0" || st.ReleaseNotes != "update notes" || st.Error == "" {
		t.Fatalf("ready fallback was lost: %+v, %v", st, err)
	}
}

// A release that was downloaded and ready, then lost its signature upstream,
// must not stay installable after the next check.
func TestCheckRevokesReadyReleaseWhoseSignatureVanished(t *testing.T) {
	payload := []byte("was signed")
	sum := sha256.Sum256(payload)
	signer := testSigner(t)
	signed := true
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			assets := []githubAsset{{Name: releaseAssetName, Size: int64(len(payload)), Digest: "sha256:" + hex.EncodeToString(sum[:]), BrowserDownloadURL: server.URL + "/asset"}}
			if signed {
				assets = append(assets, githubAsset{Name: releaseAssetName + signatureSuffix, BrowserDownloadURL: server.URL + "/sig"})
			}
			_ = json.NewEncoder(w).Encode(githubRelease{TagName: "v1.8.0", Assets: assets})
		case "/asset":
			_, _ = w.Write(payload)
		case "/sig":
			_, _ = w.Write([]byte(signer("v1.8.0", hex.EncodeToString(sum[:]))))
		}
	}))
	defer server.Close()
	dir := t.TempDir()
	m := New(Options{CurrentVersion: "1.7.0", DataDir: dir, APIURL: server.URL + "/latest", Client: server.Client()})
	if _, err := m.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if st, err := m.Download(context.Background()); err != nil || st.Status != "ready" {
		t.Fatalf("download: %+v %v", st, err)
	}
	signed = false
	st, err := m.Check(context.Background())
	if err == nil || st.Status == "ready" || st.Status == "available" {
		t.Fatalf("unsigned release still offered: %+v %v", st, err)
	}
	if m.LaunchInstaller() == nil {
		t.Fatal("installer launched for a release that lost its signature")
	}
	if _, err := os.Stat(filepath.Join(dir, "updates", "v1.8.0", releaseAssetName)); !os.IsNotExist(err) {
		t.Fatal("staged files of the revoked release were kept")
	}
	if got := New(Options{CurrentVersion: "1.7.0", DataDir: dir}).State(); got.Status == "ready" || got.Status == "available" {
		t.Fatalf("revoked release restored from cache: %+v", got)
	}
}

// A cache written by a build without signature checks (exe asset only) is
// not offered and is re-checked at once.
func TestLegacyUnsignedCacheIsRecheckedImmediately(t *testing.T) {
	dir := t.TempDir()
	cache := cacheFile{CheckedAt: time.Now(), Release: githubRelease{TagName: "v1.8.0", Assets: []githubAsset{{Name: releaseAssetName, Size: 10, Digest: "sha256:" + strings.Repeat("a", 64)}}}}
	data, _ := json.Marshal(cache)
	if err := os.WriteFile(filepath.Join(dir, "update-state.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	m := New(Options{CurrentVersion: "1.7.0", DataDir: dir})
	if st := m.State(); st.Status == "available" || st.Status == "ready" {
		t.Fatalf("legacy unsigned cache offered an update: %+v", st)
	}
	m.mu.Lock()
	due := time.Since(m.cache.CheckedAt) >= checkInterval
	m.mu.Unlock()
	if !due {
		t.Fatal("legacy cache did not trigger an immediate re-check")
	}
}

// A staged signature padded past the size limit is refused by the same
// check the app uses before installing (validDownloaded), not only by a
// helper.
func TestOversizedStoredSignatureRejected(t *testing.T) {
	payload := []byte("staged exe")
	sum := sha256.Sum256(payload)
	digest := hex.EncodeToString(sum[:])
	sign := testSigner(t)
	dir := t.TempDir()
	path := filepath.Join(dir, releaseAssetName)
	if err := os.WriteFile(path, payload, 0o755); err != nil {
		t.Fatal(err)
	}
	asset := githubAsset{Name: releaseAssetName, Size: int64(len(payload)), Digest: "sha256:" + digest}
	sig := sign("v1.8.0", digest)
	if err := os.WriteFile(path+signatureSuffix, []byte(sig), 0o644); err != nil {
		t.Fatal(err)
	}
	if !validDownloaded(path, asset, "1.8.0") {
		t.Fatal("valid staged signature rejected")
	}
	padded := sig + strings.Repeat(" ", maxSignature)
	if err := os.WriteFile(path+signatureSuffix, []byte(padded), 0o644); err != nil {
		t.Fatal(err)
	}
	if validDownloaded(path, asset, "1.8.0") {
		t.Fatal("oversized staged signature accepted")
	}
}
func TestDownloadReleasesPartBeforeReportingFailure(t *testing.T) {
	dir := t.TempDir()
	server := signedServer(t, "v2.0.0", []byte("wrong digest"), strings.Repeat("0", 64), testSigner(t))
	m := New(Options{CurrentVersion: "1.0.0", DataDir: dir, APIURL: server.URL + "/latest", Client: server.Client(), OnChange: func(st State) {
		if st.Status == "available" && st.Error != "" {
			matches, _ := filepath.Glob(filepath.Join(dir, "updates", "v2.0.0", "*.part"))
			if len(matches) > 0 {
				t.Error("retry was advertised before cleanup")
			}
		}
	}})
	if _, err := m.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Download(context.Background()); err == nil {
		t.Fatal("expected failed download")
	}
}

func TestLaunchRequiresExclusiveVerification(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows file sharing")
	}
	payload := []byte("signed fixture")
	sum := sha256.Sum256(payload)
	dir := t.TempDir()
	server := signedServer(t, "v2.0.0", payload, hex.EncodeToString(sum[:]), testSigner(t))
	m := New(Options{CurrentVersion: "1.0.0", DataDir: dir, ExecutablePath: filepath.Join(dir, "app.exe"), APIURL: server.URL + "/latest", Client: server.Client()})
	if _, err := m.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Download(context.Background()); err != nil {
		t.Fatal(err)
	}
	writable, err := os.OpenFile(m.downloadPathLocked(), os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer writable.Close()
	if err := m.LaunchInstaller(); err == nil || !strings.Contains(err.Error(), "missing or changed") {
		t.Fatalf("launch proceeded beyond verification: %v", err)
	}
}

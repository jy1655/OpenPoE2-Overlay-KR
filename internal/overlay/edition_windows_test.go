package overlay

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGameLogForKakaoExe(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "PathOfExile_x64_KG.exe")
	logs := filepath.Join(dir, "logs")
	if err := os.Mkdir(logs, 0700); err != nil {
		t.Fatal(err)
	}
	kakao := filepath.Join(logs, "KakaoClient.txt")
	other := filepath.Join(logs, "Client.txt")
	if got := logPathForExe(exe); got != kakao {
		t.Fatal(got)
	}
	for _, p := range []string{kakao, other} {
		if err := os.WriteFile(p, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(other, later, later); err != nil {
		t.Fatal(err)
	}
	if got := logPathForExe(exe); got != other {
		t.Fatal(got)
	}
}
func TestInstalledKakaoArea(t *testing.T) {
	exe := os.Getenv("OPENPOE2_KAKAO_EXE")
	if exe == "" {
		t.Skip("set OPENPOE2_KAKAO_EXE to time the installed game log")
	}
	path := logPathForExe(exe)
	if filepath.Base(path) != "KakaoClient.txt" {
		t.Fatal(path)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	area, ok := CurrentArea(path)
	if !ok {
		t.Fatal("no area in recent log")
	}
	t.Logf("%s: %d bytes, last area %s level %d, %s", path, info.Size(), area.ID, area.Level, time.Since(start))
	start = time.Now()
	level, id := LastArea(path)
	t.Logf("LastArea (excluding towns and hideouts): %s level %d, %s", id, level, time.Since(start))
}

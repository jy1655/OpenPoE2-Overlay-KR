package overlay

import (
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func KakaoInstalled() bool {
	for _, path := range []string{"Software\\DaumGames\\POE2", "Software\\Kakaogames\\POE2"} {
		key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		dir, _, err := key.GetStringValue("InstallPath")
		key.Close()
		if err == nil && filepath.IsAbs(dir) {
			if info, err := os.Stat(dir); err == nil && info.IsDir() {
				return true
			}
		}
	}
	return false
}

// Toolhelp also identifies a game whose process handle we cannot open.
func gameImage(pid uint32) string {
	if path := processImage(pid); path != "" {
		return path
	}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(snap)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		if entry.ProcessID == pid {
			return windows.UTF16ToString(entry.ExeFile[:])
		}
	}
	return ""
}

func logPathForExe(exe string) string {
	if exe == "" {
		return ""
	}
	names := []string{"Client.txt", "KakaoClient.txt"}
	if strings.HasSuffix(strings.ToLower(exe), "_kg.exe") {
		names[0], names[1] = names[1], names[0]
	}
	dir := filepath.Join(filepath.Dir(exe), "logs")
	best := filepath.Join(dir, names[0])
	first, e1 := os.Stat(best)
	other := filepath.Join(dir, names[1])
	if second, err := os.Stat(other); err == nil && !second.IsDir() && (e1 != nil || first.IsDir() || second.ModTime().After(first.ModTime())) {
		return other
	}
	return best
}

func GameEdition(hwnd uintptr) (kakao, needsAdmin bool) {
	pid := WindowPID(hwnd)
	kakao = strings.HasSuffix(strings.ToLower(gameImage(pid)), "_kg.exe")
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return kakao, true
	}
	defer windows.CloseHandle(h)
	var token windows.Token
	if windows.OpenProcessToken(h, windows.TOKEN_QUERY, &token) != nil {
		return kakao, false
	}
	defer token.Close()
	game, own := integrityLevel(token), integrityLevel(windows.GetCurrentProcessToken())
	return kakao, own != 0 && game > own
}

func integrityLevel(token windows.Token) uint32 {
	var n uint32
	windows.GetTokenInformation(token, windows.TokenIntegrityLevel, nil, 0, &n)
	if n == 0 {
		return 0
	}
	buf := make([]byte, n)
	if windows.GetTokenInformation(token, windows.TokenIntegrityLevel, &buf[0], n, &n) != nil {
		return 0
	}
	sid := (*windows.Tokenmandatorylabel)(unsafe.Pointer(&buf[0])).Label.Sid
	return sid.SubAuthority(uint32(sid.SubAuthorityCount() - 1))
}

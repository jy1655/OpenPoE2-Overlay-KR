package app

import (
	"bufio"
	"context"
	_ "embed"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

//go:embed korean_dictation.ps1
var koreanSpeechScript string

func koreanDictation(ctx, finish context.Context, ready func()) VoiceResult {
	systemDir, err := windows.GetSystemDirectory()
	if err != nil {
		return VoiceResult{Status: "unavailable"}
	}
	cmd := exec.CommandContext(ctx, filepath.Join(systemDir, "WindowsPowerShell", "v1.0", "powershell.exe"),
		"-NoLogo", "-NoProfile", "-NonInteractive", "-STA", "-Command", koreanSpeechScript)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	input, err := cmd.StdinPipe()
	if err != nil {
		return VoiceResult{Status: "unavailable"}
	}
	defer input.Close()
	output, err := cmd.StdoutPipe()
	if err != nil {
		return VoiceResult{Status: "unavailable"}
	}
	if err := cmd.Start(); err != nil {
		return VoiceResult{Status: "unavailable"}
	}
	// EOF is the finish signal. An app exit closes this pipe as well.
	stop := context.AfterFunc(finish, func() { input.Close() })
	defer stop()
	scanner := bufio.NewScanner(output)
	var phrases []string
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "READY" {
			ready()
		} else if phrase, ok := strings.CutPrefix(line, "TEXT "); ok {
			phrases = append(phrases, phrase)
		}
	}
	return dictationResult(ctx, phrases, scanner.Err(), cmd.Wait())
}

func dictationResult(ctx context.Context, phrases []string, readErr, processErr error) VoiceResult {
	if ctx.Err() != nil {
		return VoiceResult{Status: "cancelled"}
	}
	var exit *exec.ExitError
	if errors.As(processErr, &exit) && exit.ExitCode() == 10 {
		return VoiceResult{Status: "language"}
	}
	if readErr != nil || processErr != nil {
		return VoiceResult{Status: "unavailable"}
	}
	if text := strings.TrimSpace(strings.Join(phrases, " ")); text != "" {
		return VoiceResult{Status: "ok", Text: text}
	}
	return VoiceResult{Status: "empty"}
}

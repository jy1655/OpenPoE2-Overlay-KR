package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"

	"poe2filter/internal/campaign"
)

func TestAIContextPrivacyAndLength(t *testing.T) {
	var c AIContext
	if err := json.Unmarshal([]byte(`{"Question":"이 반지가 더 좋을까요?","account":"private-account","seller":"private-seller","POESESSID":"private-session","Comparison":["번개 빌드","DPS +25","C:\\Users\\private-path\\build.xml"],"Item":["Gold Ring","황금 반지","POESESSID=private-cookie","Account: private-identity"],"Price":["3 divine"],"Impact":["최대 생명력 1.5×"]}`), &c); err != nil {
		t.Fatal(err)
	}
	view := CampaignStatusView{Area: &campaign.Area{Name: "Riverbank", KO: "강둑"}, ActKO: "1장"}
	c.PatchLine = "화염 피해 변경"
	c.PinnedCards = []string{"고정한 젬", "계정: private-account"}
	out := buildAIPrompt(c, "Standard", "kakao", view)
	for _, s := range []string{"화염 피해 변경", "고정한 젬", "이 반지가", "강둑", "1장", "kakao", "Standard", "Gold Ring", "황금 반지", "3 divine", "1.5×", "DPS +25"} {
		if !strings.Contains(out, s) {
			t.Errorf("missing %q", s)
		}
	}
	for _, s := range []string{"private-", "POESESSID", "Users"} {
		if strings.Contains(out, s) {
			t.Errorf("leaked %q", s)
		}
	}
	c.Item = append(c.Item, strings.Repeat("한", 9000))
	out = buildAIPrompt(c, "Standard", "kakao", view)
	if utf8.RuneCountInString(out) != 8000 || !utf8.ValidString(out) {
		t.Error("invalid prompt cap")
	}
}

func TestAIWindowsCLI(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows console launch")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("PATHEXT", ".EXE;.CMD")
	touch := func(name string) string {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	if _, _, err := findAICommand("codex"); err == nil {
		t.Fatal("missing CLI accepted")
	}
	if _, _, err := findAICommand("powershell"); err == nil {
		t.Fatal("arbitrary CLI accepted")
	}
	claude := touch("claude.exe")
	program, args, err := findAICommand("claude")
	if err != nil || program != claude || len(args) != 0 {
		t.Fatal(program, args, err)
	}
	touch("codex.cmd")
	node := touch("node.exe")
	entry := touch("node_modules/@openai/codex/bin/codex.js")
	program, args, err = findAICommand("codex")
	if err != nil || program != node || !reflect.DeepEqual(args, []string{entry}) {
		t.Fatal(program, args, err)
	}
	cwd := filepath.Join(dir, "data & (local)")
	cmd := aiConsole(program, args, cwd, "question-42.txt")
	want := []string{program, entry, "Read question-42.txt in the current directory and answer the question in Korean."}
	if filepath.Base(cmd.Path) != "conhost.exe" || cmd.Dir != cwd || !reflect.DeepEqual(cmd.Args[1:], want) {
		t.Fatal(cmd.Args)
	}
	wt := touch("wt.exe")
	cmd = aiConsole(program, args, cwd, "question-42.txt")
	if cmd.Path != wt || !reflect.DeepEqual(cmd.Args[1:], append([]string{"-w", "new", "new-tab", "-d", cwd}, want...)) {
		t.Fatal(cmd.Args)
	}
	cmd = aiConsole(program, args, cwd+";new-tab", "question-42.txt")
	if filepath.Base(cmd.Path) != "conhost.exe" {
		t.Fatal(cmd.Args)
	}
}

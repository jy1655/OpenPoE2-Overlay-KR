package app

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"poe2filter/internal/overlay"
)

// The overlay projects only the displayed game data. Never marshal an item,
// listing, comparison response, settings object or log into the prompt.
type AIContext struct {
	PatchLine   string
	PinnedCards []string
	ItemName    string
	BaseName    string
	Question    string
	Item        []string
	Price       []string
	Impact      []string
	Comparison  []string
}

var questionFilename = regexp.MustCompile(`^question-[0-9]+\.txt$`)

var privateLine = regexp.MustCompile(`(?i)poesessid|(?:account(?:name)?|seller|판매자|계정)\s*[:=]|[a-z]:[\\/]|\\\\|(?:^|\s)[~/][^\s]+/|[\pL\w-]+#\d{4}\b|\b[0-9a-f]{32,}\b`)

func buildAIPrompt(c AIContext, league, edition string, location CampaignStatusView) string {
	lines := []string{"다음은 패스 오브 엑자일 2에서 현재 확인한 정보입니다. 질문에 한국어로 답해 주세요. 질문이 없으면 중요한 점을 짚어 주세요."}
	add := func(label string, values ...string) {
		var clean []string
		for _, value := range values {
			for _, line := range strings.Split(value, "\n") {
				if line = strings.TrimSpace(line); line != "" && !privateLine.MatchString(line) {
					clean = append(clean, line)
				}
			}
		}
		if len(clean) > 0 {
			lines = append(lines, label+": "+strings.Join(clean, "\n"))
		}
	}
	add("질문", c.Question)
	add("패치노트", c.PatchLine)
	add("고정한 카드", c.PinnedCards...)
	add("리그", league)
	add("에디션", edition)
	if a := location.Area; a != nil {
		add("현재 지역", location.ActKO, a.KO, a.Name)
	}
	if m := location.Map; m != nil {
		add("아틀라스 지도", m.KO, m.Name)
		if len(m.BiomesKO) > 0 {
			add("바이옴", m.BiomesKO...)
		} else {
			add("바이옴", m.Biomes...)
		}
		for _, b := range m.Bosses {
			add("지도 보스", b.KO, b.Name, strings.Join(b.Damage, ", "))
		}
	}
	add("시세", c.Price...)
	add("옵션별 시세 영향", c.Impact...)
	add("PoB 장비 비교", c.Comparison...)
	add("아이템", c.ItemName, c.BaseName)
	if c.ItemName != "" || c.BaseName != "" {
		if ko := overlay.LocaleByLang("ko"); ko != nil {
			add("한국어 이름", ko.NamesFor([]string{c.BaseName, c.ItemName})...)
		}
	}
	add("아이템 설명", c.Item...)
	out := []rune(strings.Join(lines, "\n"))
	if len(out) > 8000 {
		return string(out[:7999]) + "…"
	}
	return string(out)
}

func (s *AppService) OpenAIQuestion() {
	asked := s.captures.Add(1)
	if !s.askInOverlay(asked) {
		s.showAsked(asked, false, overlay.Snapshot{Mode: "ai"})
	}
}

// askInOverlay turns the open price window into one a question is typed in:
// no closing on WASD, nor Escape held for the game. False when none is open.
// A question overtaken by a newer request (asked, see showAsked) is dropped.
func (s *AppService) askInOverlay(asked int64) bool {
	s.showing.Lock()
	defer s.showing.Unlock()
	if s.captures.Load() != asked {
		return true
	}
	w := s.overlayWindow
	if w == nil || !w.IsVisible() {
		return false
	}
	s.overlayMu.Lock()
	s.asking = true
	s.overlayMu.Unlock()
	s.quiet.shown.Add(1)
	s.syncPriceInput()
	w.EmitEvent("ai-question")
	w.Focus()
	return true
}

func (s *AppService) SendAIQuestion(c AIContext, copyOnly bool) (string, error) {
	edition := s.overlayClient.Edition().ID()
	prompt := buildAIPrompt(c, s.overlayClient.League(), edition, s.campaignGuide.GetCampaignStatus())
	mode := s.GetOverlaySettings().AIDelivery
	if copyOnly || mode == "clipboard" {
		if !s.writeClipboard(prompt) {
			return "", errors.New("clipboard")
		}
		return "copied", nil
	}
	dir := filepath.Join(s.meta.DataDir, "ai-agent")
	program, args, err := findAICommand(mode)
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	file, err := os.CreateTemp(dir, "question-*.txt")
	if err != nil {
		return "", err
	}
	_, err = file.WriteString(prompt)
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		cmd := aiConsole(program, args, dir, filepath.Base(file.Name()))
		err = cmd.Start()
		if err == nil {
			go cmd.Wait()
			return "opened", nil
		}
	}
	_ = os.Remove(file.Name())
	return "", err
}

func cleanAIQuestions(dataDir string) {
	dir := filepath.Join(dataDir, "ai-agent")
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if questionFilename.MatchString(e.Name()) && e.Type().IsRegular() {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

func findAICommand(name string) (string, []string, error) {
	if name != "codex" && name != "claude" {
		return "", nil, errors.New("unknown CLI")
	}
	if path, err := exec.LookPath(name + ".exe"); err == nil {
		return path, nil, nil
	}
	// npm's Windows launcher is a command script. Invoke its JS entry point
	// with Node so that no argument ever goes through cmd.exe.
	if shim, err := exec.LookPath(name + ".cmd"); err == nil {
		module := filepath.Join(filepath.Dir(shim), "node_modules")
		entry := filepath.Join(module, "@openai", "codex", "bin", "codex.js")
		if name == "claude" {
			entry = filepath.Join(module, "@anthropic-ai", "claude-code", "cli.js")
		}
		if stat, err := os.Stat(entry); err == nil && stat.Mode().IsRegular() {
			node, err := exec.LookPath("node.exe")
			return node, []string{entry}, err
		}
	}
	return "", nil, fmt.Errorf("%s missing", name)
}

func aiConsole(program string, prefix []string, dir, filename string) *exec.Cmd {
	args := append([]string{program}, prefix...)
	args = append(args, "Read "+filename+" in the current directory and answer the question in Korean.")
	host := filepath.Join(os.Getenv("SystemRoot"), "System32", "conhost.exe")
	// Windows Terminal interprets semicolons even inside individual arguments.
	// Let conhost handle installation or workspace paths containing one.
	if wt, err := exec.LookPath("wt.exe"); err == nil && !strings.Contains(dir+strings.Join(args, ""), ";") {
		host = wt
		args = append([]string{"-w", "new", "new-tab", "-d", dir}, args...)
	}
	cmd := exec.Command(host, args...)
	cmd.Dir = dir
	return cmd
}

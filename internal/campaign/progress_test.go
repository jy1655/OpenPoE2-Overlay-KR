package campaign

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRewardsSkipTownsAndAreUnique(t *testing.T) {
	rewards := Rewards(Load())
	// Acts 1-4 have 26; 1.0 took the Interludes' rewards out and the notes of
	// Acts 5-6 name none yet.
	if len(rewards) < 26 {
		t.Fatalf("only %d rewards", len(rewards))
	}
	seen := map[string]bool{}
	for _, r := range rewards {
		if strings.Contains(r.Area, "_town") {
			t.Errorf("town reward %s", r.Key)
		}
		if seen[r.Key] {
			t.Errorf("duplicate key %s", r.Key)
		}
		seen[r.Key] = true
		a, _, ok := Find(r.Area)
		if !ok || a.Notes[r.Note].Kind != KindMust || NoteKey(a.ID, a.Notes[r.Note]) != r.Key {
			t.Errorf("reward %s does not point at its note", r.Key)
		}
	}
}

func TestProgressPersists(t *testing.T) {
	dir := t.TempDir()
	rewards := Rewards(Load())
	valid := func(k string) bool {
		for _, r := range rewards {
			if r.Key == k {
				return true
			}
		}
		return false
	}
	s := NewProgressStore(dir)
	if err := s.SetDone("  Blade  Queen ", rewards[0].Key, true, valid); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDone("Blade Queen", rewards[1].Key, true, valid); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDone("Blade Queen", rewards[1].Key, false, valid); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDone("Blade Queen", "G1_2#bogus", true, valid); err == nil {
		t.Error("unknown reward accepted")
	}
	if err := s.SetMemo("Blade Queen", rewards[0].Area, "  보스 전에 냉기 저항 확인\r\n두 번째 줄 "); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMemo("Blade Queen", "NoSuchArea", "x"); err == nil {
		t.Error("unknown area accepted")
	}
	if _, err := s.AddCharacter(strings.Repeat("가", MaxNameLen+1)); err == nil {
		t.Error("long name accepted")
	}
	if name, err := s.AddCharacter(" 수동 프로필 "); err != nil || name != "수동 프로필" {
		t.Fatalf("add: %q %v", name, err)
	}

	again := NewProgressStore(dir).Snapshot()
	if again.Selected != "수동 프로필" || len(again.Characters) != 2 {
		t.Fatalf("reloaded = %+v", again)
	}
	c := again.Get("Blade Queen")
	if c == nil || c.Count(rewards) != 1 || c.Memos[rewards[0].Area] != "보스 전에 냉기 저항 확인\n두 번째 줄" {
		t.Fatalf("character = %+v", c)
	}
	if !again.Get("수동 프로필").Manual || c.Manual {
		t.Error("manual flags wrong")
	}

	// An empty memo removes it; removing a character forgets it.
	s2 := NewProgressStore(dir)
	if err := s2.SetMemo("Blade Queen", rewards[0].Area, " "); err != nil {
		t.Fatal(err)
	}
	if err := s2.RemoveCharacter("수동 프로필"); err != nil {
		t.Fatal(err)
	}
	if err := s2.Select("nobody"); err == nil {
		t.Error("selected a missing character")
	}
	final := NewProgressStore(dir).Snapshot()
	if final.Selected != "" || len(final.Characters) != 1 || len(final.Get("Blade Queen").Memos) != 0 {
		t.Errorf("final = %+v", final)
	}
}

func TestProgressSurvivesBadFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data", "campaign_progress.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"characters":[null,{"name":""},{"name":"A"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	p := NewProgressStore(dir).Snapshot()
	if len(p.Characters) != 1 || p.Characters[0].Name != "A" {
		t.Fatalf("loaded = %+v", p.Characters)
	}
	// A character loaded without maps can still be marked.
	s := NewProgressStore(dir)
	if err := s.SetMemo("A", "G1_2", "memo"); err != nil {
		t.Fatal(err)
	}
}

func TestProgressKeepsAtMostMaxCharacters(t *testing.T) {
	s := NewProgressStore(t.TempDir())
	for i := 0; i < MaxCharacters+5; i++ {
		if _, err := s.AddCharacter("c" + strings.Repeat("x", i%10) + string(rune('A'+i%26)) + string(rune('a'+i/26))); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(s.Snapshot().Characters); n != MaxCharacters {
		t.Errorf("kept %d characters", n)
	}
}

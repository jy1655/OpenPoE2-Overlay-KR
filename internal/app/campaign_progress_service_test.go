package app

import (
	"testing"

	"poe2filter/internal/speedrun"
)

func TestCampaignProgressFollowsLogCharacter(t *testing.T) {
	dir := t.TempDir()
	s := &AppService{meta: Meta{DataDir: dir}, speedrun: speedrun.NewStore(dir)}
	s.initFeatures()
	s.speedrun.With(func(b *speedrun.Book) bool {
		b.Slice.Char = "LogHero"
		return true
	})

	v := s.campaignGuide.GetCampaignProgress()
	if v.Character != "LogHero" || !v.Following || v.Total == 0 || v.Done != 0 {
		t.Fatalf("view = %+v", v)
	}
	key := v.Rewards[0].Key
	if err := s.campaignGuide.SetCampaignRewardDone("LogHero", key, true); err != nil {
		t.Fatal(err)
	}
	if err := s.campaignGuide.SetCampaignRewardDone("LogHero", "nope", true); err == nil {
		t.Error("unknown reward accepted")
	}
	v = s.campaignGuide.GetCampaignProgress()
	if v.Done != 1 || v.Percent != 100/v.Total || len(v.DoneKeys) != 1 || v.DoneKeys[0] != key {
		t.Fatalf("after mark: %+v", v)
	}

	// A profile added by hand is shown until the log is followed again.
	if v, err := s.campaignGuide.AddCampaignCharacter("수동"); err != nil || v.Character != "수동" || v.Following || v.Done != 0 {
		t.Fatalf("manual: %+v %v", v, err)
	}
	if _, err := s.campaignGuide.SelectCampaignCharacter("stranger"); err == nil {
		t.Error("selected a character nobody named")
	}
	v, err := s.campaignGuide.SelectCampaignCharacter("")
	if err != nil || v.Character != "LogHero" || v.Done != 1 {
		t.Fatalf("follow log: %+v %v", v, err)
	}
	if len(v.Characters) != 2 {
		t.Errorf("characters = %+v", v.Characters)
	}
}

func TestFeedbackRedactorNamesCharacters(t *testing.T) {
	dir := t.TempDir()
	s := &AppService{meta: Meta{DataDir: dir}, speedrun: speedrun.NewStore(dir)}
	s.initFeatures()
	s.speedrun.With(func(b *speedrun.Book) bool {
		b.Runs = append(b.Runs, &speedrun.Run{ID: "1", Char: "RunHero"})
		return true
	})
	if _, err := s.campaignGuide.progress.AddCharacter("ProfileHero"); err != nil {
		t.Fatal(err)
	}
	out := s.feedbackRedactor().Redact("RunHero met ProfileHero")
	if out != "[이름] met [이름]" {
		t.Errorf("redacted = %q", out)
	}
}

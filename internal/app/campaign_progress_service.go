package app

import (
	"slices"
	"sync"

	"poe2filter/internal/campaign"
	"poe2filter/internal/speedrun"
)

// Personal campaign progress (tracker > campaign > 진행 기록): each
// character's checklist of the campaign's lasting rewards, a memo per area,
// and the share done shown in the campaign box. The character is the one
// the game's log names on its level-ups (as the speedrun reads it), or a
// profile added by hand. Kept in data\campaign_progress.json.

// CampaignCharacterView is one character of the picker.
type CampaignCharacterView struct {
	Name   string `json:"name"`
	Manual bool   `json:"manual"`
	Done   int    `json:"done"`
	// FromLog: the game's log named this character (it may have no
	// progress kept yet).
	FromLog bool `json:"fromLog"`
}

// CampaignProgressView is the progress of the character shown.
type CampaignProgressView struct {
	// Character is the character shown ("" when there is none yet);
	// Following tells that it is the log's character, not one picked.
	Character  string                  `json:"character"`
	Following  bool                    `json:"following"`
	LogChar    string                  `json:"logChar"`
	Characters []CampaignCharacterView `json:"characters"`
	Total      int                     `json:"total"`
	Done       int                     `json:"done"`
	Percent    int                     `json:"percent"`
	DoneKeys   []string                `json:"doneKeys"`
	Memos      map[string]string       `json:"memos"`
	// Rewards is the checklist: which note of which area each key marks.
	Rewards []campaign.Reward `json:"rewards"`
}

var campaignRewards = sync.OnceValue(func() []campaign.Reward { return campaign.Rewards(campaign.Load()) })

func campaignRewardKnown(key string) bool {
	return slices.ContainsFunc(campaignRewards(), func(r campaign.Reward) bool { return r.Key == key })
}

// logCharacters returns the character the log names now and every
// character with a kept run, the latest first.
func (s *CampaignService) logCharacters() (current string, all []string) {
	if s.speedrun == nil {
		return "", nil
	}
	s.speedrun.With(func(b *speedrun.Book) bool {
		current = b.Slice.Char
		if current == "" {
			if r, _ := b.Current(); r != nil {
				current = r.Char
			}
		}
		runs := slices.Clone(b.Runs)
		slices.SortFunc(runs, func(x, y *speedrun.Run) int { return y.LastAt().Compare(x.LastAt()) })
		for _, r := range runs {
			if r.Char != "" && !slices.Contains(all, r.Char) {
				all = append(all, r.Char)
			}
		}
		return false
	})
	if current != "" && !slices.Contains(all, current) {
		all = append([]string{current}, all...)
	}
	return current, all
}

// GetCampaignProgress returns the progress of the character shown.
func (s *CampaignService) GetCampaignProgress() CampaignProgressView {
	rewards := campaignRewards()
	p := s.progress.Snapshot()
	logChar, logChars := s.logCharacters()
	v := CampaignProgressView{LogChar: logChar, Total: len(rewards), Rewards: rewards, DoneKeys: []string{}, Memos: map[string]string{}}

	switch {
	case p.Selected != "" && p.Get(p.Selected) != nil:
		v.Character = p.Selected
	case logChar != "":
		v.Character, v.Following = logChar, true
	}

	// The picker: characters with progress, then those only the log named.
	for _, c := range p.Characters {
		v.Characters = append(v.Characters, CampaignCharacterView{
			Name: c.Name, Manual: c.Manual, Done: c.Count(rewards), FromLog: slices.Contains(logChars, c.Name),
		})
	}
	for _, name := range logChars {
		if p.Get(name) == nil {
			v.Characters = append(v.Characters, CampaignCharacterView{Name: name, FromLog: true})
		}
	}
	if v.Characters == nil {
		v.Characters = []CampaignCharacterView{}
	}

	if c := p.Get(v.Character); c != nil {
		for _, r := range rewards {
			if _, ok := c.Done[r.Key]; ok {
				v.DoneKeys = append(v.DoneKeys, r.Key)
			}
		}
		v.Done = len(v.DoneKeys)
		v.Memos = c.Memos
	}
	if v.Total > 0 {
		v.Percent = v.Done * 100 / v.Total
	}
	return v
}

func (s *CampaignService) campaignProgressChanged() {
	if s.eventsAvailable() {
		s.emit("campaign-progress", s.GetCampaignProgress())
	}
}

// SetCampaignRewardDone marks a reward done (or not) for a character.
func (s *CampaignService) SetCampaignRewardDone(character, key string, done bool) error {
	if err := s.progress.SetDone(character, key, done, campaignRewardKnown); err != nil {
		return err
	}
	s.campaignProgressChanged()
	return nil
}

// SetCampaignMemo keeps a character's memo for an area ("" removes it).
func (s *CampaignService) SetCampaignMemo(character, area, memo string) error {
	if err := s.progress.SetMemo(character, area, memo); err != nil {
		return err
	}
	s.campaignProgressChanged()
	return nil
}

// AddCampaignCharacter adds a character profile by hand and shows it.
func (s *CampaignService) AddCampaignCharacter(name string) (CampaignProgressView, error) {
	if _, err := s.progress.AddCharacter(name); err != nil {
		return CampaignProgressView{}, err
	}
	s.campaignProgressChanged()
	return s.GetCampaignProgress(), nil
}

// SelectCampaignCharacter shows a character's progress; "" follows the
// character the game's log names. A character only the log knows gets a
// profile so it can be picked.
func (s *CampaignService) SelectCampaignCharacter(name string) (CampaignProgressView, error) {
	if name != "" {
		if p := s.progress.Snapshot(); p.Get(name) == nil {
			_, all := s.logCharacters()
			if !slices.Contains(all, name) {
				return CampaignProgressView{}, campaign.ErrBadName
			}
			if err := s.progress.Touch(name); err != nil {
				return CampaignProgressView{}, err
			}
		}
	}
	if err := s.progress.Select(name); err != nil {
		return CampaignProgressView{}, err
	}
	s.campaignProgressChanged()
	return s.GetCampaignProgress(), nil
}

// RemoveCampaignCharacter forgets a character's progress and memos.
func (s *CampaignService) RemoveCampaignCharacter(name string) (CampaignProgressView, error) {
	if err := s.progress.RemoveCharacter(name); err != nil {
		return CampaignProgressView{}, err
	}
	s.campaignProgressChanged()
	return s.GetCampaignProgress(), nil
}

func (s *CampaignService) characterNames() []string {
	var names []string
	for _, c := range s.progress.Snapshot().Characters {
		names = append(names, c.Name)
	}
	return names
}

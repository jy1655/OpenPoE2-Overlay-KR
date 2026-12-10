package app

import (
	"context"
	"errors"
	"log"
	"time"

	"poe2filter/internal/notices"
)

// The main panel's notices and the "new" dots on menu entries. Notices
// come from docs/notices.json in this repository (internal/notices), at
// most every few hours, and are kept on disk so the panel shows them
// offline; what the player read and which new features they opened is kept
// in data\home_state.json. The panel never gets a URL to open: it names a
// notice, and its link is taken from the cached file, allowlisted again.

type HomeService struct {
	eventOutput
	notices  *notices.Store
	version  string
	openPage func(string) error
}

// HomeView is what the panel shows of the notices and new features.
type HomeView struct {
	Notices []notices.View `json:"notices"`
	// Unread counts the notices not read yet.
	Unread int `json:"unread"`
	// NewFeatures are the ids of the features that wear a "new" dot.
	NewFeatures []string `json:"newFeatures"`
}

func (s *HomeService) homeView() HomeView {
	v := HomeView{Notices: s.notices.Notices(time.Now(), s.version)}
	for _, n := range v.Notices {
		if !n.Read {
			v.Unread++
		}
	}
	v.NewFeatures = notices.NewFeatures(s.version, s.notices.Opened())
	return v
}

// GetHome returns the notices and the new features, and fetches the
// notices anew in the background when that is due.
func (s *HomeService) GetHome() HomeView {
	go s.refreshNotices(false)
	return s.homeView()
}

// RefreshNotices fetches the notices now and returns them.
func (s *HomeService) RefreshNotices() (HomeView, error) {
	err := s.refreshNotices(true)
	return s.homeView(), err
}

func (s *HomeService) refreshNotices(force bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	changed, err := s.notices.Refresh(ctx, time.Now(), force)
	if err != nil {
		log.Printf("notices: %v", err)
	}
	if changed {
		s.emitHome()
	}
	return err
}

func (s *HomeService) emitHome() {
	if s.eventsAvailable() {
		s.emit("home", s.homeView())
	}
}

// MarkNoticesRead marks notices read: their red dot goes.
func (s *HomeService) MarkNoticesRead(ids []string) error {
	if err := s.notices.MarkRead(ids...); err != nil {
		return err
	}
	s.emitHome()
	return nil
}

// MarkFeatureOpened takes the "new" dot off a feature once it is opened.
func (s *HomeService) MarkFeatureOpened(id string) error {
	if err := s.notices.MarkOpened(id); err != nil {
		return err
	}
	s.emitHome()
	return nil
}

// OpenNoticeLink opens a notice's link in the default browser.
func (s *HomeService) OpenNoticeLink(id string) error {
	for _, n := range s.notices.Notices(time.Now(), s.version) {
		if n.ID == id && n.Link != "" && notices.AllowedLink(n.Link) {
			return s.openPage(n.Link)
		}
	}
	return errors.New("notice has no link")
}

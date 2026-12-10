package app

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"poe2filter/internal/filter"
	"poe2filter/internal/guides"
)

func (s *AppService) saveFilterEdit(cfg filter.Config) error {
	for _, p := range s.Profiles() {
		if p.Active && p.Follow != nil {
			return errors.New("followed profile is read-only")
		}
	}
	if _, err := s.saveConfig(cfg); err != nil {
		return err
	}
	s.eng.Regenerate()
	return nil
}

func (s *AppService) ChangeQuickRule(rule filter.QuickRule, undo bool, groupName string) error {
	s.filterEditMu.Lock()
	defer s.filterEditMu.Unlock()
	cfg := s.eng.Config()
	if err := cfg.EditQuick(rule, undo, groupName); err != nil {
		return err
	}
	return s.saveFilterEdit(cfg)
}

func (s *AppService) PreviewBuildFilter() (*filter.BuildMatch, error) {
	path := s.GetOverlaySettings().PoBBuild
	if !filepath.IsAbs(path) {
		return nil, errors.New("select a PoB XML file")
	}
	raw, err := new(guides.Fetcher).LoadBuildXML(context.Background(), path)
	if err != nil {
		return nil, err
	}
	m, err := guides.FilterMatch(raw)
	if err == nil {
		m.Name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	return m, err
}

func (s *AppService) SetBuildFilter(m *filter.BuildMatch) error {
	s.filterEditMu.Lock()
	defer s.filterEditMu.Unlock()
	cfg := s.eng.Config()
	cfg.BuildMatch = m
	return s.saveFilterEdit(cfg)
}

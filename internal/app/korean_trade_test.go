package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"poe2filter/internal/edition"
	"poe2filter/internal/overlay"
	"poe2filter/internal/trade"
)

func TestKakaoPriceCheckUsesLocalBase(t *testing.T) {
	original := http.DefaultTransport
	http.DefaultTransport = thumbnailTransport(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodPost || !strings.Contains(req.URL.Path, "/search/") {
			return nil, fmt.Errorf("unneeded request to %s", req.URL.Path)
		}
		var body struct {
			Query struct{ Type, Name string }
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			return nil, err
		}
		want := "가시 팔보호구"
		if req.URL.Host == edition.International().Host() {
			want = "Spiked Bracers"
		}
		if body.Query.Type != want || body.Query.Name != "" {
			return nil, fmt.Errorf("type %q, name %q, want type %q only", body.Query.Type, body.Query.Name, want)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Request: req,
			Body: io.NopCloser(strings.NewReader(`{"id":"Search1","total":0,"result":[]}`))}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = original })

	s := newAppService(Meta{DataDir: t.TempDir()})
	item, err := overlay.ParseItem("아이템 종류: 장갑\n아이템 희귀도: 희귀\n지독한 손\n가시 팔보호구\n--------\n아이템 레벨: 83", overlay.Catalog{})
	if err != nil {
		t.Fatal(err)
	}
	query := trade.EvaluateRequest{League: "Standard", BaseType: item.BaseType, Rarity: item.Rarity, Lang: item.Lang}
	for _, ed := range []string{"kakao", "international"} {
		s.editions.Update(ed, "")
		if _, err := s.overlayClient.Evaluate(context.Background(), query); err != nil {
			t.Errorf("%s: %v", ed, err)
		}
	}
}

func TestObservedEditionChangesClientsOnce(t *testing.T) {
	settings := overlay.DefaultSettings()
	source := edition.NewSource(settings.GameEdition, "")
	s := &AppService{editions: source, settings: settingsStore{value: settings}, overlayClient: trade.NewInteractiveClient(source, "Standard", 1)}
	scanner := trade.NewClient(source, "Standard", 1)
	stash := s.overlayClient.PublicReader()
	if s.overlayClient.Edition().ID() != "kakao" {
		t.Fatal("fresh auto did not select Kakao")
	}
	if !s.applyEditionLocked("international") || s.applyEditionLocked("") {
		t.Fatal("expected one edition change")
	}
	if s.overlayClient.Edition().ID() != "international" || scanner.Edition().ID() != "international" || stash.Edition().ID() != "kakao" {
		t.Fatal("interactive and scanner clients should follow the source, while the stash reader stays pinned")
	}
}

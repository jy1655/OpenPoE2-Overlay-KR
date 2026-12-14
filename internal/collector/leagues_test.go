package collector

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchLeagues(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       []string
	}{
		{"result sarmalı", `{"result":[{"id":"Rise of the Abyssal","text":"Rise of the Abyssal"},
			{"id":"HC Rise of the Abyssal"},{"id":"Standard"},{"id":"Standard"}]}`,
			[]string{"Rise of the Abyssal", "HC Rise of the Abyssal", "Standard"}},
		{"çıplak dizi", `[{"id":"Standard"},{"text":"Hardcore"}]`, []string{"Standard", "Hardcore"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.body))
			}))
			defer srv.Close()
			got, err := fetchLeaguesFrom(context.Background(), srv.Client(), srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("got %v want %v", got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("got %v want %v", got, tc.want)
				}
			}
		})
	}
}

func TestFetchLeaguesEmptyIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"result":[]}`))
	}))
	defer srv.Close()
	if _, err := fetchLeaguesFrom(context.Background(), srv.Client(), srv.URL); err == nil {
		t.Fatal("boş liste hata olmalı")
	}
}

func TestAutoLeague(t *testing.T) {
	now := []string{"Forbidden Rites", "HC Forbidden Rites", "Runes of Aldur", "HC Runes of Aldur", "Standard", "Hardcore"}
	launch := append([]string{"Next League", "HC Next League"}, now...)
	ended := []string{"Runes of Aldur", "HC Runes of Aldur", "Standard", "Hardcore"}
	for _, tc := range []struct {
		name        string
		list, known []string
		prev, want  string
	}{
		{"ilk seçim listenin başı", now, nil, "", "Forbidden Rites"},
		{"aynı liste, değişmez", now, now, "Forbidden Rites", "Forbidden Rites"},
		{"lig ortası açılan event lig geçmez", now, []string{"Forbidden Rites", "HC Forbidden Rites", "Standard", "Hardcore"}, "Forbidden Rites", "Forbidden Rites"},
		{"bilinen event lig başa geçse de kalır", append([]string{"Runes of Aldur"}, now...), now, "Forbidden Rites", "Forbidden Rites"},
		{"yeni lig açılışı", launch, now, "Forbidden Rites", "Next League"},
		{"geçmiş yoksa yeni sayılmaz", launch, nil, "Forbidden Rites", "Forbidden Rites"},
		{"ended season with only an older event", ended, now, "Forbidden Rites", "Standard"},
		{"geçmiş yok, lig bitmiş: listenin başı", append([]string{"Next League"}, ended...), nil, "Forbidden Rites", "Next League"},
		{"lig bitti, sonra yenisi geldi", append([]string{"Next League"}, ended...), ended, "Forbidden Rites", "Next League"},
		{"first start between seasons", []string{"Standard", "Hardcore", "HC Foo", "Foo SSF", "Ruthless"}, nil, "", "Standard"},
		{"only Standard remains", []string{"Standard"}, nil, "Forbidden Rites", "Standard"},
		{"no softcore market", []string{"Hardcore"}, nil, "Forbidden Rites", "Forbidden Rites"},
		{"büyük/küçük harf", now, now, "forbidden rites", "forbidden rites"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := AutoLeague(tc.list, tc.known, tc.prev); got != tc.want {
				t.Errorf("AutoLeague = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAppLeague(t *testing.T) {
	now := []string{"Forbidden Rites", "HC Forbidden Rites", "Runes of Aldur", "Standard", "Hardcore"}
	ended := []string{"Runes of Aldur", "Standard", "Hardcore"}
	between := []string{"Standard", "Hardcore"}
	launch := []string{"Next League", "HC Next League", "Standard", "Hardcore"}
	for _, tc := range []struct {
		name        string
		list, known []string
		prev, want  string
	}{
		{"lig sürüyor, değişmez", now, now, "Forbidden Rites", "Forbidden Rites"},
		{"lig bitti, yenisi yok: Standard", between, now, "Forbidden Rites", "Standard"},
		{"lig bitti, eski event lig seçilmez: Standard", ended, now, "Forbidden Rites", "Standard"},
		{"Standard'dayken event lig seçilmez", ended, ended, "Standard", "Standard"},
		{"Standard'dayken yeni lig açılır", launch, between, "Standard", "Next League"},
		{"Standard'da kalır, liste aynı", between, between, "Standard", "Standard"},
		{"geçmiş yok, Standard'dan listenin başına", launch, nil, "Standard", "Next League"},
		{"geçmiş yok, aday yok: Standard", between, nil, "Forbidden Rites", "Standard"},
		{"hiç seçim yok, aday yok: Standard", between, nil, "", "Standard"},
		{"liste boş: önceki kalır", nil, nil, "Forbidden Rites", "Forbidden Rites"},
		{"Standard listede yoksa önceki kalır", []string{"Hardcore"}, now, "Forbidden Rites", "Forbidden Rites"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := AppLeague(tc.list, tc.known, tc.prev); got != tc.want {
				t.Errorf("AppLeague = %q, want %q", got, tc.want)
			}
		})
	}
}

// "HC" marks a hardcore league as a word anywhere in the name, not only in
// front: such a league listed first is passed over for the softcore one.
func TestHardcoreMarkAfterTheName(t *testing.T) {
	if MainLeagueCandidate("Foo HC") || !MainLeagueCandidate("Foo") || !MainLeagueCandidate("Archchemist") {
		t.Error("MainLeagueCandidate reads the HC mark wrongly")
	}
	if got := AutoLeague([]string{"Foo HC", "Foo", "Standard"}, nil, ""); got != "Foo" {
		t.Errorf("automatic league = %q", got)
	}
}

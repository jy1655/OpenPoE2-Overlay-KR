package collector

import (
	"context"
	"net/http"
	"testing"
)

// poe2scout answers "Invalid league." to a league name with its spaces taken
// out, unless that happens to be the short name it gave the league.
func TestScoutAsksForTheLeagueByItsName(t *testing.T) {
	var path string
	c := &http.Client{Transport: canned(func(r *http.Request) string {
		path = r.URL.EscapedPath()
		return `[{"Text":"Divine Orb","ApiId":"divine","CategoryApiId":"currency","CurrentPrice":31}]`
	})}
	got, divine, err := FetchScout(context.Background(), c, "Conquerors of Wraeclast")
	if err != nil || divine != 31 || len(got) != 1 {
		t.Fatalf("prices = %+v, divine = %v, err = %v", got, divine, err)
	}
	if want := "/poe2/Leagues/Conquerors%20of%20Wraeclast/Items"; path != want {
		t.Errorf("asked for %s, want %s", path, want)
	}
}

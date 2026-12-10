package overlay

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
	"unicode"
)

func TestKoreanStatsHost(t *testing.T) {
	if TradeHosts["ko"] != "poe.kakaogames.com" {
		t.Fatalf("Korean stats host = %s", TradeHosts["ko"])
	}
}

func TestKoreanStatsNetwork(t *testing.T) {
	if os.Getenv("OPENPOE2_NETWORK_TEST") != "1" {
		t.Skip("set OPENPOE2_NETWORK_TEST=1 to check the public stats API")
	}
	client := http.Client{Timeout: 20 * time.Second}
	res, err := client.Get("https://" + TradeHosts["ko"] + "/api/trade2/data/stats")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatal(res.Status)
	}
	var data struct {
		Result []struct{ Entries []struct{ ID, Text string } }
	}
	if err := json.NewDecoder(res.Body).Decode(&data); err != nil {
		t.Fatal(err)
	}
	for _, group := range data.Result {
		for _, stat := range group.Entries {
			if strings.HasPrefix(stat.ID, "explicit.") && strings.ContainsFunc(stat.Text, func(r rune) bool { return unicode.Is(unicode.Hangul, r) }) {
				return
			}
		}
	}
	t.Fatal("no Korean explicit stat text")
}

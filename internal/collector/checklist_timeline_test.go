package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// A league with more than 400 days of daily records: the timeline asks for
// 400 days, and poe2scout's "more" mark reaches the timeline as the notice
// that older records exist, also from the stored copy.
func TestTimelineOfALeagueLongerThan400Days(t *testing.T) {
	var asked []string
	client := &http.Client{Transport: marketTransport(func(r *http.Request) (*http.Response, error) {
		asked = append(asked, r.URL.String())
		var days []string
		end := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
		for i := 399; i >= 0; i-- {
			days = append(days, fmt.Sprintf(`{"Time":%q,"Close":%d,"Volume":5}`, end.AddDate(0, 0, -i).Format("2006-01-02"), 100+i%7))
		}
		more := strings.HasSuffix(r.URL.Path, "/Items/291/DailyStatsHistory")
		body := fmt.Sprintf(`{"DailyStats":[%s],"HasMore":%v}`, strings.Join(days, ","), more)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	long, err := FetchDailyStats(context.Background(), client, "Standard", 291)
	if err != nil || !long.More || len(long.Stats) != 400 {
		t.Fatalf("divine: more %v, %d days, %v", long.More, len(long.Stats), err)
	}
	if !strings.Contains(asked[0], "dayCount=400") {
		t.Fatalf("asked %s", asked[0])
	}
	short, err := FetchDailyStats(context.Background(), client, "Standard", 287)
	if err != nil || short.More {
		t.Fatalf("chaos: more %v, %v", short.More, err)
	}
	items := []MarketItem{{Key: "divine"}, {Key: "chaos"}}
	if tl := BuildTimeline(items, []DailyStats{short, short}, MarketHours{}); tl.HistoryTruncated {
		t.Fatal("a notice without older records")
	}
	raw, err := json.Marshal(long)
	if err != nil {
		t.Fatal(err)
	}
	var stored DailyStats
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	tl := BuildTimeline(items, []DailyStats{stored, short}, MarketHours{})
	if !tl.HistoryTruncated {
		t.Fatal("no notice of the older records")
	}
}

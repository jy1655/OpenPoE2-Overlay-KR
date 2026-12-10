package lootlog

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
	"time"
)

func TestWriteMapsCSV(t *testing.T) {
	kst := time.FixedZone("KST", 9*3600)
	exp, gold := int64(1234567), int64(-50)
	maps := []Map{
		// Newest first, as Maps returns them.
		{At: time.Date(2026, 12, 10, 14, 5, 0, 0, time.UTC), AreaID: "MapCrypt_NoBoss", Level: 79, ValueEx: 12.5, Secs: 3725, Runs: []Run{{}, {}}},
		{At: time.Date(2026, 12, 10, 13, 0, 0, 0, time.UTC), AreaID: "MapAlpineRidge", Level: 75, ValueEx: 300, Exp: &exp, Gold: &gold, Secs: 245, Runs: []Run{{}}},
	}
	names := map[string]string{"MapAlpineRidge": "고산지대 산등성이"}
	var buf bytes.Buffer
	if err := WriteMapsCSV(&buf, maps, func(id string) string { return names[id] }, 150, kst, true); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.HasPrefix(out, "\uFEFF날짜,") {
		t.Fatalf("no BOM and Korean header: %q", out[:min(len(out), 20)])
	}
	if !strings.Contains(out, "\r\n") {
		t.Fatal("lines do not end in CRLF")
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(out, "\uFEFF"))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"날짜", "시각", "맵", "맵 레벨", "소요 시간", "소요 시간(초)", "획득 가치(엑잘티드 오브)", "획득 가치(신성한 오브)", "경험치", "골드", "인벤토리 판독 횟수"},
		{"2026-12-10", "22:00", "고산지대 산등성이", "75", "4:05", "245", "300.00", "2.000", "1234567", "-50", "1"},
		{"2026-12-10", "23:05", "MapCrypt_NoBoss", "79", "1:02:05", "3725", "12.50", "0.083", "", "", "2"},
	}
	if len(rows) != len(want) {
		t.Fatalf("rows = %q", rows)
	}
	for i := range want {
		if strings.Join(rows[i], "|") != strings.Join(want[i], "|") {
			t.Errorf("row %d = %q, want %q", i, rows[i], want[i])
		}
	}
}

func TestWriteMapsCSVEnglishWithoutDivineRate(t *testing.T) {
	var buf bytes.Buffer
	maps := []Map{{At: time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC), AreaID: "Map, \"Odd\"", ValueEx: 1}}
	if err := WriteMapsCSV(&buf, maps, nil, 0, time.UTC, false); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(buf.String(), "\uFEFF"))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if rows[0][0] != "Date" || rows[1][2] != "Map, \"Odd\"" || rows[1][7] != "" || rows[1][3] != "" {
		t.Fatalf("rows = %q", rows)
	}
}

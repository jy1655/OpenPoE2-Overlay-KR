package lootlog

import (
	"encoding/csv"
	"fmt"
	"io"
	"slices"
	"strconv"
	"time"
)

// The maps can be written as a CSV file for a spreadsheet, one map a row,
// as Exile UI's map tracker exports its log
// (https://github.com/Lailloken/Exile-UI, MIT). The file starts with a
// UTF-8 byte order mark so Excel reads Korean names right, and its lines
// end in CRLF.

// csvHeaders are the columns, in Korean and English.
var csvHeaders = map[bool][]string{
	true:  {"날짜", "시각", "맵", "맵 레벨", "소요 시간", "소요 시간(초)", "획득 가치(엑잘티드 오브)", "획득 가치(신성한 오브)", "경험치", "골드", "인벤토리 판독 횟수"},
	false: {"Date", "Time", "Map", "Map level", "Duration", "Duration (s)", "Loot value (Exalted Orb)", "Loot value (Divine Orb)", "Experience", "Gold", "Inventory reads"},
}

// WriteMapsCSV writes maps, oldest first, with each map's name from name
// (its area id when name gives ""), times in loc and the loot's worth in
// Divine Orbs at divineEx Exalted each (left empty when unknown). Korean
// picks the Korean headers.
func WriteMapsCSV(w io.Writer, maps []Map, name func(areaID string) string, divineEx float64, loc *time.Location, korean bool) error {
	if loc == nil {
		loc = time.Local
	}
	if _, err := io.WriteString(w, "\uFEFF"); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	cw.UseCRLF = true
	if err := cw.Write(csvHeaders[korean]); err != nil {
		return err
	}
	list := slices.Clone(maps)
	slices.SortStableFunc(list, func(a, b Map) int { return a.At.Compare(b.At) })
	for _, m := range list {
		at := m.At.In(loc)
		title := ""
		if name != nil {
			title = name(m.AreaID)
		}
		if title == "" {
			title = m.AreaID
		}
		row := []string{
			at.Format("2006-01-02"), at.Format("15:04"), title, intOrEmpty(m.Level),
			duration(m.Secs), intOrEmpty(m.Secs),
			number(m.ValueEx, 2), "",
			int64OrEmpty(m.Exp), int64OrEmpty(m.Gold), strconv.Itoa(len(m.Runs)),
		}
		if divineEx > 0 {
			row[7] = number(m.ValueEx/divineEx, 3)
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func intOrEmpty(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func int64OrEmpty(n *int64) string {
	if n == nil {
		return ""
	}
	return strconv.FormatInt(*n, 10)
}

func number(v float64, places int) string {
	return strconv.FormatFloat(v, 'f', places, 64)
}

// duration writes seconds as h:mm:ss or m:ss ("" when unknown).
func duration(secs int) string {
	if secs <= 0 {
		return ""
	}
	h, m, s := secs/3600, secs/60%60, secs%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}

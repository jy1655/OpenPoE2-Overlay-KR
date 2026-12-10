package datapack

import (
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const versionPattern = `([0-9]{1,5})\.([0-9]{1,5})\.([0-9]{1,5})([a-z]?)`

var validVersion = regexp.MustCompile("^" + versionPattern + "$")
var clientVersion = regexp.MustCompile(`(?im)^(?:(?:[0-9/:.A-F -]+ )?\[(?:INFO|DEBUG|NOTICE) Client [0-9]+\] )?(?:\[Client\] )?(?:Client version|Patch(?: version)?)\s*[:= ]\s*v?(` + versionPattern + `)(?:[ \t\r]|$)`)

func LogVersion(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return ""
	}
	start := max(0, st.Size()-3*1024*1024)
	raw, err := io.ReadAll(io.NewSectionReader(f, start, st.Size()-start))
	if err != nil {
		return ""
	}
	lines := string(raw)
	if start > 0 {
		_, lines, _ = strings.Cut(lines, "\n")
	}
	matches := clientVersion.FindAllStringSubmatch(lines, -1)
	if len(matches) == 0 {
		return ""
	}
	return strings.ToLower(matches[len(matches)-1][1])
}
func compareVersion(a, b string) int {
	components := func(v string) []int {
		m := validVersion.FindStringSubmatch(v)
		if m == nil {
			return nil
		}
		out := make([]int, 4)
		for i := 0; i < 3; i++ {
			out[i], _ = strconv.Atoi(m[i+1])
		}
		if m[4] != "" {
			out[3] = int(m[4][0])
		}
		return out
	}
	return slices.Compare(components(a), components(b))
}
func Newest(versions ...string) string {
	latest := ""
	for _, v := range versions {
		for _, part := range strings.Split(v, "~") {
			if compareVersion(part, latest) > 0 {
				latest = part
			}
		}
	}
	return latest
}
func Stale(sets []Dataset, game string, patchDate int64) []string {
	cutoff := ""
	if patchDate > 0 {
		cutoff = time.UnixMilli(patchDate).UTC().Format(time.DateOnly)
	}
	var out []string
	for _, s := range sets {
		if compareVersion(game, s.Game) > 0 || cutoff > s.Built {
			out = append(out, s.ID)
		}
	}
	return out
}

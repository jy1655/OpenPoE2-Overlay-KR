package guides

import (
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"poe2filter/internal/datapack"
)

//go:embed atlas_nodes.json
var atlasData []byte
var atlasNodes = sync.OnceValue(func() map[int][][2]string {
	var nodes map[int][][2]string
	if err := datapack.Decode("internal/guides/atlas_nodes.json", atlasData, &nodes); err != nil {
		panic(err)
	}
	return nodes
})

type AtlasEffect struct {
	EN string `json:"en"`
	KO string `json:"ko"`
}

var number = regexp.MustCompile(`-?\d+(?:\.\d+)?`)
var errTree = errors.New("invalid or unsupported atlas tree")

// AtlasEffects accepts the PoE2DB planner's URL or its base64url payload.
// The atlas planner uses v6 with two empty extension/mastery sections.
func (s *Service) AtlasEffects(input string) ([]AtlasEffect, error) {
	code := strings.TrimSpace(input)
	if list, ok := strings.CutPrefix(code, "nodes:"); ok {
		var ids []int
		for _, part := range strings.Split(list, ",") {
			id, err := strconv.Atoi(strings.TrimSpace(part))
			if err != nil {
				return nil, errTree
			}
			ids = append(ids, id)
		}
		return sumAtlas(ids)
	}
	if strings.Contains(code, "://") {
		u, err := url.Parse(code)
		if err != nil || !strings.EqualFold(u.Host, "poe2db.tw") || u.Scheme != "https" {
			return nil, errTree
		}
		path := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(path) < 2 || path[len(path)-2] != "atlas-skill-tree" {
			return nil, errTree
		}
		code = path[len(path)-1]
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(code, "="))
	if err != nil || len(raw) < 9 || binary.BigEndian.Uint32(raw) != 6 || raw[4] != 0 || raw[5] != 0 {
		return nil, errTree
	}
	n := int(raw[6])
	if len(raw) != 9+2*n || raw[len(raw)-2] != 0 || raw[len(raw)-1] != 0 {
		return nil, errTree
	}
	ids := make([]int, n)
	for i := range ids {
		ids[i] = int(binary.BigEndian.Uint16(raw[7+i*2:]))
	}
	return sumAtlas(ids)
}

func sumAtlas(ids []int) ([]AtlasEffect, error) {
	type total struct {
		value    float64
		count    int
		additive bool
	}
	sums := map[[2]string]total{}
	seen := map[int]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		lines, ok := atlasNodes()[id]
		if !ok {
			return nil, fmt.Errorf("%w (%d)", errTree, id)
		}
		for _, line := range lines {
			en, ko := number.FindAllString(line[0], -1), number.FindAllString(line[1], -1)
			// Effects with thresholds or multiple rolls retain their original wording.
			additive := len(en) == 1 && len(ko) == 1 && en[0] == ko[0] && (strings.Contains(line[0], "%") || strings.Contains(line[0], "additional"))
			key := line
			if additive {
				for i := range key {
					key[i] = number.ReplaceAllString(key[i], "#")
				}
			}
			t := sums[key]
			t.additive = additive
			t.count++
			if additive {
				v, _ := strconv.ParseFloat(en[0], 64)
				t.value += v
			}
			sums[key] = t
		}
	}
	out := make([]AtlasEffect, 0, len(sums))
	for key, t := range sums {
		for i := range key {
			if t.additive {
				key[i] = strings.Replace(key[i], "#", strconv.FormatFloat(t.value, 'f', -1, 64), 1)
			} else if t.count > 1 {
				key[i] += fmt.Sprintf(" ×%d", t.count)
			}
		}
		out = append(out, AtlasEffect{key[0], key[1]})
	}
	slices.SortFunc(out, func(a, b AtlasEffect) int { return strings.Compare(a.EN, b.EN) })
	return out, nil
}

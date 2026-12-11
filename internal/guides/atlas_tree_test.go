package guides

import (
	"encoding/base64"
	"strings"
	"testing"
)

// Nodes 13563 and 13784 of the 1.0 atlas tree each give 10% to the same effect.
func TestAtlasBuildAndPlanner(t *testing.T) {
	code := base64.RawURLEncoding.EncodeToString([]byte{0, 0, 0, 6, 0, 0, 2, 0x34, 0xfb, 0x35, 0xd8, 0, 0})
	url := "https://poe2db.tw/kr/atlas-skill-tree/" + code
	for _, input := range []string{url, code, "nodes:13563,13784,13563"} {
		got, err := (&Service{}).AtlasEffects(input)
		if err != nil || len(got) != 1 || got[0].KO != "심연이 심연 지하로 이어질 확률 20% 증가" {
			t.Fatal(input, got, err)
		}
	}
	for _, bad := range []string{"nodes:999999", code[:8], strings.Replace(url, "atlas-", "passive-", 1)} {
		if _, err := (&Service{}).AtlasEffects(bad); err == nil {
			t.Fatal(bad)
		}
	}
	for _, sample := range []struct{ xml, want string }{
		{"<Tree><Spec nodes='13563'/></Tree>", ""},
		{"<AtlasTree activeSpec='2'><Spec id='1' nodes='10989'/><Spec id='2' nodes='13563,13784'/></AtlasTree>", "nodes:13563,13784"},
		{"<Tree><Spec><URL>" + url + "</URL></Spec></Tree>", url},
		{"<Notes>Atlas: " + url + "</Notes>", url},
	} {
		b, err := ParseBuild([]byte("<PathOfBuilding2>"+sample.xml+"</PathOfBuilding2>"), nil)
		if err != nil || b.AtlasInput != sample.want {
			t.Fatal(b, err)
		}
	}
}

func TestModifierAndPatchReferenceNames(t *testing.T) {
	if m := modifierPattern("+47 to maximum Life"); m.KO != "생명력 최대치 #" || m.EN != "# to maximum Life" {
		t.Fatal(m)
	}
	refs := guideMatcher(nil, nil).Find("호방한 공물 및 부재 목걸이 변경")
	if len(refs) != 2 || refs[0].Kind != "passive" || refs[1].Kind != "item" {
		t.Fatal(refs)
	}
}

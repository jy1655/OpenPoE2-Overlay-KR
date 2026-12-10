package speedrun

import (
	"os"
	"path/filepath"
	"testing"
)

func TestKakaoSystemMessages(t *testing.T) {
	for _, c := range []struct {
		text string
		kind lineKind
	}{
		{"NAME 님이 지역에 들어왔습니다.", lineOther},
		{"NAME 님이 지역에서 나갔습니다.", lineOther},
		{"NAME 님이 사망했습니다.", lineSlain},
		{"NAME(젬링 리저네어) 님이 80레벨이 되었습니다.", lineLevel},
	} {
		got, ok := parseLine("2026/12/10 01:23:45 [INFO Client 10328] : " + c.text)
		if !ok || got.kind != c.kind || got.name != "NAME" || (got.kind == lineLevel && (got.level != 80 || got.class != "젬링 리저네어")) {
			t.Errorf("%q: %+v", c.text, got)
		}
	}
}

func TestSpeedrunReadsRecentTail(t *testing.T) {
	path := filepath.Join(t.TempDir(), "KakaoClient.txt")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString("2026/12/10 01:23:45 [INFO Client 10328] : Old has joined the area.\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(9<<20, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("\n2026/12/10 01:23:45 [INFO Client 10328] : New has joined the area.\n"); err != nil {
		t.Fatal(err)
	}
	var book Book
	if _, err := book.Read(path); err != nil {
		t.Fatal(err)
	}
	if book.isOther("Old") || !book.isOther("New") {
		t.Fatalf("read names %v", book.Others)
	}
}

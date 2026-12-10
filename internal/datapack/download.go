package datapack

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"poe2filter/internal/useragent"
)

const repo = "https://github.com/jy1655/OpenPoE2-Overlay-KR"

var updateMu sync.Mutex

func fetch(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", useragent.Value())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("download exceeds size limit")
	}
	return b, err
}

func Check(ctx context.Context, dir string) (pending string, err error) {
	updateMu.Lock()
	defer updateMu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	latest := ""
	for page := 1; ; page++ {
		url := fmt.Sprintf("https://api.github.com/repos/jy1655/OpenPoE2-Overlay-KR/releases?per_page=100&page=%d", page)
		data, e := fetch(ctx, url, 16<<20)
		if e != nil {
			return "", e
		}
		var releases []struct {
			Tag   string `json:"tag_name"`
			Draft bool
		}
		if e = json.Unmarshal(data, &releases); e != nil {
			return "", e
		}
		for _, r := range releases {
			if !r.Draft && tagRE.MatchString(r.Tag) && r.Tag > latest {
				latest = r.Tag
			}
		}
		if len(releases) < 100 {
			break
		}
	}
	if latest <= active.id {
		return "", nil
	}
	folder := filepath.Join(dir, "data-packs")
	if _, err := readSnapshot(folder, latest); err == nil {
		return latest, nil
	}
	url := repo + "/releases/download/" + latest + "/OpenPoE2-Overlay-KR-data.zip"
	sig, err := fetch(ctx, url+".sig", 128)
	if err != nil {
		return "", err
	}
	data, err := fetch(ctx, url, maxZip)
	if err != nil {
		return "", err
	}
	if _, err = verify(latest, data, sig); err != nil {
		return "", err
	}
	if err = os.MkdirAll(folder, 0700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(folder, ".pending-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(append(bytes.TrimSpace(sig), '\n'))
	if err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	return latest, os.Rename(f.Name(), filepath.Join(folder, latest+".pack"))
}

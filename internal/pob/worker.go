// Package pob compares equipment in an isolated Path of Building worker.
package pob

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

type Request struct {
	Item string `json:"item"`
}
type Stats struct {
	DPS             float64 `json:"DPS"`
	Life            float64 `json:"Life"`
	EnergyShield    float64 `json:"EnergyShield"`
	FireResist      float64 `json:"FireResist"`
	ColdResist      float64 `json:"ColdResist"`
	LightningResist float64 `json:"LightningResist"`
	ChaosResist     float64 `json:"ChaosResist"`
}

type Slot struct {
	Name   string `json:"name"`
	Before Stats  `json:"before"`
	After  Stats  `json:"after"`
}
type Result struct {
	BuildName string   `json:"buildName"`
	MainSkill string   `json:"mainSkill"`
	Slots     []Slot   `json:"slots"`
	Warnings  []string `json:"warnings"`
}
type reply struct {
	Result *Result `json:"result,omitempty"`
	Error  string  `json:"error,omitempty"`
}

func serve(in io.Reader, out io.Writer, compare func(string) (*Result, error)) error {
	scan := bufio.NewScanner(in)
	scan.Buffer(make([]byte, 4096), 4<<20)
	enc := json.NewEncoder(out)
	for scan.Scan() {
		var req Request
		var res reply
		err := json.Unmarshal(scan.Bytes(), &req)
		if err == nil && strings.TrimSpace(req.Item) == "" {
			err = fmt.Errorf("empty item")
		}
		if err == nil {
			res.Result, err = compare(req.Item)
		}
		if err != nil {
			res.Error = err.Error()
		}
		if err := enc.Encode(res); err != nil {
			return err
		}
	}
	return scan.Err()
}

// slotLayout contains visible, enabled slots from the saved build.
type slotLayout struct {
	ActiveSet int
	Slots     []struct {
		Name      string
		WeaponSet int
	}
}

func (l slotLayout) candidates() []string {
	names := []string{}
	for _, slot := range l.Slots {
		if slot.WeaponSet != 0 && slot.WeaponSet != l.ActiveSet {
			continue
		}
		if strings.HasPrefix(slot.Name, "Ring ") && slot.Name != "Ring 1" && slot.Name != "Ring 2" && !strings.Contains(slot.Name, "Socket") {
			continue
		}
		names = append(names, slot.Name)
	}
	sort.Strings(names)
	return names
}

func loadBuild(h *host, path string) (string, error) {
	xml, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	raw, err := h.invoke("openBuild", string(xml), name)
	if err != nil {
		return "", err
	}
	var layout slotLayout
	if err = json.Unmarshal([]byte(raw), &layout); err != nil {
		return "", err
	}
	candidates, err := json.Marshal(layout.candidates())
	return string(candidates), err
}

func Worker(buildPath string, in io.Reader, out io.Writer) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, err := newHost()
	if err != nil {
		return json.NewEncoder(out).Encode(reply{Error: err.Error()})
	}
	defer h.close()
	candidates, err := loadBuild(h, buildPath)
	if err != nil {
		return json.NewEncoder(out).Encode(reply{Error: err.Error()})
	}
	changelog, _ := os.ReadFile("changelog.txt")
	versionMismatch := !strings.HasPrefix(string(changelog), "VERSION[0.24.0]")
	return serve(in, out, func(item string) (*Result, error) {
		raw, err := h.invoke("compare", item, candidates)
		if err != nil {
			return nil, err
		}
		var result Result
		if err = json.Unmarshal([]byte(raw), &result); err != nil {
			return nil, err
		}
		if versionMismatch {
			result.Warnings = append(result.Warnings, "version")
		}
		return &result, nil
	})
}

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
	Planner bool   `json:"planner,omitempty"`
	Item    string `json:"item"`
	Skill   string `json:"skill"`
}
type Stats struct {
	Mana            float64 `json:"Mana"`
	Spirit          float64 `json:"Spirit"`
	Armour          float64 `json:"Armour"`
	Evasion         float64 `json:"Evasion"`
	MovementSpeed   float64 `json:"MovementSpeed"`
	DPS             float64 `json:"DPS"`
	Life            float64 `json:"Life"`
	EnergyShield    float64 `json:"EnergyShield"`
	FireResist      float64 `json:"FireResist"`
	ColdResist      float64 `json:"ColdResist"`
	LightningResist float64 `json:"LightningResist"`
	ChaosResist     float64 `json:"ChaosResist"`
}

type Skill struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Label  string `json:"label"`
	Group  int    `json:"group"`
	Active int    `json:"active"`
}

type ItemMod struct {
	Type    string `json:"type"`
	Text    string `json:"text"`
	Display string `json:"display,omitempty"`
}

type ItemDetail struct {
	Name        string    `json:"name"`
	BaseType    string    `json:"baseType"`
	DisplayName string    `json:"displayName,omitempty"`
	DisplayBase string    `json:"displayBase,omitempty"`
	Rarity      string    `json:"rarity"`
	ItemLevel   int       `json:"itemLevel"`
	Mods        []ItemMod `json:"mods"`
}

type Slot struct {
	Equipped *ItemDetail `json:"equipped,omitempty"`
	Name     string      `json:"name"`
	Before   Stats       `json:"before"`
	After    Stats       `json:"after"`
}
type Result struct {
	Hovered       *ItemDetail `json:"hovered,omitempty"`
	Planner       string      `json:"planner,omitempty"`
	ItemClass     string      `json:"itemClass"`
	Skills        []Skill     `json:"skills"`
	SelectedSkill string      `json:"selectedSkill"`
	BuildName     string      `json:"buildName"`
	MainSkill     string      `json:"mainSkill"`
	Slots         []Slot      `json:"slots"`
	Warnings      []string    `json:"warnings"`
}
type reply struct {
	Result *Result `json:"result,omitempty"`
	Error  string  `json:"error,omitempty"`
}

func serve(in io.Reader, out io.Writer, compare func(Request) (*Result, error)) error {
	scan := bufio.NewScanner(in)
	scan.Buffer(make([]byte, 4096), 4<<20)
	enc := json.NewEncoder(out)
	for scan.Scan() {
		var req Request
		var res reply
		err := json.Unmarshal(scan.Bytes(), &req)
		if err == nil && !req.Planner && strings.TrimSpace(req.Item) == "" {
			err = fmt.Errorf("empty item")
		}
		if err == nil {
			res.Result, err = compare(req)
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

// TestedVersion is the Path of Building release the headless files were
// checked against; another one gets a warning beside the comparison.
const TestedVersion = "0.25.0"

// slotLayout contains visible, enabled slots from the saved build.
type slotLayout struct {
	Skills       []Skill
	DefaultSkill string
	ActiveSet    int
	Slots        []struct {
		Name      string
		WeaponSet int
	}
}

func (l slotLayout) candidates() []string {
	var preferred, other []string
	for _, slot := range l.Slots {
		if strings.HasPrefix(slot.Name, "Ring ") && slot.Name != "Ring 1" && slot.Name != "Ring 2" && !strings.Contains(slot.Name, "Socket") {
			continue
		}
		if slot.WeaponSet != 0 && slot.WeaponSet != l.ActiveSet {
			other = append(other, slot.Name)
		} else {
			preferred = append(preferred, slot.Name)
		}
	}
	sort.Strings(preferred)
	sort.Strings(other)
	return append(preferred, other...)
}

func (l slotLayout) selectSkill(id string) Skill {
	var fallback Skill
	for _, skill := range l.Skills {
		if skill.ID == id {
			return skill
		}
		if skill.ID == l.DefaultSkill {
			fallback = skill
		}
	}
	return fallback
}

func loadBuild(h *host, path string) (slotLayout, error) {
	xml, err := os.ReadFile(path)
	if err != nil {
		return slotLayout{}, err
	}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	raw, err := h.invoke("openBuild", string(xml), name)
	if err != nil {
		return slotLayout{}, err
	}
	var layout slotLayout
	if err = json.Unmarshal([]byte(raw), &layout); err != nil {
		return slotLayout{}, err
	}
	return layout, nil
}

func Worker(buildPath string, in io.Reader, out io.Writer) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	h, err := newHost()
	if err != nil {
		return json.NewEncoder(out).Encode(reply{Error: err.Error()})
	}
	defer h.close()
	layout, err := loadBuild(h, buildPath)
	if err != nil {
		return json.NewEncoder(out).Encode(reply{Error: err.Error()})
	}
	changelog, _ := os.ReadFile("changelog.txt")
	versionMismatch := !strings.HasPrefix(string(changelog), "VERSION["+TestedVersion+"]")
	candidates, err := json.Marshal(layout.candidates())
	if err != nil {
		return err
	}
	return serve(in, out, func(req Request) (*Result, error) {
		if req.Planner {
			raw, err := h.invoke("exportPlanner")
			if err != nil {
				return nil, err
			}
			if !json.Valid([]byte(raw)) {
				return nil, fmt.Errorf("invalid planner export")
			}
			return &Result{Planner: raw}, nil
		}
		skill := layout.selectSkill(req.Skill)
		raw, err := h.invoke("compare", req.Item, string(candidates), fmt.Sprint(skill.Group), fmt.Sprint(skill.Active))
		if err != nil {
			return nil, err
		}
		var result Result
		if err = json.Unmarshal([]byte(raw), &result); err != nil {
			return nil, err
		}
		result.Skills, result.SelectedSkill = layout.Skills, skill.ID
		if versionMismatch {
			result.Warnings = append(result.Warnings, "version")
		}
		return &result, nil
	})
}

package invscan

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// staticIcons builds the icon list as the app does: INVSCAN_STATIC is a
// trade_static.json, INVSCAN_ICONDIR the app's icon cache.
func staticIcons(t *testing.T) []Icon {
	raw, err := os.ReadFile(os.Getenv("INVSCAN_STATIC"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Result []struct {
			ID      string `json:"id"`
			Entries []struct {
				ID, Text, Image string
			} `json:"entries"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var order []string
	by := map[string][]Entry{}
	seen := map[string]bool{}
	for _, g := range doc.Result {
		if !InScope(g.ID) {
			continue
		}
		for _, e := range g.Entries {
			if e.ID == "" || e.Image == "" || seen[e.ID] {
				continue
			}
			seen[e.ID] = true
			u := e.Image
			if strings.HasPrefix(u, "/") {
				u = "https://web.poecdn.com" + u
			}
			if _, ok := by[u]; !ok {
				order = append(order, u)
			}
			by[u] = append(by[u], Entry{ID: e.ID, Name: e.Text, Group: g.ID})
		}
	}
	var out []Icon
	for _, u := range order {
		f, err := os.Open(filepath.Join(os.Getenv("INVSCAN_ICONDIR"), iconKey(u)+".png"))
		if err != nil {
			continue
		}
		img, _, err := image.Decode(f)
		f.Close()
		if err != nil {
			continue
		}
		out = append(out, Icon{Key: iconKey(u), Entries: by[u], Image: img})
	}
	return out
}

// TestLocalProbe reads INVSCAN_SHOT with the grid guessed at INVSCAN_GUESS
// ("x,y,cell"; the usual place when unset) and tells what Shown sees.
func TestLocalProbe(t *testing.T) {
	if os.Getenv("INVSCAN_PROBE") == "" {
		t.Skip("INVSCAN_PROBE not set")
	}
	f, err := os.Open(os.Getenv("INVSCAN_SHOT"))
	if err != nil {
		t.Fatal(err)
	}
	src, _, err := image.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	b := src.Bounds()
	pic := FromImage(src, b)
	guess := InventoryGuess(b.Dx(), b.Dy())
	if s := os.Getenv("INVSCAN_GUESS"); s != "" {
		fmt.Sscanf(s, "%f,%f,%f", &guess.X, &guess.Y, &guess.Cell)
	}
	g := Align(pic, guess)
	if s := os.Getenv("INVSCAN_SHIFT"); s != "" {
		var dx, dy float64
		fmt.Sscanf(s, "%f,%f", &dx, &dy)
		g.X, g.Y = g.X+dx*g.Cell, g.Y+dy*g.Cell
	}
	t.Logf("guess %+v\ngrid  %+v\nShown %v", guess, g, Shown(pic, g))
	for r := 0; r < g.Rows; r++ {
		line := ""
		for c := 0; c < g.Cols; c++ {
			cell := g.Rect(c, r)
			ch := "?"
			if Empty(pic.crop(cell)) {
				ch = "."
				if c > 0 && !gridLine(pic, g, c, r) {
					ch = ","
				}
			} else {
				s := max(2, cell.Dx()*12/100)
				tr := image.Rect(cell.Max.X-2*s, cell.Min.Y+s/2, cell.Max.X-s/2, cell.Min.Y+2*s)
				bl := image.Rect(cell.Min.X+s/2, cell.Max.Y-2*s, cell.Min.X+2*s, cell.Max.Y-s/2)
				if blueGround(pic, tr) || blueGround(pic, bl) {
					ch = "#"
				}
			}
			line += ch
		}
		t.Log(line)
	}
	for r := 0; r < g.Rows; r++ {
		line := ""
		for c := 0; c < g.Cols; c++ {
			cell := g.Rect(c, r)
			if Empty(pic.crop(cell)) {
				line += "  .. "
				continue
			}
			n, k := 0, 0
			for y := cell.Min.Y; y < cell.Max.Y; y++ {
				for x := cell.Min.X; x < cell.Max.X; x++ {
					i := (y*pic.W + x) * 3
					red, green, blue := pic.Pix[i], pic.Pix[i+1], pic.Pix[i+2]
					n++
					if blue-red > 8 && max(red, green, blue) < 70 && red < 40 {
						k++
					}
				}
			}
			line += fmt.Sprintf(" %3d ", 100*k/n)
		}
		t.Log(line)
	}
	if os.Getenv("INVSCAN_STATIC") == "" {
		return
	}
	icons := staticIcons(t)
	// INVSCAN_RANK is "row,col": that cell against every icon on its own
	// (each gets the full-size pass), the closest first.
	if s := os.Getenv("INVSCAN_RANK"); s != "" {
		var row, col int
		fmt.Sscanf(s, "%d,%d", &row, &col)
		cut := pic.crop(g.Padded(col, row, Pad(g.Cell)))
		type rank struct {
			name                 string
			shape, color, around float64
		}
		ranks := make([]rank, len(icons))
		parallel(len(icons), func(i int) {
			res := NewMatcher(icons[i:i+1], int(g.Cell+0.5)).Classify(cut)
			ranks[i] = rank{icons[i].Entries[0].Name, res.Score, res.Color, res.Around}
		})
		sort.Slice(ranks, func(a, b int) bool { return ranks[a].shape > ranks[b].shape })
		for _, r := range ranks[:min(12, len(ranks))] {
			t.Logf("r%d c%d  %-34s shape %.3f color %.3f total %.3f around %.3f", row, col, r.name, r.shape, r.color, r.shape+colorWeight*r.color, r.around)
		}
		return
	}
	m := NewMatcher(icons, int(g.Cell+0.5))
	for _, c := range m.ReadGrid(pic, g) {
		name, second := "(off the list)", ""
		if c.Icon >= 0 {
			name = c.Entries[0].Name
		}
		if c.Second >= 0 {
			second = icons[c.Second].Entries[0].Name
		}
		t.Logf("r%d c%2d %-34s x%-4d shape %.3f color %.3f margin %.3f bare %v (next %s)", c.Row, c.Col, name, c.Stack, c.Score, c.Color, c.Margin, Bare(pic, g.Rect(c.Col, c.Row)), second)
	}
}

// TestLocalAroundOfIcons draws every icon of INVSCAN_STATIC on the blue
// ground as the game does (its soft edges and glow blended in) and tells
// how much of the cell around its outline stays plain ground: the icons
// with the least first.
func TestLocalAroundOfIcons(t *testing.T) {
	if os.Getenv("INVSCAN_AROUND") == "" {
		t.Skip("INVSCAN_AROUND not set")
	}
	icons := staticIcons(t)
	type row struct {
		name string
		at   [2]float64
	}
	rows := make([]row, len(icons))
	for i, ic := range icons {
		b := ic.Image.Bounds()
		on := newImg(b.Dx(), b.Dy())
		for y := 0; y < on.H; y++ {
			for x := 0; x < on.W; x++ {
				c := color.NRGBAModel.Convert(ic.Image.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
				a := float32(c.A) / 255
				o := (y*on.W + x) * 3
				on.Pix[o] = float32(c.R)*a + 12*(1-a)
				on.Pix[o+1] = float32(c.G)*a + 16*(1-a)
				on.Pix[o+2] = float32(c.B)*a + 50*(1-a)
			}
		}
		rows[i].name = ic.Entries[0].Name
		for k, n := range []int{50, 100} {
			tpl := fit(fromIcon(ic.Image), n)
			w, h := n, n
			if on.W > on.H {
				h = max(1, n*on.H/on.W)
			} else if on.H > on.W {
				w = max(1, n*on.W/on.H)
			}
			small := on.Resize(w, h)
			win := newImg(n, n)
			for p := 0; p < n*n; p++ {
				win.Pix[p*3], win.Pix[p*3+1], win.Pix[p*3+2] = 12, 16, 50
			}
			ox, oy := (n-w)/2, (n-h)/2
			for y := 0; y < h; y++ {
				copy(win.Pix[((oy+y)*n+ox)*3:], small.Pix[y*w*3:(y+1)*w*3])
			}
			rows[i].at[k] = around(win, tpl)
		}
	}
	sort.Slice(rows, func(a, b int) bool { return min(rows[a].at[0], rows[a].at[1]) < min(rows[b].at[0], rows[b].at[1]) })
	for _, r := range rows[:min(25, len(rows))] {
		t.Logf("%-40s around %.3f (50 px) %.3f (100 px)", r.name, r.at[0], r.at[1])
	}
}

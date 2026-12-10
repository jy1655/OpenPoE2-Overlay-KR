//go:build ignore

// shrink scales layout pictures down for the app: each input JPEG or PNG is
// fitted within -max pixels on its longer side (area-averaged, never
// enlarged) and written as a JPEG of -quality. build_layouts.py runs it as
//
//	go run build/layouts/shrink.go -max 320 -quality 78 in1=out1 in2=out2 ...
//
// It uses the standard library only, so the build needs nothing but Go.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	maxSide := flag.Int("max", 320, "longest side in pixels")
	quality := flag.Int("quality", 78, "JPEG quality")
	flag.Parse()
	for _, arg := range flag.Args() {
		in, out, ok := strings.Cut(arg, "=")
		if !ok {
			fail(fmt.Errorf("%q: want in=out", arg))
		}
		if err := shrink(in, out, *maxSide, *quality); err != nil {
			fail(fmt.Errorf("%s: %w", in, err))
		}
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "shrink:", err)
	os.Exit(1)
}

func shrink(in, out string, maxSide, quality int) error {
	f, err := os.Open(in)
	if err != nil {
		return err
	}
	src, _, err := image.Decode(f)
	f.Close()
	if err != nil {
		return err
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if long := max(w, h); long > maxSide {
		w, h = max(1, w*maxSide/long), max(1, h*maxSide/long)
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	sx, sy := float64(b.Dx())/float64(w), float64(b.Dy())/float64(h)
	for y := 0; y < h; y++ {
		y0, y1 := int(float64(y)*sy), max(int(float64(y)*sy)+1, int(float64(y+1)*sy))
		for x := 0; x < w; x++ {
			x0, x1 := int(float64(x)*sx), max(int(float64(x)*sx)+1, int(float64(x+1)*sx))
			var r, g, bl, n uint64
			for yy := y0; yy < y1 && yy < b.Dy(); yy++ {
				for xx := x0; xx < x1 && xx < b.Dx(); xx++ {
					c := color.RGBAModel.Convert(src.At(b.Min.X+xx, b.Min.Y+yy)).(color.RGBA)
					r, g, bl, n = r+uint64(c.R), g+uint64(c.G), bl+uint64(c.B), n+1
				}
			}
			if n > 0 {
				dst.SetRGBA(x, y, color.RGBA{uint8(r / n), uint8(g / n), uint8(bl / n), 255})
			}
		}
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	o, err := os.Create(out)
	if err != nil {
		return err
	}
	if err := jpeg.Encode(o, dst, &jpeg.Options{Quality: quality}); err != nil {
		o.Close()
		return err
	}
	return o.Close()
}

// mkicon resizes a PNG down to a square, by box averaging: every
// destination pixel is the average of the source block it covers.
//
// The tray rasterizes whatever the view draws at the notification
// area's icon size, so the app ships the icon small instead of making
// the tray decode the 1024px original each time.
//
// Usage:
//
//	go run ./tools/mkicon -in assets/Icon.png -out internal/app/tray/icon.png -size 64
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
)

func main() {
	in := flag.String("in", "", "source PNG")
	out := flag.String("out", "", "resized PNG")
	size := flag.Int("size", 64, "output side in pixels")
	hollow := flag.Bool("hollow", false, "make the white background transparent, cut away from the edges inward")
	flag.Parse()
	if *in == "" || *out == "" || *size <= 0 {
		fmt.Fprintln(os.Stderr, "mkicon: need -in, -out and -size")
		os.Exit(2)
	}

	f, err := os.Open(*in)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mkicon:", err)
		os.Exit(1)
	}
	defer f.Close()
	src, err := png.Decode(f)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mkicon:", err)
		os.Exit(1)
	}
	if *hollow {
		src = hollowOut(src)
		src = cutSquare(src)
		src = recolorBell(src)
	}

	dst := image.NewRGBA(image.Rect(0, 0, *size, *size))
	b := src.Bounds()
	sx := float64(b.Dx()) / float64(*size)
	sy := float64(b.Dy()) / float64(*size)
	for y := 0; y < *size; y++ {
		y0 := b.Min.Y + int(float64(y)*sy)
		y1 := b.Min.Y + int(float64(y+1)*sy)
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < *size; x++ {
			x0 := b.Min.X + int(float64(x)*sx)
			x1 := b.Min.X + int(float64(x+1)*sx)
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var r, g, bl, a, n float64
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					r8, g8, b8, a8 := src.At(xx, yy).RGBA()
				// Sum in premultiplied space, then divide by alpha
				// again, so transparent edges do not bleed.
				r += float64(r8)
				g += float64(g8)
				bl += float64(b8)
				a += float64(a8)
					n++
				}
			}
			if a == 0 {
				dst.Set(x, y, image.Transparent)
				continue
			}
			// RGBA() is 0..65535 premultiplied; a premultiplied 16-bit
			// value times 255 over alpha is the straight 8-bit color.
			avg := func(v float64) uint8 {
				p := v / n * 255 / (a / n)
				if p > 255 {
					p = 255
				}
				return uint8(p + 0.5)
			}
			dst.SetRGBA(x, y, color.RGBA{R: avg(r), G: avg(g), B: avg(bl), A: uint8(a/n/257 + 0.5)})
		}
	}

	of, err := os.Create(*out)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mkicon:", err)
		os.Exit(1)
	}
	defer of.Close()
	if err := png.Encode(of, dst); err != nil {
		fmt.Fprintln(os.Stderr, "mkicon:", err)
		os.Exit(1)
	}
	fmt.Printf("mkicon: %s -> %s (%dx%d)\n", *in, *out, *size, *size)
}

// hollowOut cuts the white ground away: it floods from the image's
// edges inward, so only the outside background clears and white inside
// the mark — the bell's body, the clock's hands — stays. A pixel is
// ground when near white; the threshold keeps the mark's own pale
// highlights untouched.
func hollowOut(src image.Image) image.Image {
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)

	ground := func(x, y int) bool {
		c := dst.NRGBAAt(x, y)
		return c.R >= 235 && c.G >= 235 && c.B >= 235
	}
	seen := make([]bool, b.Dx()*b.Dy())
	type pt struct{ x, y int }
	queue := []pt{}
	push := func(x, y int) {
		i := y*b.Dx() + x
		if !seen[i] && ground(x, y) {
			seen[i] = true
			queue = append(queue, pt{x, y})
		}
	}
	for x := 0; x < b.Dx(); x++ {
		push(x, 0)
		push(x, b.Dy()-1)
	}
	for y := 0; y < b.Dy(); y++ {
		push(0, y)
		push(b.Dx()-1, y)
	}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		dst.SetNRGBA(p.x, p.y, color.NRGBA{})
		if p.x > 0 {
			push(p.x-1, p.y)
		}
		if p.x < b.Dx()-1 {
			push(p.x+1, p.y)
		}
		if p.y > 0 {
			push(p.x, p.y-1)
		}
		if p.y < b.Dy()-1 {
			push(p.x, p.y+1)
		}
	}
	return dst
}

// cutSquare floods again through the amber tile the mark sits on: what
// the white flood stopped at, the bell's tile, goes too, and only the
// bell and its clock remain. A pixel is tile when saturated orange.
func cutSquare(src image.Image) image.Image {
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)

	tile := func(x, y int) bool {
		c := dst.NRGBAAt(x, y)
		return c.A > 0 && c.R >= 190 && c.G >= 110 && c.G <= 210 && c.B <= 130
	}
	seen := make([]bool, b.Dx()*b.Dy())
	type pt struct{ x, y int }
	queue := []pt{}
	push := func(x, y int) {
		i := y*b.Dx() + x
		if !seen[i] && tile(x, y) {
			seen[i] = true
			queue = append(queue, pt{x, y})
		}
	}
	for x := 0; x < b.Dx(); x++ {
		push(x, 0)
		push(x, b.Dy()-1)
	}
	for y := 0; y < b.Dy(); y++ {
		push(0, y)
		push(b.Dx()-1, y)
	}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		dst.SetNRGBA(p.x, p.y, color.NRGBA{})
		if p.x > 0 {
			push(p.x-1, p.y)
		}
		if p.x < b.Dx()-1 {
			push(p.x+1, p.y)
		}
		if p.y > 0 {
			push(p.x, p.y-1)
		}
		if p.y < b.Dy()-1 {
			push(p.x, p.y+1)
		}
	}
	return dst
}

// recolorBell paints the white bell the app's amber and turns the
// clock's amber hands white: a colored mark that reads on a taskbar of
// either appearance.
func recolorBell(src image.Image) image.Image {
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			c := dst.NRGBAAt(x, y)
			if c.A == 0 {
				continue
			}
			switch {
			case c.R >= 215 && c.G >= 215 && c.B >= 215:
				dst.SetNRGBA(x, y, color.NRGBA{R: 245, G: 158, B: 11, A: c.A})
			case c.R >= 190 && c.G >= 110 && c.G <= 210 && c.B <= 130:
				dst.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: c.A})
			}
		}
	}
	return dst
}

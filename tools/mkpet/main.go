// mkpet normalizes an animation pack's frames onto one common
// transparent canvas, bottom centered, so the pet can switch frames
// without its feet wandering. It reads whole directories of frames and
// writes the frames the app embeds.
//
//	go run ./tools/mkpet -src "build/pet-src/fatcat/Orange Fat Cat"
//
// Every frame is fit into a 256×256 box (248 inside a 4px margin),
// preserving its aspect: an animation's frames share one canvas size,
// so they play in place.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"

	xdraw "golang.org/x/image/draw"
)

// box is the common canvas, and margin what the cat keeps from its
// edges: a little air, so claws and whiskers never touch the frame.
const (
	box    = 256
	margin = 4
)

func main() {
	src := flag.String("src", "", "the pack directory to read frames from")
	out := flag.String("out", "internal/app/pet", "the directory to write normalized frames to")
	flag.Parse()
	if *src == "" {
		fmt.Fprintln(os.Stderr, "需要 -src 指向素材目录")
		os.Exit(2)
	}

	// jobs maps the written file's name to the source file it comes
	// from; one name per pose the app plays.
	jobs := map[string]string{
		"idle-1.png":  "Idle/CAT IDLE0001.png",
		"idle-2.png":  "Idle/CAT IDLE0002.png",
		"alert-1.png": "Extra/HI CAT.png",
		"alert-2.png": "Extra/HAPPY CAT.png",
		"sleep-1.png": "Dead/CAT DEAD0015.png",
	}
	for name, from := range jobs {
		frame, err := normalize(filepath.Join(*src, from))
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", from, err)
			os.Exit(1)
		}
		if err := writePNG(filepath.Join(*out, name), frame); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
			os.Exit(1)
		}
		b := frame.Bounds()
		fmt.Printf("%-12s %dx%d\n", name, b.Dx(), b.Dy())
	}
}

// normalize fits one source frame into the common box, bottom
// centered, on a transparent canvas.
func normalize(path string) (*image.NRGBA, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	inner := box - 2*margin
	scale := float64(inner) / float64(max(b.Dx(), b.Dy()))
	if scale > 1 {
		scale = 1 // never blow a small frame up
	}
	w, h := int(float64(b.Dx())*scale+0.5), int(float64(b.Dy())*scale+0.5)
	dst := image.NewNRGBA(image.Rect(0, 0, box, box))
	// golang.org/x/image/draw's CatmullRom keeps the outline's edges
	// smooth at these sizes.
	xdraw.CatmullRom.Scale(dst, image.Rect((box-w)/2, box-margin-h, (box-w)/2+w, box-margin), img, b, xdraw.Src, nil)
	return dst, nil
}

func writePNG(path string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

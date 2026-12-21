//go:build ignore

// Command icongen turns logo.png into the square app icon and the Linux
// hicolor sizes used by the Flatpak. Run from the repository root:
//
//	go run scripts/icongen.go
package main

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"

	xdraw "golang.org/x/image/draw"
)

func load(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	return img, err
}

func square(src image.Image, size int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	b := src.Bounds()
	scale := min(float64(size)/float64(b.Dx()), float64(size)/float64(b.Dy()))
	w := int(float64(b.Dx()) * scale)
	h := int(float64(b.Dy()) * scale)
	x := (size - w) / 2
	y := (size - h) / 2
	xdraw.CatmullRom.Scale(dst, image.Rect(x, y, x+w, y+h), src, b, xdraw.Over, nil)
	return dst
}

func writePNG(path string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func main() {
	src, err := load("logo.png")
	if err != nil {
		panic(err)
	}
	icon := square(src, 1024)
	outputs := map[string]image.Image{
		"resources/icon.png":                   icon,
		"packaging/flatpak/notepad-go-512.png": square(src, 512),
		"packaging/flatpak/notepad-go-256.png": square(src, 256),
	}
	for path, img := range outputs {
		if err := writePNG(path, img); err != nil {
			panic(err)
		}
		fmt.Println("wrote", path)
	}
}

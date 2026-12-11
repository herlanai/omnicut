// Command icon builds a standard macOS iconset and packages it with iconutil.
package main

import (
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/image/draw"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: icon input.png output.icns")
	}
	if err := buildIcon(os.Args[1], os.Args[2]); err != nil {
		log.Fatal(err)
	}
}

func buildIcon(inputPath, outputPath string) error {
	input, err := os.Open(inputPath)
	if err != nil {
		return err
	}
	defer input.Close()
	source, err := png.Decode(input)
	if err != nil {
		return err
	}
	if source.Bounds().Size() != image.Pt(1024, 1024) {
		return fmt.Errorf("expected a 1024 × 1024 icon, got %v", source.Bounds().Size())
	}
	dir, err := os.MkdirTemp("", "omnicut-icon-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	set := filepath.Join(dir, "omnicut.iconset")
	if err := os.Mkdir(set, 0755); err != nil {
		return err
	}
	for _, points := range []int{16, 32, 128, 256, 512} {
		for scale, suffix := range []string{"", "@2x"} {
			size := points * (scale + 1)
			name := fmt.Sprintf("icon_%dx%d%s.png", points, points, suffix)
			if err := writeIcon(filepath.Join(set, name), source, size); err != nil {
				return err
			}
		}
	}
	cmd := exec.Command("/usr/bin/iconutil", "-c", "icns", set, "-o", outputPath)
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func writeIcon(path string, source image.Image, size int) error {
	frame := image.NewNRGBA(image.Rect(0, 0, size, size))
	draw.CatmullRom.Scale(frame, frame.Bounds(), source, source.Bounds(), draw.Src, nil)
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(file, frame); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

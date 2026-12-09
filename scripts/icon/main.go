// Command icon packs the application artwork into a multi-resolution macOS icon.
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"log"
	"os"

	"golang.org/x/image/draw"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: icon input.png output.icns")
	}
	input, err := os.Open(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	defer input.Close()
	source, err := png.Decode(input)
	if err != nil {
		log.Fatal(err)
	}
	var entries bytes.Buffer
	for _, format := range []struct {
		kind string
		size int
	}{
		{"icp4", 16}, {"icp5", 32}, {"icp6", 64}, {"ic07", 128},
		{"ic08", 256}, {"ic09", 512}, {"ic10", 1024},
	} {
		frame := image.NewNRGBA(image.Rect(0, 0, format.size, format.size))
		draw.CatmullRom.Scale(frame, frame.Bounds(), source, source.Bounds(), draw.Src, nil)
		var data bytes.Buffer
		if err := png.Encode(&data, frame); err != nil {
			log.Fatal(err)
		}
		writeBlock(&entries, format.kind, data.Bytes())
	}
	var output bytes.Buffer
	writeBlock(&output, "icns", entries.Bytes())
	if err := os.WriteFile(os.Args[2], output.Bytes(), 0644); err != nil {
		log.Fatal(err)
	}
}

func writeBlock(output *bytes.Buffer, kind string, payload []byte) {
	output.WriteString(kind)
	output.Write(binary.BigEndian.AppendUint32(nil, uint32(len(payload)+8)))
	output.Write(payload)
}

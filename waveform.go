package main

import (
	"context"
	"encoding/binary"
	"io"
	"os/exec"
	"time"
)

// Reduce mono PCM to fixed-size peaks without retaining the decoded soundtrack.
func readPeaks(r io.Reader, duration time.Duration) []float64 {
	const bins = 1200
	samples := duration.Milliseconds() * 8
	if samples <= 0 {
		return nil
	}
	peaks := make([]float64, bins)
	buf := make([]byte, 8192)
	var i int64
	for {
		n, err := io.ReadFull(r, buf)
		for j := 0; j+1 < n; j += 2 {
			v := int(int16(binary.LittleEndian.Uint16(buf[j:])))
			bucket := min(bins-1, i*bins/samples)
			peaks[bucket] = max(peaks[bucket], float64(max(v, -v))/32768)
			i++
		}
		if err != nil {
			break
		}
	}
	return peaks
}
func loadPeaks(ctx context.Context, ffmpeg string, key stripKey) []float64 {
	length := key.out - key.in
	cmd := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-v", "error", "-ss", seconds(key.in), "-i", key.path, "-t", seconds(length), "-map", "0:a:0", "-vn", "-ar", "8000", "-ac", "1", "-f", "s16le", "pipe:1")
	pipe, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil
	}
	peaks := readPeaks(pipe, length)
	if cmd.Wait() != nil {
		return nil
	}
	return peaks
}

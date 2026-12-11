package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPreviewAudio(t *testing.T) {
	ffmpeg := findFFmpeg()
	if ffmpeg == "" {
		t.Skip("FFmpeg unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	dir := t.TempDir()
	if err := runFFmpeg(ctx, ffmpeg, dir,
		"-f", "lavfi", "-i", "color=blue:size=160x90:rate=30",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000",
		"-af", "volume=0.05", "-t", "2", "-c:v", "libx264", "-c:a", "aac", "tone.mp4"); err != nil {
		t.Fatal(err)
	}
	video, err := inspect(ctx, ffmpeg, filepath.Join(dir, "tone.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	e := &editor{source: true, project: project{Media: []media{video, {Still: true}}}}
	check := func(at time.Duration, expected ...bool) {
		t.Helper()
		var pcm bytes.Buffer
		if err := decodePreviewAudio(ctx, ffmpeg, e.previewAudio(at), &pcm); err != nil {
			t.Fatal(err)
		}
		const halfSecond = 48000 * 2 * 2 / 2
		if pcm.Len() != len(expected)*halfSecond {
			t.Fatalf("unexpected preview size: %d bytes", pcm.Len())
		}
		for i, audible := range expected {
			block := pcm.Next(halfSecond)
			if (len(bytes.Trim(block, "\x00")) > 0) != audible {
				t.Fatalf("wrong audio at block %d", i)
			}
		}
	}
	check(1500*time.Millisecond, true)
	e.source = false
	e.Clips = []clip{{In: time.Second, Out: 2 * time.Second}, {Source: 1, Out: time.Second}}
	check(500*time.Millisecond, true, false, false)
	e.Layers = []videoLayer{{{Start: 500 * time.Millisecond, Clip: clip{Out: time.Second}}}}
	check(500*time.Millisecond, true, true, false)
	if os.Getenv("OMNICUT_TEST_AUDIO_DEVICE") == "1" {
		if err := playPreviewAudio(ctx, ffmpeg, e.previewAudio(500*time.Millisecond)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPreviewAudioStopsOnPauseAndSeek(t *testing.T) {
	e := &editor{
		ctx: context.Background(), ffmpeg: "unused", source: true,
		project: project{
			Media: []media{{Path: "video.mp4", Audio: true, Duration: time.Second}},
			Clips: []clip{{Out: time.Second}},
		},
	}
	var jobs []func() func()
	e.env.RunTask = func(work func() func()) { jobs = append(jobs, work) }
	for _, stop := range []func(){e.togglePlayback, func() { e.seek(500 * time.Millisecond) }} {
		jobs = nil
		e.togglePlayback()
		if !e.playing || e.audioCancel == nil || len(jobs) != 2 {
			t.Fatal("playback did not start both audio and picture")
		}
		stop()
		if e.playing || e.audioCancel != nil {
			t.Fatal("audio was not stopped")
		}
		// Late completion of a cancelled decoder must not report an error.
		jobs[0]()()
		if e.status != "" {
			t.Fatal(e.status)
		}
	}
	if e.source || e.playhead != 500*time.Millisecond {
		t.Fatal("seek did not select the timeline position")
	}
	e.pause()
}

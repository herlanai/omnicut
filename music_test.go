package main

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestLayerMusicHistory(t *testing.T) {
	e := editor{project: project{Media: []media{{Still: true, Duration: 3 * time.Second}, {AudioOnly: true, Audio: true, Duration: 5 * time.Second}}, Clips: []clip{{Out: 3 * time.Second}}}}
	e.addMusic(1, 0, time.Second)
	if len(e.Clips) != 1 || len(e.Layers) != 1 || e.Layers[0][0].Start != time.Second || e.Layers[0][0].end() != 3*time.Second || len(e.overlayFrames) != 0 {
		t.Fatal("music displaced or covered picture")
	}
	e.toggleMute(1)
	if e.previewAudio(0) != nil {
		t.Fatal("muted song still audible")
	}
	e.history(&e.undo, &e.redo)
	if len(e.previewAudio(0)) != 2 {
		t.Fatal("undo did not restore music")
	}
	e.history(&e.redo, &e.undo)
	e.deleteLayer(0)
	if !e.MutedLayers[1] || e.firstLevel() != 1 {
		t.Fatal("positioned layer lost mute")
	}
	e.history(&e.undo, &e.redo)
	e.addLayer()
	e.toggleMute(2)
	e.deleteLayer(1)
	if !e.MutedLayers[1] || e.MutedLayers[2] {
		t.Fatal("mute did not follow shifted track")
	}
}

func TestMusicMixExport(t *testing.T) {
	ff := findFFmpeg()
	if ff == "" {
		t.Skip("requires ffmpeg")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dir := t.TempDir()
	if err := runFFmpeg(ctx, ff, dir, "-f", "lavfi", "-i", "color=blue:size=160x90:rate=30", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000", "-t", "2", "-c:v", "libx264", "-c:a", "aac", "video.mp4"); err != nil {
		t.Fatal(err)
	}
	if err := runFFmpeg(ctx, ff, dir, "-f", "lavfi", "-i", "sine=frequency=880:sample_rate=48000", "-t", "1", "music.wav"); err != nil {
		t.Fatal(err)
	}
	load := func(name string) media {
		t.Helper()
		m, err := inspect(ctx, ff, filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	video, song := load("video.mp4"), load("music.wav")
	if !song.AudioOnly || !song.Audio || song.Duration != time.Second {
		t.Fatal(song)
	}
	p := project{Media: []media{video, song}, Clips: []clip{{Out: 2 * time.Second}}, Layers: []videoLayer{{{Clip: clip{Source: 1, Out: time.Second}, Start: time.Second}}}, MutedLayers: map[int]bool{0: true}}
	path := filepath.Join(dir, "edit.omnicut")
	if err := p.save(path); err != nil {
		t.Fatal(err)
	}
	saved, err := loadProject(ctx, ff, path)
	if err != nil || !saved.MutedLayers[0] || !saved.Media[1].AudioOnly {
		t.Fatal("reload", err)
	}
	checkMusic := func(args [][]string) {
		t.Helper()
		var out bytes.Buffer
		if err := decodePreviewAudio(ctx, ff, args, &out); err != nil {
			t.Fatal(err)
		}
		const second = 48000 * 4
		if out.Len() < second*19/10 {
			t.Fatal("short output", out.Len())
		}
		for i, want := range []bool{false, true} {
			audible := false
			for _, v := range out.Bytes()[i*second+second/4 : i*second+second*3/4] {
				if v != 0 {
					audible = true
					break
				}
			}
			if audible != want {
				t.Fatalf("second %d audible=%t", i, audible)
			}
		}
	}
	e := editor{project: saved}
	checkMusic(e.previewAudio(0))
	for _, preset := range []exportPreset{{"test", "mp4", 160, 90}, exportMP3} {
		name := "mix." + preset.extension
		if err := encode(ctx, ff, filepath.Join(dir, name), saved, preset); err != nil {
			t.Fatal(err)
		}
		mix := load(name)
		checkMusic([][]string{audioSegment(mix, clip{Out: 2 * time.Second})})
		if preset.extension == "mp4" {
			frame, err := videoFrame(ctx, ff, mix.Path, 1500*time.Millisecond)
			if err != nil {
				t.Fatal(err)
			}
			_, _, blue, _ := frame.At(40, 30).RGBA()
			if blue < 40000 {
				t.Fatal("music obscured the video")
			}
		}
	}
}

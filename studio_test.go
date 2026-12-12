package main

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func TestStudioControls(t *testing.T) {
	e := editor{projectTab: true, viewportHeight: 650, viewportWidth: 980, asset: -1, selection: -1}
	e.Media = []media{{Path: "A.png", Still: true, Duration: time.Second}, {Path: "B.wav", AudioOnly: true}, {Path: "C.mp4"}}
	e.Clips = []clip{{Out: time.Second}}
	s, err := ui.NewSurface(980, 650, editorTheme())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	mount := func() {
		if err := s.Mount(e.view()); err != nil {
			t.Fatal(err)
		}
	}
	click := func(id string) {
		t.Helper()
		r, ok := s.Bounds(id)
		if !ok || r.W <= 0 || r.X+r.W > 980 {
			t.Fatal(id, r)
		}
		for _, k := range []string{"down", "up"} {
			if err := s.Pointer(ui.PointerEvent{Kind: k, X: r.X + r.W/2, Y: r.Y + r.H/2}); err != nil {
				t.Fatal(err)
			}
			mount()
		}
	}
	mount()
	click("media-tab-2")
	if ids := e.filteredMedia(); len(ids) != 1 || ids[0] != 1 {
		t.Fatal(ids)
	}
	click("media-tab-0")
	e.mediaQuery.Set("c.MP")
	if ids := e.filteredMedia(); len(ids) != 1 || ids[0] != 2 {
		t.Fatal(ids)
	}
	click("aspect-9:16")
	click("fps-60")
	if e.frameRate() != 60 || e.CanvasRatio != "9:16" || !e.dirty {
		t.Fatal(e.project)
	}
	click("frame-forward")
	if e.playhead != time.Second/60 {
		t.Fatal(e.playhead)
	}
	click("assistant-tab")
	if _, ok := s.Bounds("chat-input"); !ok {
		t.Fatal("missing chat")
	}
	click("toggle-right")
	if _, ok := s.Bounds("inspector"); ok {
		t.Fatal("sidebar still visible")
	}
	if _, ok := s.Bounds("commands"); ok {
		t.Fatal("unexpected search button in title bar")
	}
	click("toggle-right")
	click("project-tab")
	if !e.projectTab || e.rightHidden {
		t.Fatal("project panel missing")
	}
}

func TestStudioExport(t *testing.T) {
	ff := findFFmpeg()
	if ff == "" {
		t.Skip("requires ffmpeg")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	dir := t.TempDir()
	if err := runFFmpeg(ctx, ff, dir, "-f", "lavfi", "-i", "color=red:size=160x90:rate=30", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000", "-t", "2", "-c:v", "libx264", "-c:a", "aac", "tone.mp4"); err != nil {
		t.Fatal(err)
	}
	m, err := inspect(ctx, ff, filepath.Join(dir, "tone.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	peaks := loadPeaks(ctx, ff, stripKey{path: m.Path, out: time.Second})
	if len(peaks) == 0 || peaks[len(peaks)/2] < 0.05 {
		t.Fatal("missing waveform")
	}
	for _, fps := range []int{24, 30, 60} {
		p := project{FPS: fps, Media: []media{m}, Clips: []clip{{Out: time.Second}}}
		if fps == 60 {
			p.Layers = []videoLayer{{{Clip: clip{Out: time.Second}}}}
		}
		path := filepath.Join(dir, "test.omnicut")
		if err := p.save(path); err != nil {
			t.Fatal(err)
		}
		loaded, err := loadProject(ctx, ff, path)
		if err != nil || loaded.frameRate() != fps {
			t.Fatal(err, loaded.FPS)
		}
		out := filepath.Join(dir, fmt.Sprintf("%d.mp4", fps))
		if err := encode(ctx, ff, out, loaded, exportPreset{"test", "mp4", 160, 90}); err != nil {
			t.Fatal(err)
		}
		data, _ := exec.CommandContext(ctx, ff, "-hide_banner", "-i", out).CombinedOutput()
		if !strings.Contains(string(data), fmt.Sprintf("%d fps", fps)) {
			t.Fatal(string(data))
		}
	}
}
func TestPauseMargins(t *testing.T) {
	c := clip{Source: 2, In: time.Second, Out: 4 * time.Second}
	got := removePauses(c, []cutRange{{500, 1500}})
	if len(got) != 2 || got[0].Out != 1600*time.Millisecond || got[1].In != 2400*time.Millisecond || got[1].Source != 2 {
		t.Fatal(got)
	}
}

package main

import (
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"path/filepath"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func TestTransferThroughTrackControls(t *testing.T) {
	e := editor{viewportHeight: 750, project: project{Media: []media{{Duration: time.Second, Still: true}, {Duration: time.Second, Still: true}}, Clips: []clip{{Out: time.Second}, {Source: 1, Out: time.Second}}}}
	s, err := ui.NewSurface(1220, 750, editorTheme())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e.librarySurface = s
	mount := func() {
		t.Helper()
		if err := s.Mount(e.view()); err != nil {
			t.Fatal(err)
		}
	}
	mount()
	track, _ := s.Bounds("track-clips")
	layer, _ := s.Bounds("new-layer-drop")
	layer.X, layer.W = track.X, track.W
	drag := func(from, to ui.Rect, fromFrac, toFrac float64) {
		t.Helper()
		for i, k := range []string{"down", "move", "up"} {
			r, f := from, fromFrac
			if i > 0 {
				r, f = to, toFrac
			}
			err := s.Pointer(ui.PointerEvent{Kind: k, X: r.X + trackInset + (r.W-2*trackInset)*f, Y: r.Y + r.H/2})
			if err != nil {
				t.Fatal(err)
			}
			mount()
		}
	}
	drag(track, layer, .75, .25)
	if len(e.Clips) != 1 || len(e.Layers[0]) != 1 || e.Layers[0][0].Start != 0 || e.Layers[0][0].Clip.Source != 1 {
		t.Fatalf("drop: %+v", e.project)
	}
	layer, _ = s.Bounds(layerID(1))
	track, _ = s.Bounds(layerID(0))
	drag(layer, track, .25, .95)
	if len(e.Layers[0]) != 0 || len(e.Clips) != 2 || e.Clips[1].Source != 1 {
		t.Fatalf("return: %+v", e.project)
	}
	e.history(&e.undo, &e.redo)
	if len(e.Layers[0]) != 1 || len(e.Clips) != 1 {
		t.Fatal("undo did not restore both tracks")
	}
	e.history(&e.redo, &e.undo)
	if len(e.Layers[0]) != 0 || len(e.Clips) != 2 {
		t.Fatal("redo did not restore both tracks")
	}
	mount()
	card, _ := s.Bounds("media-1-preview")
	for _, ev := range []ui.PointerEvent{{Kind: "down", X: card.X + 10, Y: card.Y + 10}, {Kind: "move", X: layer.X + trackInset, Y: layer.Y + 12}, {Kind: "up", X: layer.X + trackInset, Y: layer.Y + 12}} {
		if err := s.Pointer(ev); err != nil {
			t.Fatal(err)
		}
		mount()
	}
	if len(e.Clips) != 2 || len(e.Layers[0]) != 1 || e.Layers[0][0].Clip.Source != 1 {
		t.Fatal("library drop did not add overlay")
	}
	if _, err := e.dropClip(0, 0, 1, 0); err == nil || len(e.Clips) != 2 || len(e.Layers[0]) != 1 {
		t.Fatal("occupied drop changed timeline")
	}
	e.remove()
	if len(e.Layers[0]) != 0 || len(e.Clips) != 2 {
		t.Fatal("delete removed the wrong track")
	}
	e.addLayer()
	e.addLayer()
	if len(e.Layers) != 3 {
		t.Fatal("expected four tracks after adding twice")
	}
	e.history(&e.undo, &e.redo)
	if len(e.Layers) != 2 {
		t.Fatal("undo should remove one new layer")
	}
	mount()
	drop, _ := s.Bounds("new-layer-drop")
	card, _ = s.Bounds("media-1-preview")
	drag(card, drop, .5, .5)
	if len(e.Layers) != 3 || len(e.Layers[2]) != 1 || e.Layers[2][0].Clip.Source != 1 {
		t.Fatal("library drop should create and populate a fourth track")
	}
}

func TestOverlayExportAndReopen(t *testing.T) {
	ff := findFFmpeg()
	if ff == "" {
		t.Skip("FFmpeg unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dir := t.TempDir()
	var p project
	for i, name := range []string{"blue", "red"} {
		file := name + ".mp4"
		args := []string{"-f", "lavfi", "-i", "color=" + name + ":s=160x90:r=30", "-f", "lavfi", "-i", "sine=frequency=440", "-t", "1", "-c:v", "libx264", "-c:a", "aac", file}
		if err := runFFmpeg(ctx, ff, dir, args...); err != nil {
			t.Fatal(err)
		}
		m, err := inspect(ctx, ff, filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		p.Media = append(p.Media, m)
		c := clip{Source: i, Out: 800 * time.Millisecond}
		if i == 0 {
			p.Clips = []clip{c}
		} else {
			p.Layers = []videoLayer{{{c, 400 * time.Millisecond}}}
		}
	}
	p.Layers = append(p.Layers, videoLayer{{clip{Source: 0, Out: 200 * time.Millisecond}, 500 * time.Millisecond}}, nil)
	path := filepath.Join(dir, "layers.omnicut")
	if err := p.save(path); err != nil {
		t.Fatal(err)
	}
	restored, err := loadProject(ctx, ff, path)
	if err != nil || len(restored.Layers) != 3 || len(restored.Layers[2]) != 0 || len(restored.Layers[0]) != 1 || restored.Layers[0][0] != p.Layers[0][0] {
		t.Fatal("overlay did not round trip", err)
	}
	legacy := projectFile{Version: 3, Sources: []string{p.Media[0].Path, p.Media[1].Path}, Clips: p.Clips, Overlays: p.Layers[0]}
	data, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	legacyPath := filepath.Join(dir, "legacy.omnicut")
	if err := writeProject(legacyPath, data); err != nil {
		t.Fatal(err)
	}
	old, err := loadProject(ctx, ff, legacyPath)
	if err != nil || len(old.Layers) != 1 || len(old.Layers[0]) != 1 || old.Layers[0][0] != p.Layers[0][0] {
		t.Fatal("legacy second track did not migrate", err)
	}
	out := filepath.Join(dir, "out.mp4")
	if err := encode(ctx, ff, out, restored, exportPreset{"test", "mp4", 320, 180}); err != nil {
		t.Fatal(err)
	}
	pixel := func(im image.Image, x, y float64) (uint32, uint32) {
		r, _, b, _ := im.At(int(float64(im.Bounds().Dx())*x), int(float64(im.Bounds().Dy())*y)).RGBA()
		return r, b
	}
	for i, at := range []time.Duration{200 * time.Millisecond, 450 * time.Millisecond, 600 * time.Millisecond, 750 * time.Millisecond, time.Second} {
		frame, err := videoFrame(ctx, ff, out, at)
		if err != nil {
			t.Fatal(err)
		}
		r, b := pixel(frame, .8, .8)
		if (i == 0 || i == 2) != (b > r) {
			t.Fatalf("wrong inset at %v: red=%d blue=%d", at, r, b)
		}
		r, b = pixel(frame, .2, .2)
		if (i == 0 || i == 2) != (b > r) {
			t.Fatalf("wrong base at %v: red=%d blue=%d", at, r, b)
		}
	}
	if err := encode(ctx, ff, filepath.Join(dir, "out.mp3"), restored, exportMP3); err != nil {
		t.Fatal(err)
	}
}

func TestPreviewRendersActiveOverlay(t *testing.T) {
	poster := func(c color.RGBA) image.Image {
		f := image.NewRGBA(image.Rect(0, 0, 160, 90))
		draw.Draw(f, f.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
		return f
	}
	e := editor{viewportHeight: 750, project: project{Media: []media{
		{Still: true, Poster: poster(color.RGBA{B: 255, A: 255})},
		{Still: true, Poster: poster(color.RGBA{R: 255, A: 255})},
	}, Clips: []clip{{Out: time.Second}}, Layers: []videoLayer{{{Clip: clip{Source: 1, Out: time.Second / 2}, Start: time.Second / 2}}}}}
	e.Layers = append(e.Layers, videoLayer{{clip{Out: 200 * time.Millisecond}, 650 * time.Millisecond}})
	s, err := ui.NewSurface(1220, 750, editorTheme())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, tc := range []struct {
		at  time.Duration
		red bool
	}{{0, false}, {550 * time.Millisecond, true}, {750 * time.Millisecond, false}, {950 * time.Millisecond, true}} {
		e.seek(tc.at)
		if err := s.Mount(e.view()); err != nil {
			t.Fatal(err)
		}
		f, err := s.Render()
		if err != nil {
			t.Fatal(err)
		}
		r, _ := s.Bounds("monitor")
		w := min(r.W-20, (r.H-16)*16/9)
		h := w * 9 / 16
		c := f.RGBAAt(int(r.X+r.W/2-.3*w), int(r.Y+r.H/2-.3*h))
		if (c.R > c.B) != tc.red {
			t.Fatalf("wrong preview overlay at %v: %v", tc.at, c)
		}
	}
}

func TestPlayheadSpansBothLayers(t *testing.T) {
	e := editor{viewportHeight: 650, project: project{Media: []media{{Still: true, Duration: time.Second}}, Clips: []clip{{Out: time.Second}}, Layers: []videoLayer{{{Clip: clip{Out: time.Second}}}}}}
	e.seek(time.Second / 2)
	s, err := ui.NewSurface(980, 650, editorTheme())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Mount(e.view()); err != nil {
		t.Fatal(err)
	}
	top, _ := s.Bounds(layerID(1))
	bottom, _ := s.Bounds("track-clips")
	if top.Y+top.H != bottom.Y {
		t.Fatal("layer rows are not contiguous")
	}
	f, err := s.Render()
	if err != nil {
		t.Fatal(err)
	}
	x := int(top.X + top.W/2)
	for y := int(top.Y) + 1; y < int(bottom.Y+bottom.H)-1; y++ {
		if color.NRGBAModel.Convert(f.At(x, y)) != playheadColor {
			t.Fatalf("playhead interrupted at %d: top=%+v bottom=%+v pixel=%v", y, top, bottom, f.At(x, y))
		}
	}
	for _, ev := range []ui.PointerEvent{{Kind: "down", X: float64(x), Y: top.Y + 5}, {Kind: "move", X: bottom.X + trackInset, Y: bottom.Y + 2}, {Kind: "up", X: bottom.X + trackInset, Y: bottom.Y + 2}} {
		if err := s.Pointer(ev); err != nil {
			t.Fatal(err)
		}
		if err := s.Mount(e.view()); err != nil {
			t.Fatal(err)
		}
	}
	if e.playhead != 0 || len(e.Layers[0]) != 1 {
		t.Fatal("upper playhead drag changed clips")
	}
	e.seek(time.Second / 2)
	e.selectedLevel = 1
	e.overlaySelection = 1
	e.selection = -1
	e.split()
	if len(e.Clips) != 1 || len(e.Layers[0]) != 2 || e.Layers[0][1].Start != time.Second/2 {
		t.Fatal("split did not apply to the selected layer")
	}
}

func TestDeleteLayerKeepsOtherClipsAtTheirTimes(t *testing.T) {
	c := clip{Out: time.Second}
	e := editor{asset: -1, project: project{
		Media:  []media{{Still: true, Duration: time.Second}},
		Clips:  []clip{c},
		Layers: []videoLayer{{{c, 2 * time.Second}}, {{c, 3 * time.Second}}},
	}}
	e.deleteLayer(0)
	if e.firstLevel() != 1 || len(e.Layers) != 2 || e.Layers[0][0].Start != 2*time.Second {
		t.Fatal("deleting bottom layer shifted clips")
	}
	s, err := ui.NewSurface(1220, 750, editorTheme())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Mount(e.view()); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Bounds(layerID(0)); ok {
		t.Fatal("deleted layer still visible")
	}
	button, ok := s.Bounds(layerID(1) + "-delete")
	if !ok {
		t.Fatal("missing layer delete button")
	}
	for _, kind := range []string{"down", "up"} {
		if err := s.Pointer(ui.PointerEvent{Kind: kind, X: button.X + button.W/2, Y: button.Y + button.H/2}); err != nil {
			t.Fatal(err)
		}
	}
	if len(e.Layers) != 1 || e.Layers[0][0].Start != 3*time.Second {
		t.Fatal("button did not delete its layer")
	}
	path := filepath.Join(t.TempDir(), "test.omnicut")
	if err := e.project.save(path); err != nil {
		t.Fatal(err)
	}
	doc, err := readProject(path)
	if err != nil || !doc.PositionedBase || len(doc.Layers) != 1 {
		t.Fatal("saved layer order", err)
	}
	e.deleteLayer(1)
	if e.duration() != 0 || e.firstLevel() != 0 || len(e.Media) != 1 {
		t.Fatal("last layer should reset to a single empty row and retain media")
	}
	e.history(&e.undo, &e.redo)
	e.history(&e.undo, &e.redo)
	e.history(&e.undo, &e.redo)
	if len(e.Clips) != 1 || len(e.Layers) != 2 || e.firstLevel() != 0 {
		t.Fatal("undo did not restore timeline")
	}
	e.history(&e.redo, &e.undo)
	if len(e.Clips) != 0 || e.firstLevel() != 1 {
		t.Fatal("redo did not delete the base")
	}
}

func TestLayerMusicControls(t *testing.T) {
	e := editor{viewportHeight: 750, project: project{
		Media:  []media{{Still: true, Duration: time.Second}, {Audio: true, AudioOnly: true, Duration: time.Second}},
		Clips:  []clip{{Out: time.Second}},
		Layers: []videoLayer{{{Clip: clip{Source: 1, Out: time.Second}}}},
	}}
	s, err := ui.NewSurface(1220, 750, editorTheme())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for level := 0; level <= 1; level++ {
		if err := s.Mount(e.view()); err != nil {
			t.Fatal(err)
		}
		id := layerID(level)
		speaker, ok := s.Bounds(id + "-mute")
		music, found := s.Bounds(id + "-music")
		track, _ := s.Bounds(id)
		if !ok || !found || speaker.X+speaker.W > music.X || music.X+music.W > track.X || music.Y != speaker.Y {
			t.Fatalf("layer %d controls: %+v %+v %+v", level, speaker, music, track)
		}
		for _, kind := range []string{"down", "up"} {
			if err := s.Pointer(ui.PointerEvent{Kind: kind, X: speaker.X + speaker.W/2, Y: speaker.Y + speaker.H/2}); err != nil {
				t.Fatal(err)
			}
		}
		if !e.MutedLayers[level] || len(e.MutedLayers) != level+1 {
			t.Fatal(e.MutedLayers)
		}
	}
}

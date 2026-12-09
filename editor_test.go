package main

import (
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func TestEditThroughNativeControls(t *testing.T) {
	e := &editor{
		project: project{Media: []media{{Path: "/test/woodland.png", Still: true, Duration: 3 * time.Second}}},
		asset:   0, selection: -1, status: "就绪", ffmpeg: "ffmpeg", viewportHeight: 650,
	}
	surface, err := ui.NewSurface(980, 650, editorTheme())
	if err != nil {
		t.Fatal(err)
	}
	defer surface.Close()
	mount := func() {
		t.Helper()
		if err := surface.Mount(e.view()); err != nil {
			t.Fatal(err)
		}
	}
	click := func(id string) {
		t.Helper()
		bounds, ok := surface.Bounds(id)
		if !ok || bounds.Y+bounds.H > 650 || bounds.X+bounds.W > 980 {
			t.Fatalf("control %s is outside the window: %+v", id, bounds)
		}
		for _, kind := range []string{"down", "up"} {
			if err := surface.Pointer(ui.PointerEvent{Kind: kind, X: bounds.X + bounds.W/2, Y: bounds.Y + bounds.H/2}); err != nil {
				t.Fatal(err)
			}
			mount()
		}
	}
	mount()
	bar, _ := surface.Bounds("title-bar")
	for _, id := range []string{"brand-mark", "wordmark", "project-name", "open-project", "save-project", "export"} {
		bounds, ok := surface.Bounds(id)
		if !ok || bounds.Y+bounds.H/2 != bar.Y+bar.H/2 {
			t.Errorf("%s is not centered in the title bar: %+v, bar %+v", id, bounds, bar)
		}
	}
	preview, _ := surface.Bounds("preview")
	library, _ := surface.Bounds("library")
	inspector, _ := surface.Bounds("inspector")
	monitor, _ := surface.Bounds("monitor")
	if preview.H != library.H || preview.H != inspector.H || monitor.H < 200 {
		t.Fatalf("workspace panels: preview %+v library %+v inspector %+v monitor %+v", preview, library, inspector, monitor)
	}
	click("add-clip")
	if len(e.Clips) != 1 || e.selection != 0 {
		t.Fatalf("add clip: %+v", e.Clips)
	}
	click("export")
	if _, ok := surface.Bounds("export-1080p"); !e.exportOpen || !ok {
		t.Fatal("the export dialog did not expose 1080p")
	}
	click("export-dialog/close")
	click("ai-edit")
	if _, ok := surface.Bounds("ai-prompt"); !e.aiOpen || !ok {
		t.Fatal("the AI dialog did not expose the editing prompt")
	}
	e.aiPlan = editPlan{Clips: []clip{{Source: 0, In: time.Second, Out: 2 * time.Second}}}
	mount()
	click("ai-apply")
	if e.aiOpen || e.duration() != time.Second || e.Clips[0].In != time.Second {
		t.Fatalf("applying an AI edit failed: %+v", e.Clips)
	}
	click("undo")
	e.seek(time.Second)
	mount()
	click("split")
	if len(e.Clips) != 2 || e.Clips[0].Out != time.Second || e.Clips[1].In != time.Second {
		t.Fatalf("split: %+v", e.Clips)
	}
	click("undo")
	if len(e.Clips) != 1 || e.duration() != 3*time.Second {
		t.Fatalf("undo: %+v", e.Clips)
	}
	click("redo")
	click("move-left")
	if len(e.Clips) != 2 || e.Clips[0].In != time.Second {
		t.Fatalf("move: %+v", e.Clips)
	}
	path := filepath.Join(t.TempDir(), "test.omnicut")
	if err := e.project.save(path); err != nil {
		t.Fatal(err)
	}
	doc, err := readProject(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Clips) != 2 || doc.Clips[0] != e.Clips[0] || doc.Sources[0] != e.Media[0].Path {
		t.Fatalf("saved project: %+v", doc)
	}
	click("remove")
	if len(e.Clips) != 1 || e.duration() != time.Second {
		t.Fatalf("remove: %+v", e.Clips)
	}
	if _, err := surface.Render(); err != nil {
		t.Fatal(err)
	}
}

func TestMixedMediaExport(t *testing.T) {
	ffmpeg := findFFmpeg()
	if ffmpeg == "" {
		t.Skip("FFmpeg unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	dir := t.TempDir()
	if err := runFFmpeg(ctx, ffmpeg, dir,
		"-f", "lavfi", "-i", "testsrc2=size=320x180:rate=30",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000",
		"-t", "1.5", "-c:v", "libx264", "-c:a", "aac", "video.mp4",
	); err != nil {
		t.Fatal(err)
	}
	stillPath := filepath.Join(dir, "still.png")
	file, err := os.Create(stillPath)
	if err != nil {
		t.Fatal(err)
	}
	still := image.NewNRGBA(image.Rect(0, 0, 40, 60))
	draw.Draw(still, still.Bounds(), image.NewUniform(color.NRGBA{R: 120, G: 85, B: 190, A: 255}), image.Point{}, draw.Src)
	if err := png.Encode(file, still); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	video, err := inspect(ctx, ffmpeg, filepath.Join(dir, "video.mp4"))
	if err != nil || !video.Audio {
		t.Fatalf("video inspection: %+v, %v", video, err)
	}
	picture, err := inspect(ctx, ffmpeg, stillPath)
	if err != nil {
		t.Fatal(err)
	}
	p := project{
		Media: []media{video, picture},
		Clips: []clip{{Source: 0, In: 250 * time.Millisecond, Out: 1250 * time.Millisecond}, {Source: 1, Out: time.Second}},
	}
	result := filepath.Join(dir, "result.mp4")
	if err := encode(ctx, ffmpeg, result, p, export1080p); err != nil {
		t.Fatal(err)
	}
	output, err := inspect(ctx, ffmpeg, result)
	if err != nil {
		t.Fatal(err)
	}
	if !output.Audio || output.Width != 1920 || output.Height != 1080 || output.Duration < 1900*time.Millisecond || output.Duration > 2150*time.Millisecond {
		t.Fatalf("unexpected export: %+v", output)
	}
	last, err := videoFrame(ctx, ffmpeg, result, 1500*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := last.At(last.Bounds().Dx()/2, last.Bounds().Dy()/2).RGBA()
	if b <= r || r <= g {
		t.Fatal("the still image is missing from the exported video")
	}
}

package main

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func TestEditThroughNativeControls(t *testing.T) {
	e := &editor{
		project: project{Media: []media{{Path: "/test/woodland.png", Still: true, Duration: 3 * time.Second}}},
		asset:   0, selection: -1, status: "就绪", ffmpeg: "ffmpeg", viewportHeight: 650, viewportWidth: 980,
	}
	surface, err := ui.NewSurface(980, 650, editorTheme())
	if err != nil {
		t.Fatal(err)
	}
	defer surface.Close()
	e.librarySurface = surface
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
	click("preview-ratio/trigger")
	click("preview-ratio/item/3:4")
	if !e.dirty || e.canvasRatio().label != "3:4" {
		t.Fatal("canvas selection was not applied")
	}
	// A landscape source in the portrait canvas leaves black space above it.
	poster := image.NewRGBA(image.Rect(0, 0, 160, 90))
	draw.Draw(poster, poster.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	e.frame = poster
	mount()
	previewFrame, err := surface.Render()
	if err != nil {
		t.Fatal(err)
	}
	screen, _ := surface.Bounds("monitor")
	x, y := int(screen.X+screen.W/2), int(screen.Y+screen.H/2)
	if previewFrame.RGBAAt(x, y) != (color.RGBA{255, 255, 255, 255}) || previewFrame.RGBAAt(x, int(screen.Y+16)) != (color.RGBA{0, 0, 0, 255}) {
		t.Fatal("preview did not fit a wide source inside the portrait canvas")
	}
	e.frame = nil
	canvasPath := filepath.Join(t.TempDir(), "canvas.omnicut")
	canvasProject := project{CanvasRatio: e.CanvasRatio}
	if err := canvasProject.save(canvasPath); err != nil {
		t.Fatal(err)
	}
	reopened, err := loadProject(context.Background(), "", canvasPath)
	if err != nil || reopened.CanvasRatio != "3:4" {
		t.Fatalf("canvas did not survive reopening: %q, %v", reopened.CanvasRatio, err)
	}
	toolbar, _ := surface.Bounds("timeline-toolbar")
	for _, id := range []string{"ai-edit", "frame-back", "frame-forward", "split", "remove", "previous-clip", "next-clip", "move-left", "move-right", "clip-tools/trigger"} {
		r, ok := surface.Bounds(id)
		if !ok || r.W != 32 || r.H != 32 || r.Y != toolbar.Y {
			t.Fatalf("toolbar icon %s has inconsistent bounds: %+v", id, r)
		}
	}
	bar, _ := surface.Bounds("title-bar")
	for _, id := range []string{"brand-mark", "wordmark", "toggle-library", "undo", "redo", "project-name", "open-project", "save-project", "export"} {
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
	click("toggle-library")
	if _, ok := surface.Bounds("library"); ok {
		t.Fatal("collapsed library still present")
	}
	expandedPreview, _ := surface.Bounds("preview")
	if expandedPreview.W < preview.W+library.W {
		t.Fatal("preview did not reclaim library width")
	}
	click("toggle-library")
	restoredLibrary, ok := surface.Bounds("library")
	if !ok || restoredLibrary != library {
		t.Fatal("library layout was not restored")
	}
	importIcon, _ := surface.Bounds("import")
	recordIcon, _ := surface.Bounds("record-screen")
	count, _ := surface.Bounds("media-count")
	if importIcon.W != 28 || recordIcon.W != 28 || importIcon.Y != recordIcon.Y || importIcon.X+importIcon.W > recordIcon.X || recordIcon.X+recordIcon.W > count.X || count.Y+count.H/2 != recordIcon.Y+recordIcon.H/2 {
		t.Fatalf("library header layout: import %+v, record %+v, count %+v", importIcon, recordIcon, count)
	}
	click("record-screen")
	click("record-camera")
	for _, shape := range []string{"circle", "rounded", "square", "rectangle"} {
		click("camera-shape/" + shape)
		if e.recordOptions.shape != shape {
			t.Fatalf("selected %s, got %s", shape, e.recordOptions.shape)
		}
	}
	click("record-mic")
	if !e.recordOptions.camera || !e.recordOptions.microphone {
		t.Fatal("recording options were not selected")
	}
	click("record-dialog/close")
	click("open-settings")
	click("settings-menu/recording")
	click("settings-camera-shape/circle")
	if e.form.cameraShape != "circle" {
		t.Fatal("camera shape setting did not change")
	}
	click("record-click-zoom")
	if !e.form.clickZoom || e.form.mouseRay || e.config.ClickZoom {
		t.Fatal("click zoom should be an independent draft setting")
	}
	click("record-mouse-ray")
	if !e.form.mouseRay || e.config.MouseRay {
		t.Fatal("switch should only update the settings draft")
	}
	click("settings-menu/ai")
	menu, menuOK := surface.Bounds("settings-menu/ai")
	section, ok := surface.Bounds("settings-ai-section")
	if !menuOK || !ok || menu.X+menu.W > section.X || e.form.section != "ai" {
		t.Fatal("expected AI settings to the right of the selected sidebar item")
	}
	for _, id := range []string{"pi", "dsh-go", "codebuddy"} {
		click("backend-" + id)
		if e.form == nil || e.form.selected != id {
			t.Fatalf("cannot select %s", id)
		}
	}
	click("settings-cancel")
	prefs := t.TempDir()
	t.Setenv("HOME", prefs)
	t.Setenv("XDG_CONFIG_HOME", prefs)
	t.Setenv("AppData", prefs)
	click("open-settings")
	click("settings-menu/recording")
	click("settings-camera-shape/circle")
	click("settings-save")
	restored, err := loadAISettings()
	if err != nil || restored.CameraShape != "circle" {
		t.Fatalf("saved camera shape = %q, err = %v", restored.CameraShape, err)
	}
	e.config = restored
	click("record-screen")
	if e.recordOptions.shape != "circle" {
		t.Fatal("recording did not use saved circle")
	}
	click("record-dialog/close")
	mediaCard, ok := surface.Bounds("media-0")
	if !ok {
		t.Fatal("missing media card")
	}
	if err := surface.Pointer(ui.PointerEvent{Kind: "move", X: mediaCard.X + 20, Y: mediaCard.Y + 20}); err != nil {
		t.Fatal(err)
	}
	mount()
	click("media-0-add")
	if len(e.Clips) != 1 || e.selection != 0 {
		t.Fatalf("add clip: %+v", e.Clips)
	}
	useClipTool := func(tool string) {
		click("clip-tools/trigger")
		click("clip-tools/item/" + tool)
	}
	e.seek(time.Second)
	mount()
	useClipTool("trim-start")
	if e.Clips[0].In != time.Second {
		t.Fatal("trim start did not update the source range")
	}
	click("undo")
	e.seek(time.Second)
	mount()
	useClipTool("trim-end")
	if e.Clips[0].Out != time.Second {
		t.Fatal("trim end did not update the source range")
	}
	useClipTool("duplicate")
	if len(e.Clips) != 2 || e.Clips[0] != e.Clips[1] {
		t.Fatal("duplicate did not preserve the trimmed range")
	}
	click("undo")
	click("undo")
	e.seek(time.Second)
	mount()
	click("split")
	e.seek(0)
	mount()
	useClipTool("merge")
	if len(e.Clips) != 1 || e.Clips[0].Out != 3*time.Second {
		t.Fatal("merge did not restore the original range")
	}
	click("open-captions")
	click("caption-target/trigger")
	click("caption-target/option/zh")
	click("caption-voice")
	if e.captionForm.target.Value != "zh" || !e.captionForm.dub {
		t.Fatal("subtitle language or dubbing selection failed")
	}
	click("captions/close")
	click("export")
	if _, ok := surface.Bounds("export-1080p"); !e.exportOpen || !ok {
		t.Fatal("the export dialog did not expose 1080p")
	}
	if _, ok := surface.Bounds("export-mp3"); !ok {
		t.Fatal("missing MP3 export option")
	}
	for _, id := range []string{"export-4k", "export-portrait", "export-square"} {
		if bounds, ok := surface.Bounds(id); !ok || bounds.X+bounds.W > 980 || bounds.Y+bounds.H > 650 {
			t.Fatalf("export choice %s outside viewport: %+v", id, bounds)
		}
	}
	click("export-dialog/close")
	click("ai-edit")
	if _, ok := surface.Bounds("ai-prompt"); !e.aiOpen || !ok {
		t.Fatal("the AI dialog did not expose the editing prompt")
	}
	e.aiPlan = editPlan{Clips: []clip{{Source: 0, In: time.Second, Out: 2 * time.Second}}}
	e.recordEdit(editRecord{Started: time.Now(), Mode: "AI 粗剪", Backend: "test", Prompt: "保留一秒"}, "已生成方案", e.aiPlan)
	mount()
	click("ai-apply")
	if e.aiOpen || e.duration() != time.Second || e.Clips[0].In != time.Second {
		t.Fatalf("applying an AI edit failed: %+v", e.Clips)
	}
	click("undo")
	click("ai-history")
	if _, ok := surface.Bounds("history-cut-0"); !ok || e.EditRecords[0].Status != "已应用" {
		t.Fatal("missing applied AI cut in history after undo")
	}
	click("edit-history/close")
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
	if len(doc.EditRecords) != 1 || doc.EditRecords[0].Prompt != "保留一秒" || len(doc.Clips) != 2 || doc.Clips[0] != e.Clips[0] || doc.Sources[0] != e.Media[0].Path {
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
	for _, preset := range []exportPreset{export4K, exportPortrait, exportSquare, export1080p.forCanvas((project{CanvasRatio: "3:4"}).canvasRatio())} {
		t.Run(preset.name, func(t *testing.T) {
			short := project{Media: []media{picture}, Clips: []clip{{Out: 200 * time.Millisecond}}}
			path := filepath.Join(dir, preset.name+".mp4")
			if err := encode(ctx, ffmpeg, path, short, preset); err != nil {
				t.Fatal(err)
			}
			got, err := inspect(ctx, ffmpeg, path)
			if err != nil || got.Width != preset.width || got.Height != preset.height || !got.Audio {
				t.Fatalf("exported %dx%d, audio=%v, err=%v", got.Width, got.Height, got.Audio, err)
			}
		})
	}
	mp3 := filepath.Join(dir, "result.mp3")
	if err := encode(ctx, ffmpeg, mp3, p, exportMP3); err != nil {
		t.Fatal(err)
	}
	// Decode as raw mono PCM: one second of tone followed by one second of silence.
	pcm, err := exec.CommandContext(ctx, ffmpeg, "-v", "error", "-f", "mp3", "-i", mp3, "-ac", "1", "-ar", "48000", "-f", "s16le", "pipe:1").Output()
	if err != nil {
		t.Fatal(err)
	}
	if len(pcm) != 2*48000*2 {
		t.Fatalf("decoded %d bytes; expected two seconds", len(pcm))
	}
	if len(bytes.Trim(pcm[24000:72000], "\x00")) == 0 || len(bytes.Trim(pcm[120000:168000], "\x00")) != 0 {
		t.Fatal("MP3 tone and silence do not match the timeline")
	}

}

func TestImportBatchContinuesAfterFailure(t *testing.T) {
	path, err := filepath.Abs("assets/icon.png")
	if err != nil {
		t.Fatal(err)
	}
	e := &editor{ctx: context.Background(), asset: -1, selection: -1}
	var pending func() func()
	e.env.RunTask = func(work func() func()) { pending = work }
	b := newImportBatch(nil, []string{filepath.Join(t.TempDir(), "missing.mov"), path, path})
	e.importNext(&b)
	for e.busy {
		pending()()
	}
	if b.failed != 1 || b.added != 1 || b.duplicates != 1 || !e.source || e.frame == nil {
		t.Fatalf("batch %+v, status %s", b, e.status)
	}
	// Play the imported asset before any clip is added.
	e.togglePlayback()
	if !e.playing {
		t.Fatal("source playback did not start")
	}
	pending()()
	if e.sourcePosition <= 0 || e.playhead != 0 || len(e.Clips) != 0 {
		t.Fatal("source preview moved timeline")
	}
	e.restartPreview()
	if e.playing || e.sourcePosition != 0 || !e.source {
		t.Fatal("failed to rewind source monitor")
	}
}

func TestLibraryRendersMediaPosters(t *testing.T) {
	e := &editor{asset: 0, selection: -1, viewportHeight: 750}
	for i, c := range []color.RGBA{{R: 210, A: 255}, {B: 210, A: 255}, {G: 210, A: 255}} {
		poster := image.NewRGBA(image.Rect(0, 0, 80, 45))
		draw.Draw(poster, poster.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
		e.Media = append(e.Media, media{Path: "sample", Duration: time.Second, Still: i == 1, Poster: poster})
	}
	surface, err := ui.NewSurface(1220, 750, editorTheme())
	if err != nil {
		t.Fatal(err)
	}
	defer surface.Close()
	e.librarySurface = surface
	if err = surface.Mount(e.view()); err != nil {
		t.Fatal(err)
	}
	frame, err := surface.Render()
	if err != nil {
		t.Fatal(err)
	}
	first, _ := surface.Bounds("media-0")
	second, _ := surface.Bounds("media-1")
	if first.Y != second.Y || first.X+first.W > second.X || first.W != second.W || first.W < 140 {
		t.Fatalf("media cards must fill two columns: %+v, %+v", first, second)
	}
	third, _ := surface.Bounds("media-2")
	if third.X != first.X || third.Y < first.Y+first.H || third.W != first.W {
		t.Fatalf("last card must start a new row: %+v, %+v", first, third)
	}
	if _, ok := surface.Bounds("media-1-add"); ok {
		t.Fatal("add action visible before hover")
	}
	if err := surface.Pointer(ui.PointerEvent{Kind: "move", X: second.X + 8, Y: second.Y + 8}); err != nil {
		t.Fatal(err)
	}
	if err := surface.Mount(e.view()); err != nil {
		t.Fatal(err)
	}
	plus, ok := surface.Bounds("media-1-add")
	if !ok || len(e.Clips) != 0 || e.asset != 0 {
		t.Fatal("hover should reveal the action without selecting or adding")
	}
	if plus.X+plus.W != second.X+second.W-8 || plus.Y+plus.H != second.Y+83 {
		t.Fatalf("plus outside thumbnail corner: %+v, card %+v", plus, second)
	}
	for _, kind := range []string{"move", "down", "up"} {
		if err := surface.Pointer(ui.PointerEvent{Kind: kind, X: plus.X + plus.W/2, Y: plus.Y + plus.H/2}); err != nil {
			t.Fatal(err)
		}
	}
	if len(e.Clips) != 1 || e.Clips[0].Source != 1 {
		t.Fatal("plus did not append the hovered asset")
	}
	for i, id := range []string{"media-0", "media-1"} {
		r, ok := surface.Bounds(id)
		if !ok {
			t.Fatal(id)
		}
		x, y := r.X+r.W/2, r.Y+r.H/3
		want := e.Media[i].Poster.At(0, 0)
		if got := frame.At(int(x), int(y)); got != want {
			t.Fatalf("%s preview pixel %v, want %v", id, got, want)
		}
		for _, kind := range []string{"down", "up"} {
			if err := surface.Pointer(ui.PointerEvent{Kind: kind, X: x, Y: y}); err != nil {
				t.Fatal(err)
			}
		}
		if !e.source || e.asset != i {
			t.Fatalf("clicking %s did not select its source", id)
		}
	}
}

func TestTimelineFilmstripShowsTrimmedSourceRange(t *testing.T) {
	ff := findFFmpeg()
	if ff == "" {
		t.Skip("FFmpeg unavailable")
	}
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	err := runFFmpeg(ctx, ff, dir, "-f", "lavfi", "-i", "color=red:s=160x90:d=1[r];color=green:s=160x90:d=1[g];color=blue:s=160x90:d=1[b];[r][g][b]concat=n=3:v=1:a=0", "-c:v", "libx264", "colors.mp4")
	if err != nil {
		t.Fatal(err)
	}
	m, err := inspect(ctx, ff, filepath.Join(dir, "colors.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	e := editor{ctx: ctx, ffmpeg: ff, asset: -1, selection: 0, viewportHeight: 750}
	e.Media = []media{m}
	e.Clips = []clip{{Source: 0, In: time.Second, Out: 3 * time.Second}}
	var work func() func()
	e.env.RunTask = func(f func() func()) { work = f }
	s, err := ui.NewSurface(1220, 750, editorTheme())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	paint := func() image.Image {
		t.Helper()
		if err := s.Mount(e.view()); err != nil {
			t.Fatal(err)
		}
		frame, err := s.Render()
		if err != nil {
			t.Fatal(err)
		}
		return frame
	}
	paint()
	if work == nil {
		t.Fatal("missing filmstrip job")
	}
	work()()
	work = nil
	frame := paint()
	if work != nil {
		t.Fatal("filmstrip was decoded again on repaint")
	}
	track, _ := s.Bounds("track-clips")
	y := int(track.Y + 24)
	for _, tc := range []struct {
		x     float64
		green bool
	}{{.21, true}, {.81, false}} {
		r, g, b, _ := frame.At(int(track.X+track.W*tc.x), y).RGBA()
		if tc.green && (g <= r || g <= b) || !tc.green && (b <= r || b <= g) {
			t.Fatalf("wrong frame at %.2f: %d %d %d", tc.x, r, g, b)
		}
	}
}

func TestCompactIconRendering(t *testing.T) {
	surface, err := ui.NewSurface(32, 32, editorTheme())
	if err != nil {
		t.Fatal(err)
	}
	defer surface.Close()
	button := compactIconButton("undo", "撤销", "undo-2", nil).Width(32).Height(32).Variant(ui.Secondary)
	if err := surface.Mount(button); err != nil {
		t.Fatal(err)
	}
	for _, scale := range []int{1, 2} {
		frame, err := surface.RenderScaled(float64(scale), nil)
		if err != nil {
			t.Fatal(err)
		}
		var glyph image.Rectangle
		for y := 0; y < frame.Bounds().Dy(); y++ {
			for x := 0; x < frame.Bounds().Dx(); x++ {
				if frame.RGBAAt(x, y).R < 150 {
					glyph = glyph.Union(image.Rect(x, y, x+1, y+1))
				}
			}
		}
		if glyph.Empty() || !glyph.In(image.Rect(9*scale, 9*scale, 23*scale, 23*scale)) {
			t.Fatalf("unexpected icon bounds at scale %d: %v", scale, glyph)
		}
	}
}

func TestTitleBarIconsHaveClearBackground(t *testing.T) {
	for _, disabled := range []bool{false, true} {
		surface, err := ui.NewSurface(36, 32, editorTheme())
		if err != nil {
			t.Fatal(err)
		}
		defer surface.Close()
		if err := surface.Mount(titleBarIcon("save", "保存", "save", nil).Disabled(disabled)); err != nil {
			t.Fatal(err)
		}
		for _, event := range []string{"leave", "move", "down"} {
			if err := surface.Pointer(ui.PointerEvent{Kind: event, X: 18, Y: 16}); err != nil {
				t.Fatal(err)
			}
			frame, err := surface.Render()
			if err != nil {
				t.Fatal(err)
			}
			if got := frame.RGBAAt(6, 16); got != (color.RGBA{R: background.R, G: background.G, B: background.B, A: 255}) {
				t.Fatalf("disabled=%v event=%s: unexpected button fill %v", disabled, event, got)
			}
		}
	}
}

func TestDragTrackPlayhead(t *testing.T) {
	e := &editor{project: project{Media: []media{{Still: true}, {Still: true}}, Clips: []clip{{Out: time.Second}, {Source: 1, Out: time.Second}}}, viewportHeight: 750}
	s, err := ui.NewSurface(1220, 750, editorTheme())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	mount := func() {
		t.Helper()
		if err := s.Mount(e.view()); err != nil {
			t.Fatal(err)
		}
	}
	mount()
	r, _ := s.Bounds("track-clips")
	left, width := r.X+10, r.W-20
	event := func(kind string, x, y float64) {
		t.Helper()
		if err := s.Pointer(ui.PointerEvent{Kind: kind, X: x, Y: y}); err != nil {
			t.Fatal(err)
		}
		mount()
	}
	event("down", left, r.Y+20)
	event("move", left+width*.75, r.Y+r.H+8)
	if e.playhead != 1500*time.Millisecond || e.selection != 1 {
		t.Fatalf("drag position %v, selection %d", e.playhead, e.selection)
	}
	event("move", left-30, r.Y)
	if e.playhead != 0 {
		t.Fatal("drag did not clamp to start")
	}
	event("up", left+width+30, r.Y)
	event("move", left, r.Y+20)
	if e.playhead != 2*time.Second {
		t.Fatal("release did not retain final position")
	}
}

func TestWorkbenchDividerDrags(t *testing.T) {
	e := &editor{asset: -1, selection: -1, viewportHeight: 750}
	s, err := ui.NewSurface(1220, 750, editorTheme())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	mount := func() {
		t.Helper()
		if err := s.Mount(e.view()); err != nil {
			t.Fatal(err)
		}
	}
	bounds := func(id string) ui.Rect {
		t.Helper()
		r, ok := s.Bounds(id)
		if !ok {
			t.Fatal(id)
		}
		return r
	}
	drag := func(id string, dx, dy float64) {
		t.Helper()
		r := bounds(id + "/divider")
		x, y := r.X+r.W/2, r.Y+r.H/2
		for _, ev := range []ui.PointerEvent{{Kind: "down", X: x, Y: y}, {Kind: "move", X: x + dx, Y: y + dy}, {Kind: "up", X: x + dx, Y: y + dy}} {
			if err := s.Pointer(ev); err != nil {
				t.Fatal(err)
			}
			mount()
		}
	}
	mount()
	checkGrips := func(hovered string) {
		t.Helper()
		frame, err := s.Render()
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{"library-split", "inspector-split"} {
			r := bounds(id + "/divider")
			want := background
			if id == hovered {
				want = accent
			}
			pixel := color.NRGBAModel.Convert(frame.At(int(r.X+r.W/2), int(r.Y+r.H/2)))
			if pixel != want {
				t.Fatalf("%s while hovering %q: got %v, want %v", id, hovered, pixel, want)
			}
		}
	}
	checkGrips("")
	for _, id := range []string{"library-split", "inspector-split"} {
		r := bounds(id + "/divider")
		if err := s.Pointer(ui.PointerEvent{Kind: "move", X: r.X + r.W/2, Y: r.Y + 4}); err != nil {
			t.Fatal(err)
		}
		checkGrips(id)
	}
	if err := s.Pointer(ui.PointerEvent{Kind: "move", X: 0, Y: 0}); err != nil {
		t.Fatal(err)
	}
	checkGrips("")
	e.Layers = make([]videoLayer, 5)
	mount()
	before := bounds("video-layers")
	previewHeight := bounds("preview").H
	drag("timeline-split", 0, -2*mainTrackHeight)
	expanded := bounds("video-layers")
	fourth := bounds(layerID(2))
	if expanded.H != before.H+2*mainTrackHeight || bounds("preview").H != previewHeight-2*mainTrackHeight || fourth.Y+fourth.H > expanded.Y+expanded.H {
		t.Fatal("expanding the timeline should expose four full tracks", expanded, fourth)
	}
	drag("timeline-split", 0, 1000)
	if bounds("video-layers").H != mainTrackHeight {
		t.Fatal("collapsed timeline must keep one visible track")
	}
	drag("timeline-split", 0, -1000)
	if bounds("preview").H < 220 {
		t.Fatal("expanded timeline covered preview controls")
	}

	left, right := bounds("library").W, bounds("inspector").W
	drag("library-split", 42, 0)
	if bounds("library").W != left+42 || bounds("inspector").W != right {
		t.Fatal("left drag changed the wrong pane")
	}
	drag("inspector-split", -36, 0)
	if bounds("library").W != left+42 || bounds("inspector").W != right+36 {
		t.Fatal("right drag changed the wrong pane")
	}
	e.libraryCollapsed = true
	mount()
	drag("inspector-split", 12, 0)
	e.libraryCollapsed = false
	mount()
	if bounds("library").W != left+42 || bounds("inspector").W != right+24 {
		t.Fatal("collapse lost sidebar widths")
	}
	drag("library-split", 2000, 0)
	if bounds("preview").W < 384 || bounds("inspector").W != right+24 {
		t.Fatal("sidebar drag squeezed adjacent panes")
	}
}

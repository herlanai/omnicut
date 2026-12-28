package main

import (
	"context"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func TestVoiceControls(t *testing.T) {
	e := editor{config: defaultSettings(), viewportHeight: 650, viewportWidth: 980, selection: -1, asset: -1}
	e.openSettings()
	s, err := ui.NewSurface(980, 650, editorTheme())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	click := func(id string) {
		t.Helper()
		if err = s.Mount(e.view()); err != nil {
			t.Fatal(err)
		}
		r, ok := s.Bounds(id)
		if !ok || r.W <= 0 || r.Y+r.H > 650 {
			t.Fatal(id, r)
		}
		for _, kind := range []string{"down", "up"} {
			if err = s.Pointer(ui.PointerEvent{Kind: kind, X: r.X + r.W/2, Y: r.Y + r.H/2}); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, id := range []string{"settings-menu/voice", "engine-qwen3", "qwen-speaker/trigger", "qwen-speaker/option/Serena", "engine-kokoro", "next-voices", "prev-voices", "voice-speaker/trigger", "voice-speaker/option/80"} {
		click(id)
	}
	v := e.form.voice
	if v.Qwen != "Serena" {
		t.Fatal(v)
	}
	if v.Speaker != 80 || !v.local("zh") || !v.local("en") || v.local("ja") || e.config.Voice.local("zh") {
		t.Fatal(v)
	}
	path := filepath.Join(t.TempDir(), "settings.json")
	v.Speed = 115
	e.config.Voice = v
	if err = e.config.save(path); err != nil {
		t.Fatal(err)
	}
	saved, err := readSettingsFile(path)
	if err != nil || saved.Voice != v {
		t.Fatal(saved.Voice, err)
	}
}

func TestOfflineKokoro(t *testing.T) {
	if os.Getenv("OMNICUT_KOKORO") == "" || os.Getenv("OMNICUT_TTS") == "" {
		t.Skip("requires local Kokoro bundle")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	ff, dir := findFFmpeg(), t.TempDir()
	v := voiceSettings{Engine: "kokoro", Speaker: 3, Speed: 105}
	g := generation{voice: v, kind: "voice", language: "zh", words: "欢迎来到剪辑工作室。今天我们一起学习视频剪辑。"}
	m, err := g.render(ctx, ff, dir)
	if err != nil || !m.AudioOnly || m.Duration < time.Second {
		t.Fatal(m, err)
	}
	p := project{Media: []media{m}, Clips: []clip{{Out: m.Duration}}, Captions: captionTrack{Dub: true, Cues: []caption{
		{Language: "zh", End: time.Second, Text: "欢迎使用。"},
		{Language: "en", Start: time.Second, End: m.Duration, Text: "Welcome to the studio."},
	}}}
	v.Speaker = 80
	d := delivery{voice: v, end: m.Duration}
	if err = d.encode(ctx, ff, filepath.Join(dir, "dub.mp3"), p, exportMP3); err != nil {
		t.Fatal(err)
	}
}

func TestVoicePageCentered(t *testing.T) {
	e := editor{config: defaultSettings(), viewportWidth: 980, viewportHeight: 650, selection: -1, asset: -1}
	e.openSettings()
	e.form.section = "voice"
	e.form.voice.Engine = "kokoro"
	s, err := ui.NewSurface(980, 650, editorTheme())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, id := range []int{3, 102} {
		e.form.voice.Speaker = id
		if err := s.Mount(e.view()); err != nil {
			t.Fatal(err)
		}
		left, _ := s.Bounds("prev-voices")
		right, _ := s.Bounds("next-voices")
		for _, scale := range []float64{1, 2} {
			img, err := s.RenderScaled(scale, nil)
			if err != nil {
				t.Fatal(err)
			}
			var glyphs image.Rectangle
			for y := int(left.Y * scale); y < int((left.Y+left.H)*scale); y++ {
				for x := int((left.X + left.W + 2) * scale); x < int((right.X-2)*scale); x++ {
					if img.RGBAAt(x, y).R < 180 {
						glyphs = glyphs.Union(image.Rect(x, y, x+1, y+1))
					}
				}
			}
			dx := float64(glyphs.Min.X+glyphs.Max.X)/scale/2 - (left.X+left.W+right.X)/2
			dy := float64(glyphs.Min.Y+glyphs.Max.Y)/scale/2 - (left.Y + left.H/2)
			if glyphs.Empty() || math.Abs(dx) > 1.5 || math.Abs(dy) > 2 {
				t.Errorf("speaker %d scale %g page offset (%.1f, %.1f)", id, scale, dx, dy)
			}
		}
	}
}

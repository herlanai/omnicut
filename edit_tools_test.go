package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/motion/audio"
)

func TestStudioGenerationAndDelivery(t *testing.T) {
	ff := findFFmpeg()
	if ff == "" {
		t.Skip("missing ffmpeg")
	}
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	g := generation{kind: "music", score: audio.Arrangement{Style: audio.LoFi, Tempo: 120, Bars: 1, Seed: 13}, fps: 24, size: exportPreset{"test", "mp4", 320, 180}}
	song, err := g.render(ctx, ff, dir)
	if err != nil || !song.AudioOnly {
		t.Fatal("WAV", song, err)
	}
	g.kind = "video"
	v, err := g.render(ctx, ff, dir)
	if err != nil || v.AudioOnly || !v.Audio || v.Width != 320 {
		t.Fatal("video", v, err)
	}
	p := project{Media: []media{v, song}, Clips: []clip{{Out: 2 * time.Second}}, Layers: []videoLayer{{{Clip: clip{Source: 1, Out: time.Second}, Start: time.Second}}}, Captions: captionTrack{Cues: []caption{{Start: time.Second / 4, End: time.Second * 3 / 2, Text: "原文", Translation: "A & B"}}}}
	d := delivery{start: time.Second / 2, end: time.Second * 5 / 4, loudness: "-16"}
	for _, ext := range []string{"srt", "vtt", "mp4", "mp3"} {
		preset := g.size
		preset.extension = ext
		path := filepath.Join(dir, "cut."+ext)
		if err := d.encode(ctx, ff, path, p, preset); err != nil {
			t.Fatal(ext, err)
		}
		if ext == "srt" || ext == "vtt" {
			b, err := os.ReadFile(path)
			if err != nil || ext == "srt" && !strings.Contains(string(b), "00:00:00,000 --> 00:00:00,750\nA & B") || ext == "vtt" && !strings.Contains(string(b), "00:00:00.000 --> 00:00:00.750\nA &amp; B") {
				t.Fatal(string(b), err)
			}
		} else {
			m, err := inspect(ctx, ff, path)
			if err != nil || !m.Audio || m.Duration < 700*time.Millisecond || m.Duration > 900*time.Millisecond {
				t.Fatal(ext, m.Duration, err)
			}
		}
	}
	p.Notes = timelineNotes{In: d.start, Out: d.end, Marks: []time.Duration{time.Second}}
	file := filepath.Join(dir, "notes.omnicut")
	if err := p.save(file); err != nil {
		t.Fatal(err)
	}
	restored, err := loadProject(ctx, ff, file)
	if err != nil || len(restored.Notes.Marks) != 1 || restored.Notes.Out != d.end {
		t.Fatal(err)
	}
}

func TestStudioTranscriptAndRange(t *testing.T) {
	c := clip{Out: 2 * time.Second}
	e := editor{project: project{Media: []media{{Still: true, Duration: c.Out}}, Clips: []clip{c, c}, Captions: captionTrack{Cues: []caption{{Start: time.Second / 2, End: time.Second, Text: "你好", Translation: "hello"}}}}, viewportWidth: 980, viewportHeight: 650, asset: -1, selection: -1, projectTab: true, ffmpeg: "ffmpeg"}
	s, err := ui.NewSurface(980, 650, editorTheme())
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
	click := func(id string) {
		t.Helper()
		r, ok := s.Bounds(id)
		if !ok || r.W <= 0 || r.Y+r.H > 650 {
			t.Fatal(id, r)
		}
		for _, kind := range []string{"down", "up"} {
			if err := s.Pointer(ui.PointerEvent{Kind: kind, X: r.X + r.W/2, Y: r.Y + r.H/2}); err != nil {
				t.Fatal(err)
			}
			mount()
		}
	}
	mount()
	click("tools-tab")
	click("open-generator")
	if e.generator == nil {
		t.Fatal("generator did not open")
	}
	click("generator-cancel")
	e.seek(time.Second)
	mount()
	click("set-in")
	click("mark")
	if len(e.Notes.Marks) != 1 || e.Notes.In != time.Second {
		t.Fatal(e.Notes)
	}
	e.transcriptQuery.Set("HELLO")
	mount()
	if _, ok := s.Bounds("transcript-1-jump"); !ok {
		t.Fatal("translated search")
	}
	e.cutSentence(e.timelineCaptions()[1])
	if len(e.Clips) != 3 || e.Clips[0] != c || len(e.timelineCaptions()) != 1 {
		t.Fatal(e.Clips)
	}
	e.history(&e.undo, &e.redo)
	if len(e.timelineCaptions()) != 2 {
		t.Fatal("undo")
	}
	click("export")
	if _, ok := s.Bounds("range-only"); !ok || !e.rangeOnly {
		t.Fatal("missing range option")
	}
}

func TestTranscriptConsentAndImport(t *testing.T) {
	p := project{Media: []media{{Still: true, Duration: 5 * time.Second}, {Still: true, Duration: 2 * time.Second}}, Clips: []clip{{In: time.Second, Out: 3 * time.Second}, {Source: 1, Out: 2 * time.Second}}}
	data := []byte("WEBVTT\n\n00:01.000 --> 00:02.250\nA &amp; B\n\n00:03.000 --> 00:03.500\nElse\n")
	track, err := p.importedCaptions(data, "en")
	if err != nil || len(track.Cues) != 3 || track.Cues[0].Start != 2*time.Second || track.Cues[1].End != 250*time.Millisecond || track.Cues[1].Text != "A & B" {
		t.Fatal(track, err)
	}
	p.Captions = track
	p.Notes = timelineNotes{In: 2 * time.Second, Out: 3 * time.Second}
	e := editor{project: p}
	if len(e.chatContext("剪辑", "codex").Transcript) != 0 {
		t.Fatal("transcript sent implicitly")
	}
	q := e.chatContext("@字幕 剪辑", "codex")
	if len(q.Transcript) != 1 || q.Transcript[0].Clip != 2 || q.Transcript[0].End != 250 {
		t.Fatal(q.Transcript)
	}
	if _, err := p.importedCaptions([]byte("1\n00:00:00,000 --> 00:00:02,000\na\n\n2\n00:00:01,000 --> 00:00:03,000\nb"), "en"); err == nil {
		t.Fatal("overlap")
	}
	n := timelineNotes{Marks: []time.Duration{time.Second}}.withBars(time.Second, audio.Arrangement{Bars: 3, Tempo: 120})
	if len(n.Marks) != 3 || n.Marks[2] != 5*time.Second {
		t.Fatal(n)
	}
}

func TestSceneBoundariesAndVoice(t *testing.T) {
	ff := findFFmpeg()
	if ff == "" {
		t.Skip("missing ffmpeg")
	}
	dir := t.TempDir()
	ctx := context.Background()
	if err := runFFmpeg(ctx, ff, dir, "-f", "lavfi", "-i", "color=black:s=160x90:r=25:d=0.72", "-f", "lavfi", "-i", "color=white:s=160x90:r=25:d=1", "-filter_complex", "[0:v][1:v]concat=n=2:v=1:a=0", "-c:v", "libx264", "scene.mp4"); err != nil {
		t.Fatal(err)
	}
	m, err := inspect(ctx, ff, filepath.Join(dir, "scene.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	info, err := analyzeSignals(ctx, ff, m, clip{Out: m.Duration}, 1, true)
	if err != nil || len(info.SceneCutsMS) != 1 || info.SceneCutsMS[0] != 720 {
		t.Fatal(info, err)
	}
	if os.Getenv("OMNICUT_TEST_SPEECH") != "" {
		voice, err := (generation{kind: "voice", words: "Welcome to the editing studio.", language: "en"}).render(ctx, ff, dir)
		if err != nil || !voice.AudioOnly || voice.Duration < time.Second {
			t.Fatal(voice, err)
		}
	}
}

package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAIEditUsesRelativeClipTimeAndRejectsInvalidCuts(t *testing.T) {
	source := clip{Source: 3, In: 5 * time.Second, Out: 7 * time.Second}
	result, err := resolveEdit([]clip{source}, modelEdit{Cuts: []plannedCut{{Clip: 1, cutRange: cutRange{StartMS: 500, EndMS: 1500}}}})
	if err != nil {
		t.Fatal(err)
	}
	if c := result.Clips[0]; c.Source != 3 || c.In != 5500*time.Millisecond || c.Out != 6500*time.Millisecond {
		t.Fatalf("incorrect source range: %+v", c)
	}
	for _, bad := range []plannedCut{
		{Clip: 2, cutRange: cutRange{0, 1000}},
		{Clip: 1, cutRange: cutRange{0, 2100}},
		{Clip: 1, cutRange: cutRange{50, 60}},
	} {
		if _, err := resolveEdit([]clip{source}, modelEdit{Cuts: []plannedCut{bad}}); err == nil {
			t.Fatalf("accepted invalid AI cut: %+v", bad)
		}
	}
}

func TestLocalAICut(t *testing.T) {
	model := os.Getenv("OMNICUT_TEST_OLLAMA")
	if model == "" {
		t.Skip("set OMNICUT_TEST_OLLAMA to exercise a locally installed model")
	}
	ffmpeg := findFFmpeg()
	if ffmpeg == "" {
		t.Fatal("FFmpeg is required for the AI integration check")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	dir := t.TempDir()
	if err := runFFmpeg(ctx, ffmpeg, dir,
		"-f", "lavfi", "-i", "color=black:size=320x180:rate=30:duration=1",
		"-f", "lavfi", "-i", "color=white:size=320x180:rate=30:duration=2",
		"-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo", "-filter_complex", "[0:v][1:v]concat=n=2:v=1:a=0[v]",
		"-map", "[v]", "-map", "2:a", "-t", "3", "-c:v", "libx264", "-c:a", "aac", "test.mp4",
	); err != nil {
		t.Fatal(err)
	}
	m, err := inspect(ctx, ffmpeg, filepath.Join(dir, "test.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	p := project{Media: []media{m}}
	report, err := analyzeClip(ctx, ffmpeg, m, clip{Out: m.Duration}, 1)
	if err != nil || len(report.Silences) == 0 || len(report.SceneCutsMS) == 0 {
		t.Fatalf("missing analysis signals: %+v, %v", report, err)
	}
	t.Logf("silence: %v; scene: %v", report.Silences, report.SceneCutsMS)
	draft, err := makeEditPlan(ctx, ffmpeg, model, "仅保留第 1 个片段开头的 1 秒，剪辑范围从 0 毫秒到 1000 毫秒。", p)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("model edit: %+v", draft)
	if draft.duration() != time.Second || draft.Clips[0].In != 0 {
		t.Fatalf("AI did not follow the one-second cut: %+v", draft)
	}
	p.Clips = draft.Clips
	output := filepath.Join(dir, "ai-edit.mp4")
	if err := encode(ctx, ffmpeg, output, p, export1080p); err != nil {
		t.Fatal(err)
	}
	exported, err := inspect(ctx, ffmpeg, output)
	if err != nil || exported.Width != 1920 || exported.Height != 1080 ||
		exported.Duration < time.Second || exported.Duration > 1100*time.Millisecond {
		t.Fatalf("unexpected AI export: %+v, %v", exported, err)
	}
}

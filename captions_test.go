package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCaptionsFollowTimelineEdits(t *testing.T) {
	p := project{Media: []media{{Duration: 5 * time.Second}}, Clips: []clip{{In: time.Second, Out: 4 * time.Second}}, Captions: captionTrack{Cues: []caption{{Start: 2 * time.Second, End: 4 * time.Second, Text: "test", Language: "en"}}}}
	if !p.split(0, 2*time.Second) {
		t.Fatal("split")
	}
	if got := p.timelineCaptions(); !slices.Equal(got, []timedCaption{{0, time.Second, 3 * time.Second}}) {
		t.Fatal(got)
	}
	if !p.moveClip(0, 1) {
		t.Fatal("move")
	}
	if got := p.timelineCaptions(); !slices.Equal(got, []timedCaption{{0, 0, time.Second}, {0, 2 * time.Second, 3 * time.Second}}) {
		t.Fatal(got)
	}
	config := defaultSettings()
	config.Backend = "codebuddy"
	config.CodeBuddyPath = filepath.Join(t.TempDir(), "translate")
	if err := os.WriteFile(config.CodeBuddyPath, []byte("#!/bin/sh\ngrep -q test || exit 1\nprintf '%s' '{\"translations\":[\"测试\"]}'"), 0700); err != nil {
		t.Fatal(err)
	}
	translated, err := p.Captions.translated(context.Background(), config, "zh")
	if err != nil || translated.Cues[0].display() != "测试" || p.Captions.Cues[0].display() != "test" {
		t.Fatal(translated, err)
	}
}

func TestCaptionSpeechExport(t *testing.T) {
	audio := os.Getenv("OMNICUT_TEST_SPEECH")
	if audio == "" {
		t.Skip("set OMNICUT_TEST_SPEECH to a spoken English recording")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	ff := findFFmpeg()
	dir := t.TempDir()
	path := filepath.Join(dir, "source.mp4")
	if err := runFFmpeg(ctx, ff, dir, "-f", "lavfi", "-i", "color=s=320x180:r=30", "-i", audio, "-shortest", "-c:v", "libx264", "-c:a", "aac", path); err != nil {
		t.Fatal(err)
	}
	m, err := inspect(ctx, ff, path)
	if err != nil {
		t.Fatal(err)
	}
	p := project{Media: []media{m}, Clips: []clip{{Out: m.Duration}}}
	p.Captions, err = recognizeCaptions(ctx, ff, p, "en")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("recognized %d cues, first %q", len(p.Captions.Cues), p.Captions.Cues[0].Text)
	p.Captions.Dub = true
	doc := filepath.Join(dir, "captions.omnicut")
	if err = p.save(doc); err != nil {
		t.Fatal(err)
	}
	restored, err := loadProject(ctx, ff, doc)
	if err != nil || !restored.Captions.Dub || !slices.Equal(p.Captions.Cues, restored.Captions.Cues) {
		t.Fatal("caption round trip", err)
	}
	output := filepath.Join(dir, "captioned.mp4")
	if err = encode(ctx, ff, output, p, export720p); err != nil {
		t.Fatal(err)
	}
	data, err := exec.CommandContext(ctx, ff, "-v", "error", "-i", output, "-map", "0:s:0", "-f", "srt", "-").Output()
	if err != nil || !strings.Contains(string(data), strings.TrimSpace(p.Captions.Cues[0].Text)) {
		t.Fatal("missing subtitle stream", err, string(data))
	}
	if err = encode(ctx, ff, filepath.Join(dir, "dubbed.mp3"), p, exportMP3); err != nil {
		t.Fatal(err)
	}
}

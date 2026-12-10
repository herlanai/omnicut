package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRecordingStopImportAndEdit(t *testing.T) {
	ff := findFFmpeg()
	if ff == "" {
		t.Skip("FFmpeg unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	dir := t.TempDir()
	if err := runFFmpeg(ctx, ff, dir, "-f", "lavfi", "-i", "color=s=320x180:r=30", "-t", "1", "-c:v", "libx264", "source.mp4"); err != nil {
		t.Fatal(err)
	}
	helper := filepath.Join(dir, "fixture")
	t.Setenv("OMNICUT_CAPTURE_FIXTURE", filepath.Join(dir, "source.mp4"))
	script := "#!/bin/sh\n[ \"$2:$3:$4:$5:$6:$7:$8\" = on:off:region:rounded:large:on:on ] || exit 1\necho ready\ncat >/dev/null\ncp \"$OMNICUT_CAPTURE_FIXTURE\" \"$1\"\n"
	if err := os.WriteFile(helper, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	path, err := recordScreen(ctx, helper, dir, recordingOptions{camera: true, mouseRay: true, clickZoom: true, mode: "region", shape: "rounded", size: "large"}, stop, func(int) { close(stop) })
	if err != nil {
		t.Fatal(err)
	}
	m, err := inspect(ctx, ff, path)
	if err != nil {
		t.Fatal(err)
	}
	e := editor{ctx: ctx, asset: -1, selection: -1}
	e.addImportedMedia(m, true)
	if e.asset != 0 || !e.source || e.frame == nil || !e.dirty {
		t.Fatal("recording not available for source preview")
	}
	e.env.RunTask = func(func() func()) {}
	e.addMedia(e.asset)
	e.seek(500 * time.Millisecond)
	e.split()
	if len(e.Clips) != 2 || e.Clips[1].In != 500*time.Millisecond {
		t.Fatal("recording not editable")
	}
}

func TestFailedRecordingLeavesNoAsset(t *testing.T) {
	path, err := recordScreen(context.Background(), "/usr/bin/false", t.TempDir(), recordingOptions{}, make(chan struct{}), func(int) {})
	if err == nil || path != "" {
		t.Fatal("failed recording returned a media path")
	}
}

func TestRecordingSelectionCancelled(t *testing.T) {
	dir := t.TempDir()
	helper := filepath.Join(t.TempDir(), "picker")
	if err := os.WriteFile(helper, []byte("#!/bin/sh\nexit 2\n"), 0700); err != nil {
		t.Fatal(err)
	}
	path, err := recordScreen(context.Background(), helper, dir, recordingOptions{mode: "window"}, make(chan struct{}), func(int) { t.Fatal("unexpected progress") })
	if !errors.Is(err, errSelectionCancelled) || path != "" {
		t.Fatalf("cancel returned %q, %v", path, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("cancel left files: %v, %v", entries, err)
	}
}

func TestRecordingStatusMenu(t *testing.T) {
	e := editor{ffmpeg: "ffmpeg"}
	e.handleMenu("new-recording")
	if !e.recordDialogOpen || !e.statusMenuState().locked {
		t.Fatal("menu did not open recording options")
	}
	e.recordDialogOpen = false
	r := &recordingSession{stop: make(chan struct{})}
	e.recording, e.busy = r, true
	if !e.statusMenuState().canStop {
		t.Fatal("recording cannot be stopped")
	}
	e.handleMenu("stop-recording")
	e.handleMenu("stop-recording")
	if !r.stopping || e.statusMenuState().canStop {
		t.Fatal("duplicate stop enabled")
	}
}

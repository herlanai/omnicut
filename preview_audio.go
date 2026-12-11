package main

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

// Snapshot the audio commands on the UI thread. A seek can then replace the
// timeline while the previous decoder is still shutting down.
func (e *editor) previewAudio(at time.Duration) [][]string {
	if e.source {
		m := e.Media[e.asset]
		if !m.Audio || at >= m.Duration {
			return nil
		}
		return [][]string{audioSegment(m, clip{In: at, Out: m.Duration})}
	}

	var segments [][]string
	hasAudio := false
	for _, span := range e.renderIntervals() {
		if span.end <= at {
			continue
		}
		span.start = max(span.start, at)
		if span.main >= 0 && !e.MutedLayers[0] && e.Media[e.Clips[span.main].Source].Audio {
			hasAudio = true
		}
		for _, overlay := range span.overlays {
			if !e.MutedLayers[overlay.level] && e.Media[overlay.Clip.Source].Audio {
				hasAudio = true
			}
		}
		// The lossless export path already handles trims, silence and layer mixes.
		segments = append(segments, e.segmentArgs(exportMP3, span))
	}
	if !hasAudio {
		return nil
	}
	return segments
}

func decodePreviewAudio(ctx context.Context, ffmpeg string, segments [][]string, out io.Writer) error {
	for _, args := range segments {
		if err := ctx.Err(); err != nil {
			return err
		}
		command := append([]string{"-nostdin", "-v", "error"}, args...)
		command = append(command, "-f", "s16le", "pipe:1")
		cmd := exec.CommandContext(ctx, ffmpeg, command...)
		cmd.Stdout = out
		var diagnostics strings.Builder
		cmd.Stderr = &diagnostics
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("音频解码失败：%w %s", err, strings.TrimSpace(diagnostics.String()))
		}
	}
	return nil
}

// Keep one output device open across cuts. AudioToolbox paces the PCM stream,
// and pipe backpressure bounds decoding even for long recordings.
func playPreviewAudio(ctx context.Context, ffmpeg string, segments [][]string) error {
	output := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-v", "error",
		"-probesize", "32", "-analyzeduration", "0", "-f", "s16le", "-ar", "48000", "-ac", "2",
		"-i", "pipe:0", "-f", "audiotoolbox", "default")
	var diagnostics strings.Builder
	output.Stderr = &diagnostics
	pipe, err := output.StdinPipe()
	if err != nil {
		return err
	}
	if err := output.Start(); err != nil {
		pipe.Close()
		return err
	}
	decodeErr := decodePreviewAudio(ctx, ffmpeg, segments, pipe)
	pipe.Close()
	if err := output.Wait(); err != nil {
		return fmt.Errorf("音频输出失败：%w %s", err, strings.TrimSpace(diagnostics.String()))
	}
	return decodeErr
}

func (e *editor) startPreviewAudio(at time.Duration) {
	if e.ffmpeg == "" {
		return
	}
	segments := e.previewAudio(at)
	if len(segments) == 0 {
		return
	}
	ctx, cancel := context.WithCancel(e.ctx)
	e.audioCancel = cancel
	ffmpeg := e.ffmpeg
	e.env.RunTask(func() func() {
		err := playPreviewAudio(ctx, ffmpeg, segments)
		return func() {
			if ctx.Err() == nil && err != nil {
				e.status = err.Error()
			}
			cancel()
		}
	})
}

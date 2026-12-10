package main

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Encode intervals with a constant pair of active sources before concatenating them.
type renderInterval struct {
	start, end, mainStart time.Duration
	main                  int
	overlays              []overlayClip
}

func (p project) renderIntervals() []renderInterval {
	bounds := []time.Duration{0}
	var pos time.Duration
	for _, c := range p.Clips {
		pos += c.length()
		bounds = append(bounds, pos)
	}
	for _, l := range p.Layers {
		for _, o := range l {
			bounds = append(bounds, o.Start, o.end())
		}
	}
	slices.Sort(bounds)
	bounds = slices.Compact(bounds)
	var spans []renderInterval
	mainIndex := 0
	var mainStart time.Duration
	for i := 1; i < len(bounds); i++ {
		a, b := bounds[i-1], bounds[i]
		for mainIndex < len(p.Clips) && a >= mainStart+p.Clips[mainIndex].length() {
			mainStart += p.Clips[mainIndex].length()
			mainIndex++
		}
		idx := mainIndex
		if idx == len(p.Clips) {
			idx = -1
		}
		span := renderInterval{start: a, end: b, mainStart: mainStart, main: idx}
		for _, l := range p.Layers {
			if i := l.at(a); i >= 0 {
				span.overlays = append(span.overlays, l[i])
			}
		}
		spans = append(spans, span)
	}
	return spans
}
func (p project) segmentArgs(preset exportPreset, span renderInterval) []string {
	duration := span.end - span.start
	var base media
	var cut clip
	if span.main >= 0 {
		cut = p.Clips[span.main]
		cut.In += span.start - span.mainStart
		cut.Out = cut.In + duration
		base = p.Media[cut.Source]
		if len(span.overlays) == 0 {
			if preset.extension == "mp3" {
				return audioSegment(base, cut)
			}
			return preset.videoSegment(base, cut)
		}
	}
	video := preset.extension == "mp4"
	var args []string
	addInput := func(m media, at time.Duration) {
		if m.Path == "" {
			args = append(args, "-f", "lavfi", "-i", fmt.Sprintf("color=black:s=%dx%d:r=30", max(2, preset.width), max(2, preset.height)))
			return
		}
		if m.Still {
			args = append(args, "-loop", "1", "-framerate", "30")
		} else {
			args = append(args, "-ss", seconds(at))
		}
		args = append(args, "-i", m.Path)
	}
	addInput(base, cut.In)
	var audioInputs []int
	if base.Audio {
		audioInputs = append(audioInputs, 0)
	}
	var graph string
	if video {
		graph = "[0:V:0]" + preset.videoFilter() + "[base0];"
	}
	for j, o := range span.overlays {
		idx := j + 1
		m := p.Media[o.Clip.Source]
		addInput(m, o.Clip.In+(span.start-o.Start))
		if m.Audio {
			audioInputs = append(audioInputs, idx)
		}
		if video {
			graph += fmt.Sprintf("[%d:V:0]fps=30,scale=%d:%d:force_original_aspect_ratio=decrease:force_divisible_by=2,setsar=1[top%d];[base%d][top%d]overlay=x=(W-w)/2:y=(H-h)/2[base%d];", idx, preset.width, preset.height, idx, j, idx, idx)
		}
	}
	var audio string
	switch len(audioInputs) {
	case 0:
		args = append(args, "-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo")
		audio = fmt.Sprintf("%d:a:0", len(span.overlays)+1)
	case 1:
		audio = fmt.Sprintf("%d:a:0", audioInputs[0])
	default:
		var mix strings.Builder
		for _, idx := range audioInputs {
			fmt.Fprintf(&mix, "[%d:a:0]", idx)
		}
		graph += fmt.Sprintf("%samix=inputs=%d:duration=longest,apad[a];", mix.String(), len(audioInputs))
		audio = "[a]"
	}
	if graph != "" {
		args = append(args, "-filter_complex", graph[:len(graph)-1])
	}
	if video {
		args = append(args, "-map", fmt.Sprintf("[base%d]", len(span.overlays)), "-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", "-c:a", "aac")
	} else {
		args = append(args, "-vn", "-c:a", "pcm_s16le")
	}
	if audio != "[a]" {
		args = append(args, "-af", "apad")
	}
	return append(args, "-map", audio, "-ar", "48000", "-ac", "2", "-t", seconds(duration))
}

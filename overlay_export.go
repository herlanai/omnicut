package main

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

type activeLayer struct {
	overlayClip
	level int
}

// Encode intervals with a constant set of active sources before concatenating them.
type renderInterval struct {
	start, end, mainStart time.Duration
	main                  int
	overlays              []activeLayer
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
		// A song on the bottom track needs a separate black video input.
		if idx >= 0 && p.Media[p.Clips[idx].Source].AudioOnly {
			span.main = -1
			if !p.MutedLayers[0] {
				span.overlays = append(span.overlays, activeLayer{overlayClip{p.Clips[idx], mainStart}, 0})
			}
		}
		for level, l := range p.Layers {
			if i := l.at(a); i >= 0 {
				if p.MutedLayers[level+1] && p.Media[l[i].Clip.Source].AudioOnly {
					continue
				}
				span.overlays = append(span.overlays, activeLayer{l[i], level + 1})
			}
		}
		spans = append(spans, span)
	}
	return spans
}
func (p project) segmentArgs(preset exportPreset, span renderInterval) []string {
	fps := p.frameRate()
	duration := span.end - span.start
	var base media
	var cut clip
	if span.main >= 0 {
		cut = p.Clips[span.main]
		cut.In += span.start - span.mainStart
		cut.Out = cut.In + duration
		base = p.Media[cut.Source]
		base.Audio = base.Audio && !p.MutedLayers[0]
		if len(span.overlays) == 0 {
			if preset.extension == "mp3" {
				return audioSegment(base, cut)
			}
			return preset.videoSegment(base, cut, fps)
		}
	}
	video := preset.extension == "mp4"
	var args []string
	addInput := func(m media, at time.Duration) {
		if m.Path == "" {
			args = append(args, "-f", "lavfi", "-i", fmt.Sprintf("color=black:s=%dx%d:r=%d", max(2, preset.width), max(2, preset.height), fps))
			return
		}
		if m.Still {
			args = append(args, "-loop", "1", "-framerate", fmt.Sprint(fps))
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
		graph = "[0:V:0]" + preset.videoFilter(fps) + "[base0];"
	}
	lastVideo := 0
	for j, o := range span.overlays {
		idx := j + 1
		m := p.Media[o.Clip.Source]
		addInput(m, o.Clip.In+(span.start-o.Start))
		if m.Audio && !p.MutedLayers[o.level] {
			audioInputs = append(audioInputs, idx)
		}
		if video && !m.AudioOnly {
			graph += fmt.Sprintf("[%d:V:0]fps=%d,scale=%d:%d:force_original_aspect_ratio=decrease:force_divisible_by=2,setsar=1[top%d];[base%d][top%d]overlay=x=(W-w)/2:y=(H-h)/2[base%d];", idx, fps, preset.width, preset.height, idx, lastVideo, idx, idx)
			lastVideo = idx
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
		args = append(args, "-map", fmt.Sprintf("[base%d]", lastVideo), "-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", "-c:a", "aac")
	} else {
		args = append(args, "-vn", "-c:a", "pcm_s16le")
	}
	if audio != "[a]" {
		args = append(args, "-af", "apad")
	}
	return append(args, "-map", audio, "-ar", "48000", "-ac", "2", "-t", seconds(duration))
}

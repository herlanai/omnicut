package main

import (
	"fmt"
	"html"
	"strings"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

type delivery struct {
	voice      voiceSettings
	start, end time.Duration
	loudness   string
}

func (d delivery) captions(p project) []timedCaption {
	lines := p.timelineCaptions()
	kept := lines[:0]
	for _, l := range lines {
		l.start = max(l.start, d.start) - d.start
		l.end = min(l.end, d.end) - d.start
		if l.end > l.start {
			kept = append(kept, l)
		}
	}
	return kept
}

func subtitleData(t captionTrack, lines []timedCaption, vtt bool) []byte {
	var b strings.Builder
	stamp := subtitleTime
	if vtt {
		b.WriteString("WEBVTT\n\n")
		stamp = func(d time.Duration) string { return strings.Replace(subtitleTime(d), ",", ".", 1) }
	}
	for i, line := range lines {
		text := strings.Join(strings.Fields(t.Cues[line.index].display()), " ")
		if vtt {
			text = html.EscapeString(text)
		}
		fmt.Fprintf(&b, "%d\n%s --> %s\n%s\n\n", i+1, stamp(line.start), stamp(line.end), text)
	}
	return []byte(b.String())
}

func (e *editor) deliveryOptions() delivery {
	d := delivery{voice: e.config.Voice, end: e.duration(), loudness: e.loudness.Value}
	if e.rangeOnly && e.Notes.valid(d.end) {
		d.start, d.end = e.Notes.In, e.Notes.Out
	}
	return d
}

func (e *editor) exportControls() *ui.Element {
	if e.loudness.Value == "" {
		e.loudness.Value = "off"
	}
	opts := []ui.Option{{ID: "off", Label: "保留原响度"}, {ID: "-14", Label: "网络视频 · −14 LUFS"}, {ID: "-16", Label: "播客 · −16 LUFS"}, {ID: "-23", Label: "广播 · −23 LUFS"}}
	items := []*ui.Element{ui.Select("loudness", "目标响度", &e.loudness, opts, func(v string) { e.loudness.Value = v })}
	if e.Notes.valid(e.duration()) {
		items = append(items, ui.Checkbox("range-only", "仅导出 "+timecode(e.Notes.In)+" — "+timecode(e.Notes.Out), e.rangeOnly, func(v bool) { e.rangeOnly = v }))
	}
	return ui.Column("export-options", items...).Gap(6)
}

func (e *editor) subtitleExports() *ui.Element {
	disabled := len(e.deliveryOptions().captions(e.project)) == 0
	return ui.Row("export-subtitles", label("export-subtitles-label", "独立字幕").Grow(1),
		action("export-srt", "SRT", 90, disabled, func() { e.export(exportPreset{name: "SRT 字幕", extension: "srt"}) }).Variant(ui.Secondary),
		action("export-vtt", "WebVTT", 110, disabled, func() { e.export(exportPreset{name: "WebVTT 字幕", extension: "vtt"}) }).Variant(ui.Secondary)).Height(32)
}

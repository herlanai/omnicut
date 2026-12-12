package main

import (
	"fmt"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"slices"
	"strconv"
	"strings"
	"time"
)

type textDraft struct {
	index          int
	cue            caption
	maxEnd         time.Duration
	text, duration *ui.TextBuffer
	message        string
}

func (e *editor) editCue(at time.Duration) {
	i, offset := e.clipAt(at)
	if i < 0 || offset >= e.Clips[i].length() {
		e.status = "请把播放头移到主轨片段内"
		return
	}
	e.seek(at)
	c := e.Clips[i]
	start := c.In + offset
	idx := e.Captions.from(c.Source, start)
	d := &textDraft{index: -1, maxEnd: c.Out, cue: caption{Source: c.Source, Start: start, Language: "zh"}}
	if idx < len(e.Captions.Cues) && e.Captions.Cues[idx].Source == c.Source {
		next := e.Captions.Cues[idx]
		if next.Start <= start {
			d.index, d.cue = idx, next
			d.maxEnd = e.Media[c.Source].Duration
			if idx+1 < len(e.Captions.Cues) && e.Captions.Cues[idx+1].Source == c.Source {
				d.maxEnd = e.Captions.Cues[idx+1].Start
			}
		} else {
			d.maxEnd = min(d.maxEnd, next.Start)
		}
	}
	if d.index < 0 {
		d.cue.End = min(d.maxEnd, start+3*time.Second)
	}
	d.text = ui.NewTextBuffer(d.cue.display())
	d.duration = ui.NewTextBuffer(strconv.FormatFloat((d.cue.End - d.cue.Start).Seconds(), 'f', -1, 64))
	e.textDraft = d
}
func (e *editor) textDialog() *ui.Element {
	d := e.textDraft
	if d == nil {
		return appDialog("text-dialog", "添加字幕", false, nil)
	}
	close := func() { e.textDraft = nil }
	apply := func(remove bool) {
		t := e.Captions
		t.Cues = slices.Clone(t.Cues)
		if remove {
			t.Cues = slices.Delete(t.Cues, d.index, d.index+1)
		} else {
			text := strings.TrimSpace(d.text.String())
			seconds, err := strconv.ParseFloat(strings.TrimSpace(d.duration.String()), 64)
			if text == "" || err != nil || !(seconds > 0 && seconds <= (d.maxEnd-d.cue.Start).Seconds()) {
				d.message = "请输入字幕，时长须大于零且不能超过可用区间"
				return
			}
			cue := d.cue
			cue.End = cue.Start + time.Duration(seconds*float64(time.Second))
			if cue.Translation != "" {
				cue.Translation = text
			} else {
				cue.Text = text
			}
			if d.index >= 0 {
				t.Cues[d.index] = cue
			} else {
				t.Cues = slices.Insert(t.Cues, t.from(cue.Source, cue.Start), cue)
			}
		}
		if err := t.validate(e.Media); err != nil {
			d.message = err.Error()
			return
		}
		e.recordTimeline(e.timelineState())
		e.Captions = t
		e.status = "字幕轨已更新"
		close()
	}
	title := "添加字幕"
	if d.index >= 0 {
		title = "编辑字幕"
	}
	return appDialog("text-dialog", title, true, close,
		ui.Textarea("cue-text", "字幕文本", d.text).Placeholder("输入字幕文字…").Height(72),
		label("cue-range", fmt.Sprintf("时长（秒） · 最长 %.3f 秒", (d.maxEnd-d.cue.Start).Seconds())),
		ui.Input("cue-duration", "时长", d.duration),
		label("cue-note", "字幕跟随源片段，重复使用的同一段素材会同步更新。").Wrap(true),
		label("cue-error", d.message).Wrap(true),
		ui.Row("cue-actions", action("cue-delete", "删除", 68, d.index < 0, func() { apply(true) }).Variant(ui.Ghost), spacer("cue-gap"), action("cue-cancel", "取消", 68, false, close).Variant(ui.Secondary), action("cue-save", "确定", 68, false, func() { apply(false) }))).Width(400).AutoFocus("cue-text")
}

func (e *editor) captionLane(w timeWindow) *ui.Element {
	lane := ui.Canvas("caption-lane", "字幕轨", func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, inset, 4)
		lines := e.timelineCaptions()
		if len(lines) == 0 {
			p.StyledText(r.X+12, r.Y+20, "点击轨道添加字幕", ui.TextSpan{}, 11, muted)
		}
		for _, line := range lines {
			box, ok := w.visible(r, line.start, line.end)
			if !ok {
				continue
			}
			p.Fill(box, layerPurple, 4)
			if room := int((box.W - 10) / 13); room > 0 {
				p.StyledText(box.X+5, box.Y+16, shortName(e.Captions.Cues[line.index].display(), room), ui.TextSpan{}, 12, rgb(0xffffff))
			}
		}
		if !e.source && e.duration() > 0 {
			w.head(p, r, e.playhead)
		}
	}).Grow(1).Height(32)
	if !e.busy && len(e.Clips) > 0 {
		lane.OnPointer(func(ev ui.PointerEvent, r ui.Rect) {
			if ev.Kind == "up" {
				e.editCue(w.at(r, ev.X))
			}
		})
	}
	return lane
}

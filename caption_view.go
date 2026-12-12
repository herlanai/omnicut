package main

import (
	"context"
	"fmt"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

type captionForm struct {
	source, target ui.SelectState
	dub            bool
	message        string
	cancel         context.CancelFunc
}

var subtitleLanguages = []ui.Option{{ID: "zh", Label: "中文"}, {ID: "en", Label: "英语"}, {ID: "ja", Label: "日语"}, {ID: "ko", Label: "韩语"}, {ID: "fr", Label: "法语"}, {ID: "de", Label: "德语"}, {ID: "es", Label: "西班牙语"}}

func (e *editor) openCaptions() {
	e.pause()
	f := &captionForm{dub: e.Captions.Dub}
	f.source.Value = "auto"
	f.target.Value = e.Captions.Target
	if f.target.Value == "" {
		f.target.Value = "original"
	}
	if len(e.Captions.Cues) > 0 {
		f.message = fmt.Sprintf("已保存 %d 条字幕。", len(e.Captions.Cues))
	}
	e.captionForm = f
}

func (e *editor) closeCaptions() {
	if f := e.captionForm; f != nil && f.cancel != nil {
		f.cancel()
	}
	e.captionForm = nil
}

func (e *editor) generateCaptions(recognize bool) {
	f := e.captionForm
	if f == nil || e.busy {
		return
	}
	p, ffmpeg, config := e.project, e.ffmpeg, e.config
	src, target, dub := f.source.Value, f.target.Value, f.dub
	if target == "original" {
		target = ""
	}
	ctx, cancel := context.WithCancel(e.ctx)
	f.cancel = cancel
	message := "正在更新字幕…"
	if recognize {
		message = "正在本机识别时间线语音…"
	} else if target != p.Captions.Target {
		message = "正在更新字幕语言…"
	}
	f.message = message
	e.task(message, func(context.Context) (func(), error) {
		defer cancel()
		track := p.Captions
		var err error
		if recognize {
			track, err = recognizeCaptions(ctx, ffmpeg, p, src)
		}
		if err == nil && target != track.Target {
			track, err = track.translated(ctx, config, target)
		}
		track.Dub = dub
		return func() {
			if e.captionForm != f {
				return
			}
			f.cancel = nil
			if err != nil {
				f.message = err.Error()
				e.status = f.message
				return
			}
			e.recordTimeline(e.timelineState())
			e.Captions = track
			e.dirty = true
			e.status = fmt.Sprintf("已应用 %d 条字幕", len(track.Cues))
			e.closeCaptions()
			e.seek(e.playhead)
		}, nil
	})
}

func (e *editor) captionsDialog() *ui.Element {
	f := e.captionForm
	if f == nil {
		return appDialog("captions", "字幕与配音", false, nil)
	}
	sources := append([]ui.Option{{ID: "auto", Label: "自动识别"}}, subtitleLanguages...)
	targets := append([]ui.Option{{ID: "original", Label: "保留原文"}}, subtitleLanguages...)
	return appDialog("captions", "字幕与配音", true, e.closeCaptions,
		label("caption-src-label", "语音语言"), ui.Select("caption-src", "语音语言", &f.source, sources, func(v string) { f.source.Value = v }).Disabled(e.busy),
		label("caption-target-label", "字幕语言"), ui.Select("caption-target", "字幕语言", &f.target, targets, func(v string) { f.target.Value = v }).Disabled(e.busy),
		ui.Checkbox("caption-voice", "导出时按字幕语言配音，降低原声", f.dub, func(v bool) { f.dub = v }).Disabled(e.busy),
		label("caption-hint", "识别后自动加入时间线。选择翻译语言时，字幕文本会发送给当前 AI 后端。").Wrap(true),
		label("caption-progress", f.message).Wrap(true),
		ui.Row("caption-actions",
			action("caption-generate", "识别并添加字幕", 142, e.busy, func() { e.generateCaptions(true) }),
			action("caption-update", "更新已有字幕", 134, e.busy || len(e.Captions.Cues) == 0, func() { e.generateCaptions(false) }).Variant(ui.Secondary),
		)).Width(460)
}

func (e *editor) activeCaption() string {
	source, at := e.asset, e.sourcePosition
	if !e.source {
		index, offset := e.clipAt(e.playhead)
		if index < 0 {
			return ""
		}
		clip := e.Clips[index]
		source, at = clip.Source, clip.In+offset
	}
	i := e.Captions.from(source, at)
	if i < len(e.Captions.Cues) {
		c := e.Captions.Cues[i]
		if c.Source == source && at >= c.Start && at < c.End {
			return c.display()
		}
	}
	return ""
}

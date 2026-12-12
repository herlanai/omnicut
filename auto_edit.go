package main

import (
	"context"
	"fmt"
	"image"
	"time"
)

// Preserve the timeline and monitor until the whole edit can be committed.
type autoEditRun struct {
	record                   editRecord
	previous                 []clip
	source                   bool
	asset, selection         int
	playhead, sourcePosition time.Duration
	frame                    image.Image
	cancel                   context.CancelFunc
	detail                   string
}

func (e *editor) startAutoEdit(config aiSettings, prompt string) {
	e.pause()
	snapshot, ffmpeg := e.project, e.ffmpeg
	ctx, cancel := context.WithTimeout(e.ctx, 5*time.Minute)
	r := &autoEditRun{record: editRecord{Started: time.Now(), Mode: "自动剪辑", Backend: config.Backend, Prompt: prompt}, previous: e.Clips, source: e.source, asset: e.asset, selection: e.selection, playhead: e.playhead, sourcePosition: e.sourcePosition, frame: e.frame, cancel: cancel}
	e.rightHidden = false
	e.autoEdit, e.busy, e.aiOpen, e.status = r, true, false, "正在准备自动剪辑"
	dispatch := e.env.RunTask
	// Wait for the UI to apply each update before advancing the worker.
	present := func(update func()) error {
		done := make(chan struct{})
		dispatch(func() func() {
			return func() {
				if e.autoEdit == r && ctx.Err() == nil {
					update()
				}
				close(done)
			}
		})
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-done:
			return ctx.Err()
		}
	}
	dispatch(func() func() {
		plan, err := makeEditPlan(ctx, ffmpeg, config, prompt, snapshot, func(message string, c *clip) error {
			return present(func() {
				e.status = message
				if c != nil {
					e.selectMedia(c.Source)
					e.sourcePosition = c.In
					e.updatePreview(false)
					r.detail = fmt.Sprintf("素材范围 %s – %s", timecode(c.In), timecode(c.Out))
				} else {
					r.detail = prompt
				}
			})
		})
		if err == nil {
			err = snapshot.validateTimeline(plan.Clips)
		}
		for i, c := range plan.Clips {
			if err != nil {
				break
			}
			err = present(func() {
				// resolveEdit produced a validated, private plan. Display each prefix in order.
				e.Clips = plan.Clips[: i+1 : i+1]
				e.seek(e.start(i))
				e.status = fmt.Sprintf("写入时间线 %d/%d · %s", i+1, len(plan.Clips), snapshot.Media[c.Source].name())
				r.detail = fmt.Sprintf("保留 %s – %s\n%s", timecode(c.In), timecode(c.Out), plan.Summary)
			})
			if err == nil {
				select {
				case <-ctx.Done():
					err = ctx.Err()
				case <-time.After(650 * time.Millisecond):
				}
			}
		}
		return func() {
			if e.autoEdit != r {
				return
			}
			if ctx.Err() != nil {
				err = ctx.Err()
			}
			if err != nil {
				e.endAutoEdit(r, "执行失败", "自动剪辑中止："+err.Error())
				return
			}
			cancel()
			e.autoEdit, e.busy = nil, false
			e.recordEdit(r.record, "已完成", plan)
			e.finishEdit(r.previous, 0)
			e.status = fmt.Sprintf("自动剪辑完成 · %d 个片段 · %s · 可撤销", len(plan.Clips), timecode(plan.duration()))
			e.togglePlayback()
		}
	})
}

func (e *editor) endAutoEdit(r *autoEditRun, status, message string) {
	if e.autoEdit != r {
		return
	}
	r.cancel()
	e.pause()
	e.Clips, e.asset, e.selection = r.previous, r.asset, r.selection
	e.source, e.playhead, e.sourcePosition, e.frame = r.source, r.playhead, r.sourcePosition, r.frame
	e.recordEdit(r.record, status, editPlan{})
	e.autoEdit, e.busy, e.status = nil, false, message
}

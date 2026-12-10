package main

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func (e *editor) openAI() {
	e.pause()
	if e.aiPrompt == nil {
		e.aiPrompt = ui.NewTextBuffer("剪掉较长的停顿，保留原有片段顺序。")
		if e.config.Backend == "" {
			e.config = defaultSettings()
		}
	}
	e.aiOpen = true
	e.aiPlan, e.aiMessage = editPlan{}, ""
}

func (e *editor) closeAI() {
	e.aiOpen = false
	if e.aiCancel != nil {
		e.aiCancel()
	}
}

func (e *editor) startAI(automatic bool) {
	if e.busy {
		return
	}
	prompt := strings.TrimSpace(e.aiPrompt.String())
	if prompt == "" || utf8.RuneCountInString(prompt) > 800 {
		e.aiMessage = "请输入 800 字以内的剪辑要求。"
		return
	}
	config := e.config
	if err := config.validate(); err != nil {
		e.aiMessage = err.Error()
		return
	}
	if automatic {
		e.startAutoEdit(config, prompt)
		return
	}
	snapshot, ffmpeg := e.project, e.ffmpeg
	e.aiPlan, e.aiMessage = editPlan{}, "正在分析停顿和镜头变化，并生成剪辑方案…"
	ctx, cancel := context.WithTimeout(e.ctx, 5*time.Minute)
	e.aiCancel = cancel
	e.task("正在 AI 粗剪…", func(context.Context) (func(), error) {
		defer cancel()
		plan, err := makeEditPlan(ctx, ffmpeg, config, prompt, snapshot, nil)
		return func() {
			e.aiCancel = nil
			if !e.aiOpen {
				e.status = "已取消 AI 粗剪"
				return
			}
			if err != nil {
				e.aiMessage = err.Error()
				return
			}
			e.aiPlan = plan
			e.aiMessage = fmt.Sprintf("生成 %d 个片段，预计 %s。%s", len(plan.Clips), timecode(plan.duration()), plan.Summary)
		}, nil
	})
}

func (e *editor) applyAI() {
	if len(e.aiPlan.Clips) == 0 {
		return
	}
	previous := e.Clips
	if err := e.project.replaceTimeline(e.aiPlan.Clips); err != nil {
		e.aiMessage = err.Error()
		return
	}
	e.closeAI()
	e.aiPlan = editPlan{}
	e.finishEdit(previous, 0)
	e.status = "已应用 AI 粗剪，可预览或撤销"
}

func (e *editor) aiDialog() *ui.Element {
	if !e.aiOpen {
		return ui.Dialog("ai-dialog", "AI 粗剪", false, nil)
	}
	return ui.Dialog("ai-dialog", "AI 粗剪", true, e.closeAI,
		label("ai-provider", "当前后端 · "+e.config.Backend+"，将发送剪辑要求与时长、停顿及镜头切点。").Wrap(true),
		label("ai-prompt-label", "剪辑要求"),
		ui.Textarea("ai-prompt", "剪辑要求", e.aiPrompt).Height(90).Disabled(e.busy),
		label("ai-report", e.aiMessage).Wrap(true),
		ui.Row("ai-actions",
			action("ai-generate", "生成方案", 100, e.busy, func() { e.startAI(false) }).Variant(ui.Secondary),
			action("ai-auto", "自动剪辑", 100, e.busy, func() { e.startAI(true) }),
			action("ai-apply", "应用到时间线", 128, e.busy || len(e.aiPlan.Clips) == 0, e.applyAI),
		),
	).Width(490)
}

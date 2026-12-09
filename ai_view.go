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
		e.aiModel = ui.NewTextBuffer(defaultAIModel)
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

func (e *editor) generateEdit() {
	prompt, model := strings.TrimSpace(e.aiPrompt.String()), strings.TrimSpace(e.aiModel.String())
	if prompt == "" || model == "" || utf8.RuneCountInString(prompt) > 800 || len(model) > 100 {
		e.aiMessage = "请输入模型名和 800 字以内的剪辑要求。"
		return
	}
	if strings.Contains(strings.ToLower(model), "cloud") {
		e.aiMessage = "请选择本机安装的 Ollama 模型。"
		return
	}
	snapshot, ffmpeg := e.project, e.ffmpeg
	e.aiPlan, e.aiMessage = editPlan{}, "正在分析停顿和镜头变化，并生成剪辑方案…"
	ctx, cancel := context.WithTimeout(e.ctx, 5*time.Minute)
	e.aiCancel = cancel
	e.task("正在 AI 粗剪…", func(context.Context) (func(), error) {
		defer cancel()
		plan, err := makeEditPlan(ctx, ffmpeg, model, prompt, snapshot)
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
	e.checkpoint()
	e.Clips = e.aiPlan.Clips
	e.closeAI()
	e.aiPlan = editPlan{}
	e.seek(0)
	e.status = "已应用 AI 粗剪，可预览或撤销"
}

func (e *editor) aiDialog() *ui.Element {
	if !e.aiOpen {
		return ui.Dialog("ai-dialog", "AI 粗剪", false, nil)
	}
	return ui.Dialog("ai-dialog", "AI 粗剪", true, e.closeAI,
		label("ai-local", "本机 Ollama 根据时长、静音区间和镜头切点生成方案。").Wrap(true),
		label("ai-model-label", "Ollama 模型"),
		ui.Input("ai-model", "Ollama 模型", e.aiModel).Disabled(e.busy),
		label("ai-prompt-label", "剪辑要求"),
		ui.Textarea("ai-prompt", "剪辑要求", e.aiPrompt).Height(90).Disabled(e.busy),
		label("ai-report", e.aiMessage).Wrap(true),
		ui.Row("ai-actions",
			action("ai-generate", "生成方案", 100, e.busy, e.generateEdit).Variant(ui.Secondary),
			action("ai-apply", "应用到时间线", 128, e.busy || len(e.aiPlan.Clips) == 0, e.applyAI),
		),
	).Width(490)
}

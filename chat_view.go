package main

import (
	"fmt"
	"strings"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
)

func (e *editor) chatPanel() *ui.Element {
	c := &e.chat
	if c.input == nil {
		c.input = ui.NewTextBuffer("")
		c.scroll.Y = 1e8
	}
	config := e.config
	if config.Backend == "" {
		config = defaultSettings()
	}
	if c.provider == "" {
		c.provider = config.Backend
	}
	if c.available == nil {
		dirs := agentDirs()
		for _, opt := range backendOptions {
			config.Backend = opt.ID
			if cmd := config.command(); cmd != "" {
				if _, err := agentBinary(cmd, dirs); err != nil {
					opt.Label += " · 未找到"
				}
			}
			c.available = append(c.available, opt)
		}
	}
	header := ui.Row("chat-header", e.inspectorTabs(),
		libraryIcon("chat-undo", "撤销上一步", "undo-2", e.busy || len(e.undo) == 0, func() { e.history(&e.undo, &e.redo) }),
		libraryIcon("chat-settings", "助手设置", "settings-2", e.busy, e.openSettings)).Height(28).Gap(4)
	var rows []*ui.Element
	user := func(id, text string) {
		rows = append(rows, backgroundOf(ui.Column(id, ui.Text(id+"-text", text).FontSize(13).Wrap(true)).Padding(9), inset, 7))
	}
	for i, r := range e.EditRecords {
		if r.Mode != chatMode {
			continue
		}
		id := fmt.Sprintf("turn-%d", i)
		user(id+"-prompt", r.Prompt)
		caption := r.Backend
		if r.Model != "" {
			caption += " · " + shortName(r.Model, 16)
		}
		if r.Effort != "" {
			caption += " · " + effortLabel(r.Effort)
		}
		rows = append(rows, label(id+"-status", caption+"  ·  "+r.Status).Wrap(true), ui.Text(id+"-reply", r.Summary).FontSize(13).Wrap(true))
	}
	if len(rows) == 0 && c.pending == "" {
		rows = append(rows, title("chat-welcome", "想怎么剪这段视频？"), label("chat-help", "剪辑会直接应用到时间线，可一键撤销。").Wrap(true))
		rows = append(rows, label("chat-privacy", "所选助手会收到对话和剪辑数据，可能使用云端模型。").Wrap(true))
	}
	if c.pending != "" {
		user("chat-current", c.pending)
		rows = append(rows, label("chat-progress", e.status).Wrap(true))
	}
	if c.notice != "" {
		rows = append(rows, ui.Text("chat-notice", c.notice).Wrap(true).FontSize(12))
	}
	if strings.Contains(c.input.String(), "@字幕") {
		rows = append(rows, label("transcript-disclosure", "本次将发送选区内的字幕文本。未设区间时发送主轨全部台词。").Wrap(true))
	}
	thread := ui.ScrollArea("chat-thread", &c.scroll, rows...).Gap(9).Height(1).Grow(1).FollowTail(true).OverlayScrollbars(true)
	return panelBox("inspector", header, thread, e.chatComposer(), e.modelPopup()).Gap(8)
}

func (e *editor) chatComposer() *ui.Element {
	c := &e.chat
	input := ui.Textarea("chat-input", "剪辑要求", c.input).Placeholder("输入剪辑要求，@字幕 附上台词…").Disabled(e.busy).Height(54).
		FocusRing(false).WithSurfacePainter(func(_ *ui.Painter, s ui.SurfaceAppearance) bool { return s.Part == ui.SurfaceBody }, false)

	var items []ui.MenuItem
	name := c.provider
	for _, opt := range c.available {
		selected := opt.ID == c.provider
		if selected {
			name = strings.Split(opt.Label, " · ")[0]
		}
		items = append(items, ui.MenuItem{ID: opt.ID, Label: opt.Label, Checked: &selected, Action: func() { c.provider = opt.ID; c.notice = "" }})
	}
	if c.provider == "claude" {
		name = "Claude"
	}
	trigger := ui.Button("chat-agent/trigger", name+" ▾", nil).Variant(ui.Ghost).Label("选择助手 · " + name).Height(32).FontSize(12).Disabled(e.busy)
	agent := ui.DropdownMenuAnchor("chat-agent", trigger, &c.menu, items).Width(84).Height(32)
	v := e.config.choice(c.provider)
	modelName := v.Model
	if modelName == "" {
		modelName = "默认模型"
	}
	limit := 15
	if e.viewportWidth > 0 && e.viewportWidth < 1100 || e.inspectorWidth < 300 {
		limit = 10
	}
	display := shortName(modelName, limit)
	if v.Effort != "" {
		display += " · " + effortLabel(v.Effort)
	}
	model := ui.Button("chat-model", display+" ▾", e.openModels).Label("模型与推理强度 · " + modelName).Variant(ui.Ghost).FontSize(12).Height(32).Grow(1).Disabled(e.busy)
	send := ui.IconButton("chat-send", "发送", lucide.Must("arrow-up"), e.sendChat).Disabled(e.busy || strings.TrimSpace(c.input.String()) == "" || c.input.Composition() != "")
	if cancel := c.cancel; cancel != nil {
		send = ui.IconButton("chat-stop", "停止", lucide.Must("square"), cancel)
	}
	send.Width(32).Height(32).CornerRadius(16)
	actions := ui.Row("chat-actions", agent, model, send).Gap(0).Height(32)
	return ui.Column("chat-composer", input, actions).Padding(8).Gap(2).Height(104).PaintSurface(func(p *ui.Painter, r ui.Rect) {
		line := border
		if e.librarySurface != nil && e.librarySurface.Focused() == "chat-input" {
			line = accent
		}
		p.Fill(r, rgb(0xfffefa), 16)
		p.Stroke(r, line, 16, 1)
	})
}

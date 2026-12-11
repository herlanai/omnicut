package main

import (
	"strings"
	"unicode"
	"unicode/utf8"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func (e *editor) editTitle() {
	if e.busy {
		return
	}
	e.pause()
	name := e.name()
	e.titleDraft = ui.NewTextBuffer(name)
	e.titleDraft.Select(0, utf8.RuneCountInString(name))
}

func titleError(name string) string {
	switch {
	case name == "":
		return "请输入工程名称"
	case strings.ContainsAny(name, "/:") || strings.IndexFunc(name, unicode.IsControl) >= 0:
		return "名称中不能包含斜杠、冒号或控制字符"
	case len(name)+len(projectExtension)+1 > 255:
		return "名称过长，请缩短后重试"
	}
	return ""
}

func (e *editor) titleDialog() *ui.Element {
	const id = "rename-project"
	draft := e.titleDraft
	if draft == nil {
		return appDialog(id, "修改工程名称", false, nil)
	}
	cancel := func() { e.titleDraft = nil }
	confirm := func() {
		name := strings.TrimSpace(draft.String())
		if draft.Composition() != "" || titleError(name) != "" {
			return
		}
		if name != e.name() {
			e.Title = name
			e.dirty = true
		}
		cancel()
	}
	problem := titleError(strings.TrimSpace(draft.String()))
	hint := problem
	if hint == "" {
		hint = "首次保存时，文件名默认使用工程名称。"
		if e.path != "" {
			hint = "仅修改工程标题，原文件名和位置保持不变。"
		}
	}
	return appDialog(id, "修改工程名称", true, cancel,
		ui.Input("project-title", "工程名称", draft).Placeholder("输入工程名称").OnSubmit(confirm),
		label("project-title-hint", hint).Wrap(true),
		ui.Row("project-title-actions", spacer("project-title-space"),
			action("project-title-cancel", "取消", 72, false, cancel).Variant(ui.Secondary),
			action("project-title-confirm", "确定", 72, problem != "", confirm)),
	).Width(380).AutoFocus("project-title")
}

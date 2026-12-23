package main

import (
	"context"

	"github.com/herlanai/omnigo"
	ui "github.com/herlanai/omnigo/omniui/baseui"
)

type statusMenuState struct{ locked, canRecord, canStop, canSave bool }

func (e *editor) statusMenuState() statusMenuState {
	return statusMenuState{
		locked:  e.generator != nil || e.textDraft != nil || e.busy || e.titleDraft != nil || e.form != nil || e.recordDialogOpen || e.exportOpen || e.aiOpen || e.captionForm != nil,
		canSave: e.dirty, canRecord: e.ffmpeg != "", canStop: e.recording != nil && !e.recording.stopping,
	}
}

func (s statusMenuState) items() []omnigo.MenuItem {
	return []omnigo.MenuItem{
		{ID: "new-project", Label: "新建工程", Disabled: s.locked},
		{ID: "open-project", Label: "打开工程…", Disabled: s.locked},
		{ID: "save-project", Label: "保存工程", Disabled: s.locked || !s.canSave},
		{Separator: true},
		{ID: "new-recording", Label: "新建录屏…", Disabled: s.locked || !s.canRecord},
		{ID: "stop-recording", Label: "停止录屏并导入", Disabled: !s.canStop},
	}
}

func (e *editor) startStatusMenu() chan statusMenuState {
	changes := make(chan statusMenuState, 1)
	initial := e.statusMenuState()
	options := func(s statusMenuState) omnigo.TrayOptions {
		return omnigo.TrayOptions{ID: "omnicut-status", Title: appName, ToolTip: "omnicut 工程与录屏", Menu: s.items(), OnEvent: func(event omnigo.TrayEvent) {
			if event.Kind != "menu" {
				return
			}
			// Activating first also restores a minimized editor before showing its dialog.
			e.env.RunTask(func() func() {
				ch, err := e.app.Activate(e.ctx)
				if err == nil {
					select {
					case err = <-ch:
					case <-e.ctx.Done():
						return nil
					}
				}
				return func() {
					if err != nil {
						e.status = err.Error()
						return
					}
					e.handleMenu(event.ItemID)
				}
			})
		}}
	}
	e.env.RunTask(func() func() {
		if err := e.app.WhenReady(e.ctx); err != nil {
			return nil
		}
		tray, err := e.app.NewTray(e.ctx, options(initial))
		if err != nil {
			return func() { e.status = "状态栏菜单不可用：" + err.Error() }
		}
		defer tray.Close(context.Background())
		for {
			select {
			case <-e.ctx.Done():
				return nil
			case state := <-changes:
				if err := tray.Update(e.ctx, options(state)); err != nil {
					return func() { e.status = "状态栏菜单更新失败：" + err.Error() }
				}
			}
		}
	})
	return changes
}

func (e *editor) handleMenu(id string) {
	if id == "stop-recording" {
		e.stopRecording()
		return
	}
	if e.statusMenuState().locked {
		return
	}
	switch id {
	case "new-project":
		e.newProject()
	case "save-project":
		if e.dirty {
			e.save()
		}
	case "open-project":
		e.open()
	case "new-recording":
		if e.ffmpeg != "" {
			e.openRecording()
		}
	}
}

func (e *editor) replaceProject(p project, path string) {
	e.filmstrip.reset()
	e.project, e.path, e.dirty = p, path, false
	e.asset, e.selection, e.undo, e.redo = -1, -1, nil, nil
	e.aiPlan = editPlan{}
	e.chat = chatState{}
	e.zoom, e.windowStart = 0, 0
	e.mediaKind, e.mediaQuery = "", nil
	e.transcriptQuery = nil
	e.transcriptPage = 0
	e.toolsScroll = ui.ScrollState{}
	e.markScroll = ui.ScrollState{}
	e.rangeOnly = false
	e.projectScroll = ui.ScrollState{}
	e.libraryScroll = ui.ScrollState{}
	e.layerScroll = ui.ScrollState{}
	e.selectedLevel = 0
	e.seek(0)
}

func (e *editor) newProject() {
	reset := func() { e.replaceProject(newProject(), ""); e.status = "已新建工程" }
	if !e.dirty {
		reset()
		return
	}
	e.task("正在新建工程…", func(ctx context.Context) (func(), error) {
		result, err := e.app.MessageDialog(ctx, omnigo.MessageDialogOptions{
			Title: "当前工程有未保存的修改", Message: "新建工程将丢弃当前修改。", Buttons: []string{"取消", "丢弃并新建"}, DestructiveButtons: []int{1},
		})
		if err != nil || result.Response != 1 {
			return nil, err
		}
		return reset, nil
	})
}

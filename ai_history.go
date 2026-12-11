package main

import (
	"fmt"
	"slices"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

const maxEditRecords = 50

type editRecord struct {
	Model, Effort                 string `json:",omitempty"`
	Started                       time.Time
	Mode, Backend, Prompt, Status string
	Summary                       string `json:",omitempty"`
	Clips                         []clip `json:",omitempty"`
}

func (e *editor) recordEdit(record editRecord, status string, plan editPlan) {
	record.Status, record.Summary, record.Clips = status, plan.Summary, slices.Clone(plan.Clips)
	start := max(0, len(e.EditRecords)-maxEditRecords+1)
	e.EditRecords = append(slices.Clone(e.EditRecords[start:]), record)
	e.dirty = true
}

func (e *editor) showEditHistory() {
	e.pause()
	e.historyPage = 0
	e.historyScroll = ui.ScrollState{}
	e.historyOpen = true
}

func (e *editor) editHistoryDialog() *ui.Element {
	closeDialog := func() { e.historyOpen = false }
	if !e.historyOpen || len(e.EditRecords) == 0 {
		return appDialog("edit-history", "AI 剪辑记录", e.historyOpen, closeDialog, label("history-empty", "当前工程还没有 AI 剪辑记录。"))
	}
	n := len(e.EditRecords)
	page := min(e.historyPage, n-1)
	r := e.EditRecords[n-1-page]
	change := func(delta int) { e.historyPage = page + delta; e.historyScroll = ui.ScrollState{} }
	rows := []*ui.Element{
		label("history-date", r.Started.Local().Format("2006-01-02 15:04:05")+" · "+r.Backend),
		ui.Text("history-request", r.Prompt).Wrap(true),
	}
	if r.Summary != "" {
		rows = append(rows, ui.Text("history-summary", r.Summary).Wrap(true))
	}
	if len(r.Clips) > 0 {
		rows = append(rows, label("history-total", fmt.Sprintf("%d 个片段 · 总时长 %s", len(r.Clips), timecode((project{Clips: r.Clips}).duration()))))
	}
	for i, c := range r.Clips {
		if c.Source < 0 || c.Source >= len(e.Media) {
			continue
		}
		rows = append(rows, ui.Text(fmt.Sprintf("history-cut-%d", i), fmt.Sprintf("%d. %s　%s – %s", i+1, e.Media[c.Source].name(), timecode(c.In), timecode(c.Out))).Wrap(true))
	}
	return appDialog("edit-history", "AI 剪辑记录", true, closeDialog,
		title("history-result", r.Mode+" · "+r.Status),
		ui.ScrollArea("history-scroll", &e.historyScroll, rows...).Height(240).Gap(8),
		ui.Row("history-pages", action("history-newer", "较新", 68, page == 0, func() { change(-1) }).Variant(ui.Secondary),
			label("history-page", fmt.Sprintf("%d / %d", page+1, n)).Grow(1), action("history-older", "较早", 68, page+1 >= n, func() { change(1) }).Variant(ui.Secondary)),
	).Width(490)
}

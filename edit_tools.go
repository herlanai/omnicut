package main

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

type timelineNotes struct {
	Marks   []time.Duration `json:",omitempty"`
	In, Out time.Duration   `json:",omitempty"`
}

func (n timelineNotes) valid(total time.Duration) bool {
	return n.In >= 0 && n.Out > n.In && n.Out <= total
}

func (e *editor) setNotes(n timelineNotes) {
	e.recordTimeline(e.timelineState())
	e.Notes = n
}

func (e *editor) toggleMark(at time.Duration) {
	n := e.Notes
	i, found := slices.BinarySearch(n.Marks, at)
	n.Marks = slices.Clone(n.Marks)
	if found {
		n.Marks = slices.Delete(n.Marks, i, i+1)
	} else {
		n.Marks = slices.Insert(n.Marks, i, at)
	}
	e.setNotes(n)
}

func (e *editor) setBoundary(start bool) {
	n := e.Notes
	if start {
		n.In = e.playhead
		if n.Out <= n.In || n.Out > e.duration() {
			n.Out = e.duration()
		}
	} else {
		n.Out = e.playhead
		if n.In >= n.Out {
			n.In = 0
		}
	}
	e.setNotes(n)
}

func (e *editor) rangeRow() *ui.Element {
	return ui.Row("range-buttons",
		action("set-in", "设入点", 0, e.busy || e.playhead >= e.duration(), func() { e.setBoundary(true) }).Variant(ui.Secondary).Grow(1),
		action("set-out", "设出点", 0, e.busy || e.playhead <= 0, func() { e.setBoundary(false) }).Variant(ui.Secondary).Grow(1),
		libraryIcon("clear-range", "清除区间", "x", e.busy || e.Notes.Out == 0, func() { n := e.Notes; n.In, n.Out = 0, 0; e.setNotes(n) })).Gap(4).Height(32)
}

func (e *editor) toolsPanel() *ui.Element {
	if e.transcriptQuery == nil {
		e.transcriptQuery = ui.NewTextBuffer("")
	}
	total := e.duration()
	n := e.Notes
	selected := "全片  ·  " + timecode(total)
	if n.valid(total) {
		selected = timecode(n.In) + "  —  " + timecode(n.Out)
	}
	_, marked := slices.BinarySearch(n.Marks, e.playhead)
	markLabel := "添加标记"
	if marked {
		markLabel = "移除标记"
	}
	rows := []*ui.Element{
		action("open-generator", "生成配乐、旁白或视频", 0, e.busy || e.ffmpeg == "", e.openGenerator),
		action("scene-split", "按镜头切分主轨", 0, e.busy || len(e.Clips) == 0 || e.ffmpeg == "", e.splitScenes).Variant(ui.Secondary),
		ui.Separator("range-sep", false),
		title("range-title", "导出区间"), label("range-value", selected), e.rangeRow(),
		action("mark", markLabel, 0, e.busy || total == 0, func() { e.toggleMark(e.playhead) }).Variant(ui.Secondary),
	}
	var markRows []*ui.Element
	for i, at := range n.Marks {
		id := fmt.Sprintf("mark-%d", i)
		markRows = append(markRows, ui.Row(id, action(id+"-jump", timecode(at), 0, e.busy || at > total, func() { e.seek(at) }).Variant(ui.Ghost).Grow(1), libraryIcon(id+"-remove", "移除标记", "x", e.busy, func() { e.toggleMark(at) })).Height(32))
	}
	if len(markRows) > 0 {
		rows = append(rows, ui.ScrollArea("mark-list", &e.markScroll, markRows...).Gap(0).Height(float64(min(3, len(markRows))*32)))
	}
	rows = append(rows, ui.Separator("transcript-sep", false), title("transcript-heading", "台词剪辑"), ui.Input("transcript-query", "搜索台词", e.transcriptQuery).Placeholder("搜索原文或译文"))
	lines := e.timelineCaptions()
	if len(lines) == 0 {
		rows = append(rows, action("transcribe-now", "识别时间线语音", 0, e.busy || len(e.Clips) == 0, e.openCaptions).Variant(ui.Secondary))
	}
	q := strings.ToLower(strings.TrimSpace(e.transcriptQuery.String()))
	if q != e.transcriptFilter {
		e.transcriptFilter = q
		e.transcriptPage = 0
	}
	var matches []int
	for i, line := range lines {
		cue := e.Captions.Cues[line.index]
		if !strings.Contains(strings.ToLower(cue.Text+" "+cue.Translation), q) {
			continue
		}
		matches = append(matches, i)
	}
	const pageSize = 24
	lastPage := max(0, len(matches)-1) / pageSize
	e.transcriptPage = min(e.transcriptPage, lastPage)
	if lastPage > 0 {
		rows = append(rows, ui.Row("cue-pages",
			libraryIcon("prev-cues", "上一页", "chevron-left", e.transcriptPage == 0, func() { e.transcriptPage-- }),
			label("cue-page", fmt.Sprintf("%d 条 · %d / %d", len(matches), e.transcriptPage+1, lastPage+1)).Grow(1),
			libraryIcon("next-cues", "下一页", "chevron-right", e.transcriptPage == lastPage, func() { e.transcriptPage++ })).Height(28))
	}
	first := e.transcriptPage * pageSize
	for _, i := range matches[first:min(first+pageSize, len(matches))] {
		line := lines[i]
		cue := e.Captions.Cues[line.index]
		id := fmt.Sprintf("transcript-%d", i)
		rows = append(rows, ui.Row(id,
			action(id+"-jump", timecode(line.start), 86, e.busy, func() { e.seek(line.start) }).Variant(ui.Ghost).FontSize(11),
			spacer(id+"-gap"),
			libraryIcon(id+"-range", "选为导出区间", "scan", e.busy, func() { e.seek(line.start); n := e.Notes; n.In, n.Out = line.start, line.end; e.setNotes(n) }),
			libraryIcon(id+"-edit", "编辑字幕", "pencil", e.busy, func() { e.editCue(line.start) }),
			libraryIcon(id+"-cut", "剪掉这句主轨画面和声音", "scissors", e.busy, func() { e.cutSentence(line) })).Height(32).Gap(2),
			ui.Text(id+"-text", cue.display()).FontSize(12).Wrap(true))
	}
	if len(lines) > 0 && len(matches) == 0 {
		rows = append(rows, label("no-lines", "没有匹配的台词"))
	}
	return panelBox("inspector", ui.Row("tool-header", e.inspectorTabs(), libraryIcon("tools-undo", "撤销", "undo-2", e.busy || len(e.undo) == 0, func() { e.history(&e.undo, &e.redo) })).Height(28), ui.ScrollArea("tools-scroll", &e.toolsScroll, rows...).Gap(7).Grow(1).Height(1))
}

// Remove only the chosen occurrence, even when its source is used repeatedly.
func (e *editor) cutSentence(line timedCaption) {
	if e.busy || line.end <= line.start {
		return
	}
	var clips []clip
	var at time.Duration
	for _, c := range e.Clips {
		end := at + c.length()
		if end <= line.start || at >= line.end {
			clips = append(clips, c)
		} else {
			if at < line.start {
				left := c
				left.Out = c.In + (line.start - at)
				clips = append(clips, left)
			}
			if end > line.end {
				right := c
				right.In = c.In + (line.end - at)
				clips = append(clips, right)
			}
		}
		at = end
	}
	previous := e.Clips
	e.Clips = clips
	e.finishEdit(previous, line.start)
	e.status = "已剪掉主轨台词及画面 · 其他图层保留原位置 · 可撤销"
}

func (e *editor) splitScenes() {
	p, ff := e.project, e.ffmpeg
	e.task("正在本地分析镜头切换…", func(ctx context.Context) (func(), error) {
		var clips []clip
		for i, c := range p.Clips {
			m := p.Media[c.Source]
			if m.Still || m.AudioOnly {
				clips = append(clips, c)
				continue
			}
			info, err := analyzeSignals(ctx, ff, m, c, i+1, true)
			if err != nil {
				return nil, err
			}
			start := c.In
			for _, ms := range info.SceneCutsMS {
				cut := start + time.Duration(ms)*time.Millisecond
				if cut-c.In < minimumCut || c.Out-cut < minimumCut {
					continue
				}
				part := c
				part.Out = cut
				clips = append(clips, part)
				c.In = cut
			}
			clips = append(clips, c)
		}
		return func() {
			count := len(clips) - len(p.Clips)
			if count == 0 {
				e.status = "未发现新的镜头切换"
				return
			}
			e.Clips = clips
			e.finishEdit(p.Clips, e.playhead)
			e.status = fmt.Sprintf("已添加 %d 个镜头切点 · 可撤销", count)
		}, nil
	})
}

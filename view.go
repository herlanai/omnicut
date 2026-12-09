package main

import (
	"fmt"
	"image/color"
	"path/filepath"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

var (
	background = rgb(0x101114)
	panel      = rgb(0x191b20)
	inset      = rgb(0x111317)
	border     = rgb(0x2a2d34)
	ink        = rgb(0xececf0)
	muted      = rgb(0xa0a4af)
	accent     = rgb(0xf6bd69)
)

func rgb(hex uint32) color.NRGBA {
	return color.NRGBA{R: uint8(hex >> 16), G: uint8(hex >> 8), B: uint8(hex), A: 255}
}

func editorTheme() ui.Theme {
	t := ui.NewTheme(true)
	t.Background, t.Surface, t.Muted = background, panel, rgb(0x22252b)
	t.Text, t.MutedText, t.Border = ink, muted, border
	t.Hover, t.Selection = rgb(0x32353d), rgb(0x493723)
	t.Accent, t.AccentText, t.Focus = accent, rgb(0x211507), accent
	t.Style = ui.StyleNova
	t.Height, t.Radius, t.FontSize = 32, 7, 13
	return t
}

func backgroundOf(e *ui.Element, fill color.NRGBA, radius float64) *ui.Element {
	return e.PaintSurface(func(p *ui.Painter, r ui.Rect) { p.Fill(r, fill, radius) })
}

func panelBox(id string, children ...*ui.Element) *ui.Element {
	return ui.Column(id, children...).Padding(14).Gap(10).PaintSurface(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, panel, 10)
		p.Stroke(r, border, 10, 1)
	})
}

func label(id, text string) *ui.Element {
	return ui.Text(id, text).Muted(true).FontSize(11)
}

func title(id, text string) *ui.Element {
	return ui.Text(id, text).FontWeight(600).FontSize(14)
}

func spacer(id string) *ui.Element { return ui.Row(id).Grow(1) }

func action(id, label string, width float64, disabled bool, callback func()) *ui.Element {
	return ui.Button(id, label, callback).Height(32).Width(width).CornerRadius(6).Disabled(disabled)
}

func timecode(value time.Duration) string {
	ms := value.Milliseconds()
	return fmt.Sprintf("%02d:%02d.%03d", ms/60000, ms/1000%60, ms%1000)
}

func shortName(name string, maxRunes int) string {
	runes := []rune(name)
	if len(runes) > maxRunes {
		return string(runes[:maxRunes-1]) + "…"
	}
	return name
}

const (
	workspacePadding    = 9
	workspaceGap        = 8
	headerHeight        = 38
	headerControlHeight = 32
	timelineHeight      = 196
	statusHeight        = 17
)

func (e *editor) view() *ui.Element {
	height := e.viewportHeight
	if height == 0 {
		height = initialHeight
	}
	workbenchHeight := height - 2*workspacePadding - 3*workspaceGap - headerHeight - timelineHeight - statusHeight
	name := e.name()
	if e.dirty {
		name += " •"
	}
	header := ui.Row("header",
		ui.Row("traffic-space").Width(78),
		ui.Canvas("brand-mark", "", paintMark).Width(22).Height(headerControlHeight),
		ui.Text("wordmark", appName).FontSize(16).FontWeight(700).Height(headerControlHeight),
		ui.Row("title-drag",
			label("project-name", shortName(name, 40)).Height(headerControlHeight).Grow(1),
		).Grow(1).Height(headerControlHeight),
		action("open-project", "打开工程", 88, e.busy, e.open).Variant(ui.Secondary),
		action("save-project", "保存", 64, e.busy || !e.dirty, e.save).Variant(ui.Secondary),
		action("export", "导出 MP4", 102, e.busy || len(e.Clips) == 0 || e.ffmpeg == "", func() { e.exportOpen = true }),
	).Height(headerControlHeight).Gap(9)
	titleBar := ui.Column("title-bar",
		ui.Row("title-bar-inset").Height((headerHeight-headerControlHeight)/2),
		header,
	).Height(headerHeight).Gap(0)
	workbench := ui.Row("workbench",
		e.library().Height(workbenchHeight),
		e.preview().Height(workbenchHeight),
		e.inspector().Height(workbenchHeight),
	).Gap(workspaceGap).Height(workbenchHeight)
	status := ui.Row("status-bar",
		label("status", shortName(e.status, 105)).Grow(1),
		label("status-format", "MP4 · 最高 1080p").Width(143),
	).Height(statusHeight)
	root := ui.Column("workspace", titleBar, workbench, e.timeline(), status, e.exportDialog(), e.aiDialog()).Padding(workspacePadding).Gap(workspaceGap)
	return backgroundOf(root, background, 0)
}

func paintMark(p *ui.Painter, r ui.Rect) {
	x, y := r.X+2, r.Y+(r.H-18)/2
	p.Stroke(ui.Rect{X: x, Y: y, W: 18, H: 18}, accent, 5, 1.5)
	p.Line(x+6, y+6, x+12, y+9, 1.5, accent)
	p.Line(x+12, y+9, x+6, y+12, 1.5, accent)
}

func (e *editor) library() *ui.Element {
	header := ui.Row("library-header", title("media-title", "媒体库").Grow(1),
		label("media-count", fmt.Sprintf("%d 项", len(e.Media))).Width(38)).Height(22)
	items := make([]*ui.Element, 0, len(e.Media))
	for i, m := range e.Media {
		id := fmt.Sprintf("media-%d", i)
		kind := timecode(m.Duration)
		if m.Still {
			kind = "图片"
		}
		name := shortName(m.name(), 16)
		card := ui.Button(id, name+"   "+kind, func() { e.selectMedia(i) }).
			Label(m.name()).Height(38).FontSize(11).CornerRadius(6).Disabled(e.busy)
		if i != e.asset {
			card.Variant(ui.Secondary)
		}
		items = append(items, card)
	}
	if len(items) == 0 {
		items = append(items, label("library-empty", "导入视频或图片以开始剪辑").Wrap(true),
			label("library-formats", "MP4 / MOV / PNG / JPG").Wrap(true))
		if e.ffmpeg == "" {
			items = append(items, label("ffmpeg-missing", "视频导入与导出需要 FFmpeg").Wrap(true))
		}
	}
	body := ui.ScrollArea("library-scroll", &e.libraryScroll, items...).Gap(5).Height(1).Grow(1)
	return panelBox("library", header,
		action("import", "+  导入素材", 0, e.busy, e.importMedia).Variant(ui.Secondary),
		body, action("add-clip", "+  添加到时间线", 0, e.busy || e.asset < 0, e.add),
	).Width(202)
}

func (e *editor) preview() *ui.Element {
	mode := "时间线"
	if e.source {
		mode = "素材"
	}
	display := ui.Canvas("monitor", "预览画面", func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, inset, 7)
		if e.frame != nil {
			b := e.frame.Bounds()
			scale := min((r.W-20)/float64(b.Dx()), (r.H-16)/float64(b.Dy()))
			if scale > 0 {
				w, h := float64(b.Dx())*scale, float64(b.Dy())*scale
				p.Image(ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-h)/2, W: w, H: h}, e.frame, 2)
			}
			return
		}
		w := min(r.W-42, (r.H-32)*16/9)
		if w <= 0 {
			return
		}
		h := w * 9 / 16
		x, y := r.X+(r.W-w)/2, r.Y+(r.H-h)/2
		p.Stroke(ui.Rect{X: x, Y: y, W: w, H: h}, border, 3, 1)
		cx, cy := x+w/2, y+h/2
		p.Stroke(ui.Rect{X: cx - 19, Y: cy - 13, W: 38, H: 26}, muted, 4, 1)
		p.Line(cx-5, cy-5, cx+5, cy, 1.3, accent)
		p.Line(cx+5, cy, cx-5, cy+5, 1.3, accent)
		p.Line(cx-5, cy+5, cx-5, cy-5, 1.3, accent)
	}).Grow(1)
	play := "▶  播放"
	if e.playing {
		play = "Ⅱ  暂停"
	}
	position := timecode(e.playhead) + "  /  " + timecode(e.duration())
	return panelBox("preview",
		ui.Row("preview-header", title("preview-title", "预览").Grow(1), label("preview-mode", mode).Width(48)).Height(22),
		display,
		ui.Row("transport", label("preview-clock", position).Width(140), spacer("transport-left"),
			action("restart", "|◀", 42, e.busy || len(e.Clips) == 0, func() { e.seek(0) }).Label("回到开头").Variant(ui.Secondary),
			action("play", play, 85, e.busy || len(e.Clips) == 0, e.togglePlayback),
			spacer("transport-right"), label("preview-ratio", "16 : 9").Width(42)).Height(32),
	).Grow(1)
}

func (e *editor) inspector() *ui.Element {
	rows := []*ui.Element{title("inspector-title", "属性").Height(22), ui.Separator("inspector-line", false)}
	switch {
	case e.selection >= 0:
		c := e.Clips[e.selection]
		m := e.Media[c.Source]
		rows = append(rows, details("file", "片段", m.name()), details("position", "时间线位置", timecode(e.start(e.selection))),
			details("length", "片段时长", timecode(c.length())), details("source-range", "源素材范围", timecode(c.In)+" – "+timecode(c.Out)))
	case e.asset >= 0:
		m := e.Media[e.asset]
		rows = append(rows, details("file", "素材", m.name()), details("resolution", "分辨率", fmt.Sprintf("%d × %d", m.Width, m.Height)),
			details("length", "时长", timecode(m.Duration)), details("format", "文件类型", filepath.Ext(m.Path)))
	default:
		rows = append(rows, label("inspector-empty", "选中素材或片段后查看属性").Wrap(true))
	}
	return panelBox("inspector", rows...).Width(174)
}

func details(id, name, value string) *ui.Element {
	return ui.Column(id, label(id+"-label", name), ui.Text(id+"-value", shortName(value, 48)).Wrap(true).FontSize(12)).Gap(4)
}

func (e *editor) timeline() *ui.Element {
	total := e.duration()
	_, offset := e.clipAt(e.playhead)
	cannotSplit := e.selection < 0 || offset < 40*time.Millisecond
	if !cannotSplit {
		cannotSplit = e.Clips[e.selection].length()-offset < 40*time.Millisecond
	}
	toolbar := ui.Row("timeline-toolbar", title("timeline-title", "时间线").Width(63),
		action("ai-edit", "AI 粗剪", 74, e.busy || e.ffmpeg == "" || len(e.Media) == 0, e.openAI).Variant(ui.Outline),
		action("undo", "撤销", 53, e.busy || len(e.undo) == 0, func() { e.history(&e.undo, &e.redo) }).Variant(ui.Secondary),
		action("redo", "重做", 53, e.busy || len(e.redo) == 0, func() { e.history(&e.redo, &e.undo) }).Variant(ui.Secondary),
		action("split", "分割", 54, e.busy || cannotSplit || e.source, e.split).Variant(ui.Secondary),
		action("remove", "删除", 54, e.busy || e.selection < 0, e.remove).Variant(ui.Secondary),
		action("previous-clip", "|◀", 39, e.busy || e.selection <= 0, func() { e.seek(e.start(e.selection - 1)) }).Label("选择上一片段").Variant(ui.Secondary),
		action("next-clip", "▶|", 39, e.busy || len(e.Clips) == 0 || e.selection == len(e.Clips)-1, func() { e.seek(e.start(e.selection + 1)) }).Label("选择下一片段").Variant(ui.Secondary),
		action("move-left", "←", 38, e.busy || e.selection <= 0, func() { e.move(-1) }).Label("片段前移").Variant(ui.Secondary),
		action("move-right", "→", 38, e.busy || e.selection < 0 || e.selection == len(e.Clips)-1, func() { e.move(1) }).Label("片段后移").Variant(ui.Secondary),
		spacer("timeline-space"), label("clip-count", fmt.Sprintf("%d 个片段     %s", len(e.Clips), timecode(total))).Width(148),
	).Height(32).Gap(5)
	length := total
	if length == 0 {
		length = 10 * time.Second
	}
	ticks := ui.Canvas("ruler", "时间刻度", func(p *ui.Painter, r ui.Rect) {
		for i := 0; i <= 10; i++ {
			x := r.X + 10 + (r.W-20)*float64(i)/10
			p.Line(x, r.Y+20, x, r.Y+26, 1, border)
			if i%2 == 0 && i < 10 {
				at := time.Duration(float64(length) * float64(i) / 10)
				p.Text(x+3, r.Y+14, timecode(at), muted)
			}
		}
	}).Height(28)
	track := ui.Canvas("track-clips", "主轨道片段", func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, inset, 6)
		if total == 0 {
			p.Text(r.X+14, r.Y+32, "从媒体库选择素材并添加到时间线", muted)
			return
		}
		width := max(0, r.W-20)
		x := r.X + 10
		for i, c := range e.Clips {
			w := width * float64(c.length()) / float64(total)
			box := ui.Rect{X: x, Y: r.Y + 7, W: max(0, w-2), H: r.H - 14}
			if box.W > 0 {
				m := e.Media[c.Source]
				fill, stroke := rgb(0x2b3039), rgb(0x434955)
				if i == e.selection {
					fill, stroke = rgb(0x493723), accent
				}
				p.Fill(box, fill, 5)
				p.Stroke(box, stroke, 5, 1)
				textX := box.X + 9
				if m.Poster != nil && box.W > 104 {
					p.Image(ui.Rect{X: box.X + 4, Y: box.Y + 4, W: 52, H: box.H - 8}, m.Poster, 3)
					textX += 53
				}
				if room := int((box.X + box.W - textX - 4) / 13); room > 2 {
					p.Text(textX, box.Y+box.H/2+4, shortName(m.name(), room), ink)
				}
			}
			x += w
		}
		if !e.source {
			x = r.X + 10 + width*float64(e.playhead)/float64(total)
			p.Line(x, r.Y+2, x, r.Y+r.H-2, 1.4, accent)
		}
	}).Height(58).Grow(1)

	return panelBox("timeline", toolbar,
		ui.Row("ruler-row", label("ruler-label", "播放位置").Width(65),
			ui.Column("ruler-controls", ticks,
				ui.Slider("playhead", "播放位置", e.playhead.Seconds(), 0, max(0.04, total.Seconds()), .01,
					func(v float64) { e.seek(time.Duration(v * float64(time.Second))) }).Disabled(e.busy || total == 0).Height(24),
			).Gap(0).Grow(1)).Height(53),
		ui.Row("track-row", title("track-name", "主轨道").Width(65), track.Grow(1)).Height(58),
	).Height(timelineHeight).Gap(8)
}

func (e *editor) exportDialog() *ui.Element {
	return ui.Dialog("export-dialog", "导出 MP4", e.exportOpen, func() { e.exportOpen = false },
		label("export-settings", "H.264 / AAC · 30 fps"),
		ui.Row("export-presets",
			action("export-720p", "720p", 126, false, func() { e.export(export720p) }).Variant(ui.Secondary),
			action("export-1080p", "1080p", 126, false, func() { e.export(export1080p) }),
		))
}

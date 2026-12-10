package main

import (
	"fmt"
	"image/color"
	"path/filepath"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
)

var (
	background    = rgb(0x080e19)
	panel         = rgb(0x111d29)
	inset         = rgb(0x060a10)
	border        = rgb(0x30414c)
	ink           = rgb(0xedf6f4)
	muted         = rgb(0xacbfc4)
	accent        = rgb(0x21e79a)
	mint          = rgb(0xb2f8ce)
	selectionFill = rgb(0x164b40)
	clipFill      = rgb(0x20323e)
	clipBorder    = rgb(0x48616b)
)

func rgb(hex uint32) color.NRGBA {
	return color.NRGBA{R: uint8(hex >> 16), G: uint8(hex >> 8), B: uint8(hex), A: 255}
}

func editorTheme() ui.Theme {
	t := ui.NewTheme(true)
	t.Background, t.Surface, t.Muted = background, panel, rgb(0x1d303c)
	t.Text, t.MutedText, t.Border = ink, muted, border
	t.Hover, t.Selection = rgb(0x2b4350), selectionFill
	t.Accent, t.AccentText, t.Focus = accent, rgb(0x06251b), mint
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
	timelineHeight      = 210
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
	toggleIcon, toggleLabel := "panel-left-close", "收起素材区"
	if e.libraryCollapsed {
		toggleIcon, toggleLabel = "panel-left-open", "展开素材区"
	}
	header := ui.Row("header",
		ui.Row("traffic-space").Width(78),
		ui.IconButton("toggle-library", toggleLabel, lucide.Must(toggleIcon), func() {
			e.libraryCollapsed = !e.libraryCollapsed
		}).Height(headerControlHeight).Variant(ui.Secondary),
		ui.Row("title-drag",
			label("project-name", shortName(name, 40)).Height(headerControlHeight).Grow(1),
		).Grow(1).Height(headerControlHeight),
		ui.IconButton("open-settings", "设置", lucide.Must("sliders-horizontal"), e.openSettings).Height(headerControlHeight).Variant(ui.Secondary).Disabled(e.busy),
		ui.IconButton("open-project", "打开工程", lucide.Must("folder-open"), e.open).Height(headerControlHeight).Variant(ui.Secondary).Disabled(e.busy),
		ui.IconButton("save-project", "保存", lucide.Must("save"), e.save).Height(headerControlHeight).Variant(ui.Secondary).Disabled(e.busy || !e.dirty),
		action("export", "导出", 102, e.busy || len(e.Clips) == 0 || e.ffmpeg == "", func() { e.exportOpen = true }),
	).Height(headerControlHeight).Gap(9)
	titleBar := ui.Column("title-bar",
		ui.Row("title-bar-inset").Height((headerHeight-headerControlHeight)/2),
		header,
	).Height(headerHeight).Gap(0)
	var panels []*ui.Element
	if !e.libraryCollapsed {
		panels = append(panels, e.library().Height(workbenchHeight))
	}
	panels = append(panels, e.preview().Height(workbenchHeight), e.inspector().Height(workbenchHeight))
	workbench := ui.Row("workbench", panels...).Gap(workspaceGap).Height(workbenchHeight)
	status := ui.Row("status-bar",
		label("status", shortName(e.status, 105)).Grow(1),
		label("status-format", "MP4 视频 / MP3 音频").Width(143),
	).Height(statusHeight)
	root := ui.Column("workspace", titleBar, workbench, e.timeline(), status, e.exportDialog(), e.aiDialog(), e.settingsDialog(), e.captionsDialog(), e.recordingDialog()).Padding(workspacePadding).Gap(workspaceGap)
	return backgroundOf(root, background, 0)
}

func libraryIcon(id, label, icon string, disabled bool, run func()) *ui.Element {
	const size = 28
	button := ui.IconButton(id, label, lucide.Must(icon), run).Width(size).Height(size).Variant(ui.Ghost).Disabled(disabled)
	return ui.Column(id+"-control", button, ui.Tooltip(id+"-hint", id, label)).Width(size).Height(size)
}

func (e *editor) library() *ui.Element {
	header := ui.Row("library-header", title("media-title", "媒体库").Height(28).Grow(1),
		libraryIcon("import", "导入素材", "folder-input", e.busy, e.importMedia),
		e.recordingButton(),
		label("media-count", fmt.Sprintf("%d 项", len(e.Media))).Height(28)).Gap(4).Height(28)
	items := make([]*ui.Element, 0, len(e.Media))
	for i, m := range e.Media {
		id := fmt.Sprintf("media-%d", i)
		kind := timecode(m.Duration)
		if m.Still {
			kind = "图片"
		}
		selected := i == e.asset
		// The tooltip tracks pointer and keyboard focus across all regions of the tile.
		hintID := id + "-name"
		showAdd := false
		if e.librarySurface != nil {
			_, showAdd = e.librarySurface.Bounds(hintID)
		}
		selectRegion := func(suffix string) *ui.Element {
			return ui.ActionRow(id+suffix, "预览："+m.name(), func() { e.selectMedia(i) }).PaintSurface(nil)
		}
		const tileHeight, footerHeight, insetRight, addSize = 114, 31, 8, 28
		regions := []*ui.Element{selectRegion("-preview").Height(tileHeight)}
		if showAdd && !e.busy {
			add := ui.IconButton(id+"-add", "添加到时间线："+m.name(), lucide.Must("plus"), func() { e.addMedia(i) }).Width(addSize).Height(addSize)
			regions = []*ui.Element{
				selectRegion("-preview").Height(tileHeight - footerHeight - addSize),
				ui.Row(id+"-action-row", selectRegion("-lower-preview").Grow(1).Height(addSize), add,
					selectRegion("-edge").Width(insetRight).Height(addSize)).Gap(0).Height(addSize),
				selectRegion("-caption").Height(footerHeight),
			}
		}
		card := ui.Column(id, regions...).Gap(0).Height(tileHeight).Disabled(e.busy).
			PaintSurface(func(p *ui.Painter, r ui.Rect) {
				p.Fill(r, p.Theme().Muted, 6)
				cover := ui.Rect{X: r.X + 3, Y: r.Y + 3, W: r.W - 6, H: r.H - 29}
				p.Fill(cover, inset, 4)
				if m.Poster != nil && !m.Poster.Bounds().Empty() {
					size := m.Poster.Bounds().Size()
					scale := min(cover.W/float64(size.X), cover.H/float64(size.Y))
					w, h := float64(size.X)*scale, float64(size.Y)*scale
					p.Image(ui.Rect{X: cover.X + (cover.W-w)/2, Y: cover.Y + (cover.H-h)/2, W: w, H: h}, m.Poster, 3)
				}
				badgeWidth := 62.0
				if m.Still {
					badgeWidth = 34
				}
				badge := ui.Rect{X: cover.X + 4, Y: cover.Y + cover.H - 20, W: badgeWidth, H: 17}
				p.Fill(badge, inset, 4)
				p.StyledText(badge.X+5, badge.Y+12, kind, ui.TextSpan{}, 10, ink)
				p.StyledText(r.X+8, r.Y+r.H-8, shortName(m.name(), 13), ui.TextSpan{}, 11, ink)
				if selected {
					p.Stroke(r, accent, 6, 2)
				}
			})
		hint := ui.Tooltip(hintID, id, m.name()).HoverDelay(0, 0)
		items = append(items, ui.Column(id+"-tile", card, hint).Gap(0))
	}
	if len(items) > 0 {
		items = []*ui.Element{ui.Grid("media-grid", 2, 8, items...)}
	} else {
		items = append(items, label("library-empty", "导入视频或图片以开始剪辑").Wrap(true),
			label("library-formats", "MP4 / MOV / PNG / JPG").Wrap(true))
		if e.ffmpeg == "" {
			items = append(items, label("ffmpeg-missing", "视频导入与导出需要 FFmpeg").Wrap(true))
		}
	}
	body := ui.ScrollArea("library-scroll", &e.libraryScroll, items...).Gap(5).Height(1).Grow(1)
	return panelBox("library", header, body).Width(350)
}

func (e *editor) preview() *ui.Element {
	mode := "时间线"
	if e.source {
		mode = "素材"
	}
	display := ui.Canvas("monitor", "预览画面", func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, inset, 7)
		ratio := e.canvasRatio()
		scale := min((r.W-20)/float64(ratio.width), (r.H-16)/float64(ratio.height))
		if scale <= 0 {
			return
		}
		w, h := scale*float64(ratio.width), scale*float64(ratio.height)
		x, y := r.X+(r.W-w)/2, r.Y+(r.H-h)/2
		canvas := ui.Rect{X: x, Y: y, W: w, H: h}
		p.Fill(canvas, rgb(0), 0)
		if e.frame != nil && !e.frame.Bounds().Empty() {
			b := e.frame.Bounds()
			fit := min(w/float64(b.Dx()), h/float64(b.Dy()))
			fw, fh := float64(b.Dx())*fit, float64(b.Dy())*fit
			p.Image(ui.Rect{X: x + (w-fw)/2, Y: y + (h-fh)/2, W: fw, H: fh}, e.frame, 0)
		}
		p.Stroke(canvas, border, 0, 1)
		if e.frame != nil {
			return
		}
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
	cursor, length := e.monitorPosition()
	position := timecode(*cursor) + "  /  " + timecode(length)
	children := []*ui.Element{
		ui.Row("preview-header", title("preview-title", "预览").Grow(1), action("open-captions", "字幕与配音", 90, e.busy || len(e.Clips) == 0, e.openCaptions).Variant(ui.Secondary), label("preview-mode", mode).Width(48)).Height(32),
		display,
	}
	if len(e.Captions.Cues) > 0 {
		children = append(children, ui.Text("preview-subtitle", e.activeCaption()).Wrap(true).Height(36).FontSize(14))
	}
	children = append(children, ui.Row("transport", label("preview-clock", position).Width(140), spacer("transport-left"),
		action("restart", "|◀", 42, e.busy || length == 0, e.restartPreview).Label("回到开头").Variant(ui.Secondary),
		action("play", play, 85, e.busy || length == 0, e.togglePlayback),
		spacer("transport-right"), e.ratioSelector()).Height(32))
	return panelBox("preview", children...).Grow(1)
}

func (e *editor) ratioSelector() *ui.Element {
	current := e.canvasRatio()
	items := make([]ui.MenuItem, 0, len(canvasRatios))
	for _, ratio := range canvasRatios {
		label := ratio.label
		if ratio.width == ratio.height {
			label += "（4:4）"
		}
		items = append(items, ui.MenuItem{ID: ratio.label, Label: label, Action: func() {
			if !e.busy && e.canvasRatio() != ratio {
				e.CanvasRatio = ratio.label
				e.dirty = true
			}
		}})
	}
	return ui.DropdownMenu("preview-ratio", current.label+" ▾", &e.ratioMenu, items).Width(68).Disabled(e.busy)
}

func (e *editor) inspector() *ui.Element {
	if r := e.autoEdit; r != nil {
		return panelBox("inspector", title("auto-title", "AI 自动剪辑"), action("auto-stop", "停止并还原", 0, false, func() { e.endAutoEdit(r, "已停止自动剪辑，原时间线已还原") }).Variant(ui.Outline), ui.Text("auto-step", e.status).Wrap(true), label("auto-detail", r.detail).Wrap(true)).Width(174)
	}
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
	index, offset := e.clipAt(e.playhead)
	cannotSplit := !e.canSplit(index, offset)
	var lengthAtHead time.Duration
	if index >= 0 {
		lengthAtHead = e.Clips[index].length()
	}
	editMenu := ui.DropdownMenu("clip-tools", "片段工具", &e.clipMenu, []ui.MenuItem{
		{ID: "trim-start", Label: "将片头修剪到播放头", Disabled: offset <= 0 || lengthAtHead-offset < minimumCut, Action: func() { e.trim(true) }},
		{ID: "trim-end", Label: "将片尾修剪到播放头", Disabled: offset < minimumCut || offset >= lengthAtHead, Action: func() { e.trim(false) }},
		{ID: "duplicate", Label: "复制到片段后方", Action: e.duplicate},
		{ID: "merge", Label: "与下一连续切片合并", Disabled: !e.canMergeNext(e.selection), Action: e.merge},
	}).Width(84).Disabled(e.busy || e.source || e.selection < 0)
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
		editMenu, spacer("timeline-space"), label("clip-count", fmt.Sprintf("%d 个片段     %s", len(e.Clips), timecode(total))).Width(148),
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
		defer e.filmstrip.prune()
		p.Fill(r, inset, 6)
		if total == 0 {
			p.Text(r.X+14, r.Y+32, "点击素材上的加号添加到时间线", muted)
			return
		}
		width := max(0, r.W-20)
		x := r.X + 10
		for i, c := range e.Clips {
			w := width * float64(c.length()) / float64(total)
			box := ui.Rect{X: x, Y: r.Y + 7, W: max(0, w-2), H: r.H - 14}
			if box.W > 0 {
				m := e.Media[c.Source]
				fill, stroke := clipFill, clipBorder
				if i == e.selection {
					fill, stroke = selectionFill, accent
				}
				p.Fill(box, fill, 5)
				e.drawFilmstrip(p, box, m, c)
				p.Stroke(box, stroke, 5, 1)
			}
			x += w
		}
		if !e.source {
			x = r.X + 10 + width*float64(e.playhead)/float64(total)
			p.Line(x, r.Y+2, x, r.Y+r.H-2, 2, mint)
		}
	}).Height(72).Grow(1)

	return panelBox("timeline", toolbar,
		ui.Row("ruler-row", label("ruler-label", "播放位置").Width(65),
			ui.Column("ruler-controls", ticks,
				ui.Slider("playhead", "播放位置", e.playhead.Seconds(), 0, max(0.04, total.Seconds()), .01,
					func(v float64) { e.seek(time.Duration(v * float64(time.Second))) }).Disabled(e.busy || total == 0).Height(24),
			).Gap(0).Grow(1)).Height(53),
		ui.Row("track-row", title("track-name", "主轨道").Width(65), track.Grow(1)).Height(72),
	).Height(timelineHeight).Gap(8)
}

func (e *editor) exportDialog() *ui.Element {
	return ui.Dialog("export-dialog", "导出时间线", e.exportOpen, func() { e.exportOpen = false },
		label("export-settings", "工程画幅 "+e.canvasRatio().label+" · MP4 · H.264 / AAC · 30 fps"),
		ui.Row("export-presets",
			action("export-720p", "720p", 126, false, func() { e.export(export720p.forCanvas(e.canvasRatio())) }).Variant(ui.Secondary),
			action("export-1080p", "1080p", 126, false, func() { e.export(export1080p.forCanvas(e.canvasRatio())) }),
			action("export-4k", "4K", 100, false, func() { e.export(export4K.forCanvas(e.canvasRatio())) }).Variant(ui.Secondary),
		),
		label("export-override", "其他画幅 · 1080p"),
		ui.Row("export-social",
			action("export-portrait", "竖屏 9∶16", 126, false, func() { e.export(exportPortrait) }).Variant(ui.Secondary),
			action("export-square", "方形 1∶1", 126, false, func() { e.export(exportSquare) }).Variant(ui.Secondary),
		),
		label("export-audio-settings", "MP3 音频 · 192 kbps · 立体声"),
		action("export-mp3", "导出 MP3", 126, false, func() { e.export(exportMP3) }).Variant(ui.Secondary),
	)
}

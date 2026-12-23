package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
	"golang.org/x/image/draw"
)

var (
	background    = rgb(0xeeeae5)
	panel         = rgb(0xf8f6f2)
	inset         = rgb(0xe8e5e0)
	border        = rgb(0xd5d0c9)
	ink           = rgb(0x302d2a)
	muted         = rgb(0x69645e)
	accent        = rgb(0xdc632b)
	playheadColor = rgb(0x23201e)
	selectionFill = rgb(0xf9ddc9)
	videoBlue     = rgb(0x447eac)
	layerPurple   = rgb(0x82649f)
	readyGreen    = rgb(0x44835b)
	brandIcon     = loadBrandIcon()
)

func loadBrandIcon() image.Image {
	icon, err := png.Decode(bytes.NewReader(appIcon))
	if err != nil {
		panic(err)
	}
	// Keep a filtered Retina-sized copy for the two small in-window marks.
	thumbnail := image.NewNRGBA(image.Rect(0, 0, 116, 116))
	draw.CatmullRom.Scale(thumbnail, thumbnail.Bounds(), icon, icon.Bounds(), draw.Src, nil)
	return thumbnail
}

func rgb(hex uint32) color.NRGBA {
	return color.NRGBA{R: uint8(hex >> 16), G: uint8(hex >> 8), B: uint8(hex), A: 255}
}

func editorTheme() ui.Theme {
	t := ui.NewTheme(false)
	t.Background, t.Surface, t.Muted = background, panel, rgb(0xeae6e0)
	t.Text, t.MutedText, t.Border = ink, muted, border
	t.Hover, t.Selection = rgb(0xe1dcd5), selectionFill
	t.Accent, t.AccentText, t.Focus = accent, rgb(0xffffff), accent
	t.Style = ui.StyleNova
	t.Height, t.Radius, t.FontSize = 32, 7, 13
	return t
}

func backgroundOf(e *ui.Element, fill color.NRGBA, radius float64) *ui.Element {
	return e.PaintSurface(func(p *ui.Painter, r ui.Rect) { p.Fill(r, fill, radius) })
}

func panelBox(id string, children ...*ui.Element) *ui.Element {
	return ui.Column(id, children...).Padding(14).Gap(10).PaintSurface(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, panel, 2)
		p.Stroke(r, border, 2, 1)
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
	workspacePadding    = 3
	workspaceGap        = 5
	headerHeight        = 46
	headerControlHeight = 32
	timelineHeight      = 224
	statusHeight        = 17
)

func (e *editor) view() *ui.Element {
	height := e.viewportHeight
	if height == 0 {
		height = initialHeight
	}
	available := height - 2*workspacePadding - 3*workspaceGap - headerHeight - statusHeight
	const minWorkbenchHeight = 220
	maxTimeline := max(float64(timelineHeight), available-minWorkbenchHeight)
	preferred := e.preferredTimelineHeight
	if preferred == 0 {
		preferred = timelineHeight
		if len(e.Layers) > e.firstLevel() {
			preferred += mainTrackHeight
		}
	}
	timelineSize := min(maxTimeline, max(float64(timelineHeight), preferred))
	workbenchHeight := available - timelineSize
	name := shortName(e.name(), 16)
	if e.dirty {
		name += " •"
	}
	toggleIcon, toggleLabel := "panel-left-close", "收起素材区"
	if e.libraryCollapsed {
		toggleIcon, toggleLabel = "panel-left-open", "展开素材区"
	}
	header := ui.Row("header",
		ui.Row("traffic-space").Width(76),
		ui.Canvas("brand-mark", appName, func(p *ui.Painter, r ui.Rect) {
			p.Image(r, brandIcon, 0)
		}).Width(headerControlHeight).Height(headerControlHeight),
		ui.Text("wordmark", appName).Height(headerControlHeight).FontSize(17).FontWeight(700),
		titleBarIcon("toggle-library", toggleLabel, toggleIcon, func() {
			e.libraryCollapsed = !e.libraryCollapsed
		}),
		titleBarIcon("undo", "撤销", "undo-2", func() { e.history(&e.undo, &e.redo) }).Disabled(e.busy || len(e.undo) == 0),
		titleBarIcon("redo", "重做", "redo-2", func() { e.history(&e.redo, &e.undo) }).Disabled(e.busy || len(e.redo) == 0),
		ui.Row("title-drag",
			spacer("title-before"),
			ui.Button("project-name", name, e.editTitle).Label("修改工程名称 · "+e.name()).Variant(ui.Ghost).Height(headerControlHeight).FontWeight(600).Disabled(e.busy),
			spacer("title-after"),
		).Grow(1).Height(headerControlHeight),
		titleBarIcon("open-settings", "设置", "sliders-horizontal", e.openSettings).Disabled(e.busy),
		titleBarIcon("open-project", "打开工程", "folder-open", e.open).Disabled(e.busy),
		titleBarIcon("save-project", "保存", "save", e.save).Disabled(e.busy || !e.dirty),
		titleBarIcon("toggle-right", "切换右侧栏", map[bool]string{true: "panel-right-open", false: "panel-right-close"}[e.rightHidden], func() { e.rightHidden = !e.rightHidden }).Disabled(e.autoEdit != nil),
		action("export", "导出", 82, e.busy || e.duration() == 0 || e.ffmpeg == "", func() { e.rangeOnly = e.Notes.valid(e.duration()); e.exportOpen = true }).CornerRadius(16).FontWeight(600),
	).Height(headerControlHeight).Gap(9)
	titleBar := ui.Column("title-bar",
		ui.Row("title-bar-inset").Height((headerHeight-headerControlHeight)/2),
		header,
	).Height(headerHeight).Gap(0)
	split := e.divider("timeline-split/divider", "调整时间线高度", 0, true, &e.preferredTimelineHeight, timelineSize, timelineHeight, maxTimeline, -1)
	editingArea := ui.Column("editing-area", e.workbench(workbenchHeight), split, e.timeline(timelineSize)).Gap(0).Height(available + workspaceGap)
	status := ui.Row("status-bar",
		ui.Canvas("status-light", "", func(p *ui.Painter, r ui.Rect) {
			fill := readyGreen
			if e.busy {
				fill = accent
			}
			p.Fill(ui.Rect{X: r.X + 2, Y: r.Y + 5, W: 7, H: 7}, fill, 3.5)
		}).Width(12).Height(statusHeight),
		label("status", shortName(e.status, 105)).Grow(1),
		label("status-format", e.projectFormat()).Width(200),
	).Height(statusHeight)
	root := ui.Column("workspace", titleBar, editingArea, status, e.generatorDialog(), e.textDialog(), e.titleDialog(), e.exportDialog(), e.aiDialog(), e.editHistoryDialog(), e.settingsDialog(), e.captionsDialog(), e.recordingDialog()).Padding(workspacePadding).Gap(workspaceGap)
	return backgroundOf(root, background, 0)
}

// Use the 14-point glyph while keeping the button's independent hit area.
func compactIconButton(id, label, name string, run func()) *ui.Element {
	return ui.IconButton(id, label, lucide.Must(name), run).Size(ui.ControlXS).Width(36).Height(36)
}

func appDialog(id, title string, open bool, dismiss func(), content ...*ui.Element) *ui.Element {
	header := ui.Row(id+"/header", ui.Heading(id+"/title", title, 3).Grow(1),
		compactIconButton(id+"/close", "关闭", "x", dismiss).Width(32).Height(32).Variant(ui.Ghost))
	return ui.Modal(id, title, open, dismiss, append([]*ui.Element{header}, content...)...)
}

func titleBarIcon(id, label, name string, run func()) *ui.Element {
	return compactIconButton(id, label, name, run).Height(headerControlHeight).Variant(ui.Ghost).
		WithSurfacePainter(func(_ *ui.Painter, s ui.SurfaceAppearance) bool {
			return s.Part == ui.SurfaceBody
		}, false)
}

func libraryIcon(id, label, icon string, disabled bool, run func()) *ui.Element {
	const size = 28
	button := compactIconButton(id, label, icon, run).Width(size).Height(size).Variant(ui.Ghost).Disabled(disabled)
	return ui.Column(id+"-control", button, ui.Tooltip(id+"-hint", id, label)).Width(size).Height(size)
}

func (e *editor) library() *ui.Element {
	if e.mediaQuery == nil {
		e.mediaQuery = ui.NewTextBuffer("")
	}
	matches := e.filteredMedia()
	header := ui.Row("library-header", ui.Input("media-search", "搜索素材", e.mediaQuery).Placeholder("搜索素材").Height(28).Grow(1),
		libraryIcon("import", "导入素材", "folder-input", e.busy, e.importMedia),
		e.recordingButton(),
		label("media-count", fmt.Sprintf("%d 项", len(matches))).Height(28)).Gap(4).Height(28)
	items := make([]*ui.Element, 0, len(e.Media))
	for _, i := range matches {
		m := e.Media[i]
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
			showAdd = showAdd || e.librarySurface.Focused() == id+"-add"
		}
		if e.assetDrag != nil && e.assetDrag.source == i {
			showAdd = e.assetDrag.showAdd
		}
		selectRegion := func(suffix string) *ui.Element {
			return ui.ActionRow(id+suffix, "预览："+m.name(), func() { e.selectMedia(i) }).PaintSurface(nil).OnPointer(e.assetPointer(i, showAdd))
		}
		const tileHeight, footerHeight, insetRight, addSize = 114, 31, 8, 28
		regions := []*ui.Element{selectRegion("-preview").Height(tileHeight)}
		if showAdd && !e.busy {
			add := compactIconButton(id+"-add", "添加到时间线："+m.name(), "plus", func() { e.addMedia(i) }).Width(addSize).Height(addSize)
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
				if m.AudioOnly {
					p.Icon(lucide.Must("music"), ui.Rect{X: cover.X + cover.W/2 - 12, Y: cover.Y + cover.H/2 - 16, W: 24, H: 24}, readyGreen, 2)
				} else if m.Poster != nil && !m.Poster.Bounds().Empty() {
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
				p.Fill(badge, color.NRGBA{R: 36, G: 32, B: 29, A: 210}, 4)
				p.StyledText(badge.X+5, badge.Y+12, kind, ui.TextSpan{}, 10, rgb(0xffffff))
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
	} else if len(e.Media) > 0 {
		items = append(items, label("no-results", "没有匹配的素材"), action("clear-filter", "显示全部素材", 0, false, e.clearMediaFilter).Variant(ui.Secondary))
	} else {
		items = append(items,
			ui.Row("library-top-space").Height(10),
			action("import-empty", "＋  导入素材", 0, e.busy, e.importMedia).Height(42).Variant(ui.Outline),
			label("library-empty", "选择视频、图片或音乐开始剪辑").Wrap(true),
			label("library-formats", "MP4 / MOV / PNG / JPG / MP3 / WAV").Wrap(true))
		if e.ffmpeg == "" {
			items = append(items, label("ffmpeg-missing", "视频导入与导出需要 FFmpeg").Wrap(true))
		}
	}
	body := ui.ScrollArea("library-scroll", &e.libraryScroll, items...).Gap(5).Height(1).Grow(1)
	return panelBox("library", e.mediaTabs(), header, body)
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
		if e.frame == nil && (e.source || e.duration() == 0) {
			p.Fill(canvas, rgb(0xf5f2ed), 4)
			p.Stroke(canvas, border, 4, 1)
			size := min(58, h*0.42)
			badge := ui.Rect{X: x + (w-size)/2, Y: y + (h-size)/2, W: size, H: size}
			if e.source && e.Media[e.asset].AudioOnly {
				p.Icon(lucide.Must("music"), badge, readyGreen, 2)
			} else {
				p.Image(badge, brandIcon, 0)
			}
			return
		}
		p.Fill(canvas, rgb(0), 0)
		drawLayer := func(frame image.Image) {
			if frame == nil || frame.Bounds().Empty() {
				return
			}
			b := frame.Bounds()
			fit := min(w/float64(b.Dx()), h/float64(b.Dy()))
			fw, fh := float64(b.Dx())*fit, float64(b.Dy())*fit
			p.Image(ui.Rect{X: x + (w-fw)/2, Y: y + (h-fh)/2, W: fw, H: fh}, frame, 0)
		}
		drawLayer(e.frame)
		if !e.source {
			for _, f := range e.overlayFrames {
				drawLayer(f)
			}
		}
		p.Stroke(canvas, border, 0, 1)
	}).Grow(1)
	play := "play"
	if e.playing {
		play = "pause"
	}
	cursor, length := e.monitorPosition()
	children := []*ui.Element{display}
	control := func(id, label, icon string, run func()) *ui.Element {
		return compactIconButton(id, label, icon, run).Width(32).Height(32).Variant(ui.Ghost).Disabled(e.busy || length == 0)
	}
	children = append(children, ui.Row("transport",
		ui.Column("clock", title("preview-clock", timecode(*cursor)), label("preview-end", mode+"  /  "+timecode(length))).Gap(0).Width(114),
		spacer("transport-left"), control("restart", "回到开头", "skip-back", e.restartPreview),
		control("play", "播放或暂停", play, e.togglePlayback).Variant(ui.Secondary).CornerRadius(16),
		control("to-end", "跳到末尾", "skip-forward", func() { e.pause(); *cursor = length; e.updatePreview(false) }),
		spacer("transport-right"), ui.Row("ratio-space").Width(43), e.ratioSelector()).Gap(3).Height(36))
	return backgroundOf(ui.Column("preview", children...).Padding(10).Grow(1).Gap(8), panel, 2)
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
		return panelBox("inspector", title("auto-title", "AI 自动剪辑"), action("auto-stop", "停止并还原", 0, false, func() { e.endAutoEdit(r, "已停止并还原", "已停止自动剪辑，原时间线已还原") }).Variant(ui.Outline), ui.Text("auto-step", e.status).Wrap(true), label("auto-detail", r.detail).Wrap(true))
	}
	if e.toolsTab {
		return e.toolsPanel()
	}
	if e.projectTab {
		return e.projectPanel()
	}
	return e.chatPanel()
}

func (e *editor) timeline(height float64) *ui.Element {
	total := e.duration()
	index, offset := e.clipAt(e.playhead)
	selected, count := e.selection, len(e.Clips)
	canMerge := e.canMergeNext(selected)
	var lengthAtHead time.Duration
	if index >= 0 {
		lengthAtHead = e.Clips[index].length()
	}
	if i := e.overlaySelection - 1; i >= 0 && i < len(e.selectedClips()) {
		selected, count = i, len(e.selectedClips())
		o := e.selectedClips()[i]
		offset, lengthAtHead = e.playhead-o.Start, o.Clip.length()
		canMerge = i+1 < count && o.end() == e.selectedClips()[i+1].Start && o.Clip.Source == e.selectedClips()[i+1].Clip.Source && o.Clip.Out == e.selectedClips()[i+1].Clip.In
	}
	cannotSplit := offset < minimumCut || lengthAtHead-offset < minimumCut
	const size = 32
	icon := func(id, label, name string, disabled bool, run func()) *ui.Element {
		return compactIconButton(id, label, name, run).Width(size).Height(size).Variant(ui.Ghost).Disabled(disabled)
	}
	withHint := func(id, label string, control *ui.Element) *ui.Element {
		return ui.Column(id+"-control", control, ui.Tooltip(id+"-hint", id, label)).Width(size).Height(size)
	}
	tool := func(id, label, name string, disabled bool, run func()) *ui.Element {
		return withHint(id, label, icon(id, label, name, disabled, run))
	}
	trigger := icon("clip-tools/trigger", "片段工具", "ellipsis", e.busy || e.source || selected < 0, func() {
		e.clipMenu = ui.ContextMenuState{Menu: ui.MenuState{Open: true}}
	})
	editMenu := ui.ContextMenu("clip-tools", trigger, &e.clipMenu, []ui.MenuItem{
		{ID: "trim-start", Label: "将片头修剪到播放头", Disabled: offset <= 0 || lengthAtHead-offset < minimumCut, Action: func() { e.trim(true) }},
		{ID: "trim-end", Label: "将片尾修剪到播放头", Disabled: offset < minimumCut || offset >= lengthAtHead, Action: func() { e.trim(false) }},
		{ID: "duplicate", Label: "复制到片段后方", Action: e.duplicate},
		{ID: "merge", Label: "与下一连续切片合并", Disabled: !canMerge, Action: e.merge},
	}).Width(size).Height(size)
	if e.playing && !e.source {
		e.revealTime(e.playhead)
	}
	w := e.windowFor(total)
	command := func(id, text, icon string, width float64, disabled bool, run func()) *ui.Element {
		if e.viewportWidth > 0 && e.viewportWidth < 1080 {
			return action(id, text, width-30, disabled, run).Variant(ui.Ghost).FontSize(12)
		}
		return ui.MenuButton(id, text, lucide.Must(icon), run).Width(width).Height(32).FontSize(12).Disabled(disabled)
	}
	magnet := icon("snap", "吸附片段边缘", "magnet", false, func() { e.snapEnabled = !e.snapEnabled })
	if e.snapEnabled {
		magnet.Variant(ui.Primary)
	}
	toolbar := ui.Row("timeline-toolbar",
		tool("ai-edit", "AI 粗剪", "sparkles", e.busy || e.ffmpeg == "" || len(e.Media) == 0, e.openAI),
		tool("add-layer", "添加图层", "plus", e.busy, e.addLayer),
		tool("ai-history", "AI 剪辑记录", "history", e.busy, e.showEditHistory),
		tool("frame-back", "上一帧", "step-back", e.busy || total == 0 || e.playhead == 0, func() { e.stepFrame(-1) }),
		tool("frame-forward", "下一帧", "step-forward", e.busy || total == 0 || e.playhead >= total, func() { e.stepFrame(1) }),
		tool("split", "分割", "scissors", e.busy || cannotSplit || e.source, e.split),
		tool("remove", "删除", "trash-2", e.busy || (e.selection < 0 && e.overlaySelection == 0), e.remove),
		tool("previous-clip", "选择上一片段", "skip-back", e.busy || selected <= 0, func() { e.selectAdjacent(-1) }),
		tool("next-clip", "选择下一片段", "skip-forward", e.busy || selected+1 >= count, func() { e.selectAdjacent(1) }),
		tool("move-left", "片段前移", "arrow-left", e.busy || selected <= 0, func() { e.move(-1) }),
		tool("move-right", "片段后移", "arrow-right", e.busy || selected < 0 || selected+1 >= count, func() { e.move(1) }),
		withHint("clip-tools/trigger", "片段工具", editMenu),
		command("add-caption", "添加字幕", "type", 106, e.busy || len(e.Clips) == 0, func() { e.editCue(e.playhead) }),
		command("open-captions", "自动字幕", "captions", 106, e.busy || len(e.Clips) == 0, e.openCaptions),
		command("cut-pauses", "移除静音", "audio-lines", 106, e.busy || len(e.Clips) == 0 || e.ffmpeg == "", e.cutPauses),
		command("add-music", "音乐", "music", 82, e.busy, func() { e.chooseMusic(len(e.Layers) + 1) }),
		spacer("timeline-space"), withHint("snap", "吸附片段边缘", magnet),
		tool("zoom-fit", "适应全部片段", "scan", e.zoom == 0, func() { e.zoomTo(0) }),
		tool("zoom-out", "缩小轨道", "zoom-out", e.zoom <= 0, func() { e.zoomTo(e.zoom - 1) }),
		ui.Slider("timeline-zoom", "轨道缩放", e.zoom, 0, maxZoom, .1, e.zoomTo).Width(88).Height(32),
		tool("zoom-in", "放大轨道", "zoom-in", e.zoom >= maxZoom, func() { e.zoomTo(e.zoom + 1) }),
	).Height(32).Gap(2)
	drawHead := func(p *ui.Painter, r ui.Rect) {
		if total > 0 && !e.source {
			w.head(p, r, e.playhead)
		}
	}
	track := ui.Canvas("track-clips", "图层 1", func(p *ui.Painter, r ui.Rect) {
		defer e.filmstrip.prune()

		p.Fill(r, inset, 6)
		if total == 0 {
			p.Text(r.X+14, r.Y+32, "点击素材上的加号添加到时间线", muted)
			return
		}
		var start time.Duration
		for i, c := range e.Clips {
			box, visible, ok := w.clipBox(r, start, c)
			start += c.length()
			if ok {
				m := e.Media[c.Source]
				fill, stroke := videoBlue, videoBlue
				if m.AudioOnly {
					fill, stroke = readyGreen, readyGreen
				}
				if i == e.selection {
					stroke = accent
				}
				p.Fill(box, fill, 5)
				e.drawFilmstrip(p, box, m, visible)
				p.Stroke(box, stroke, 5, 2)
			}
		}
		drawHead(p, r)
	}).Height(mainTrackHeight).Grow(1)
	const headerWidth = 158
	header := func(level int, name string) *ui.Element {
		id := layerID(level)
		trackColor := videoBlue
		if level > 0 {
			trackColor = layerPurple
		}
		speaker, hint := "volume-2", "静音"+name
		if e.MutedLayers[level] {
			speaker, hint = "volume-x", "取消静音"+name
		}
		controls := ui.Row(id+"-header", ui.Canvas(id+"-stripe", "", func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, trackColor, 2)
		}).Width(4).Height(28), ui.Text(id+"-name", name).FontSize(12).FontWeight(600).Height(28).Grow(1), libraryIcon(id+"-mute", hint, speaker, e.busy, func() { e.toggleMute(level) }),
			libraryIcon(id+"-music", "添加音乐到"+name, "music", e.busy, func() { e.chooseMusic(level) }),
			libraryIcon(id+"-delete", "删除"+name, "trash-2", e.busy || (len(e.Layers) == 0 && len(e.Clips) == 0), func() { e.deleteLayer(level) })).Width(headerWidth).Gap(4)
		return ui.Column(id+"-label", ui.Row(id+"-inset").Height((mainTrackHeight-28)/2), controls).Width(headerWidth).Gap(0)
	}
	var rows []*ui.Element
	for level := len(e.Layers); level > 0; level-- {
		name := fmt.Sprintf("图层 %d", level+1-e.firstLevel())
		clips := e.Layers[level-1]
		layer := ui.Canvas(layerID(level), name, func(p *ui.Painter, r ui.Rect) {

			p.Fill(r, inset, 6)
			if len(clips) == 0 {
				p.Text(r.X+trackInset, r.Y+23, "拖入素材", muted)
			}
			for idx, o := range clips {
				box, visible, ok := w.clipBox(r, o.Start, o.Clip)
				if !ok {
					continue
				}
				stroke := layerPurple
				if e.Media[o.Clip.Source].AudioOnly {
					stroke = readyGreen
				}
				p.Fill(box, stroke, 4)
				e.drawFilmstrip(p, box, e.Media[o.Clip.Source], visible)
				if e.selectedLevel == level && e.overlaySelection == idx+1 {
					stroke = accent
				}
				p.Stroke(box, stroke, 4, 2)
			}
			if d := e.trackDrag; d != nil && d.target == level {
				p.Stroke(r, accent, 5, 2)
				x := w.x(r, d.dropAt)
				p.Line(x, r.Y+2, x, r.Y+r.H-2, 2, playheadColor)
			}
			drawHead(p, r)
		}).Height(overlayTrackHeight).Grow(1)

		if !e.busy {
			layer.OnPointer(e.trackPointer(level))
		}
		rows = append(rows, ui.Row(layerID(level)+"-row", header(level, name), layer).Height(mainTrackHeight))
	}
	if total > 0 && !e.busy {
		track.OnPointer(e.trackPointer(0))
	}
	if e.firstLevel() == 0 {
		rows = append(rows, ui.Row("track-row", header(0, "图层 1"), track).Height(mainTrackHeight))
	}
	trackSpace := height - timelineHeight + mainTrackHeight
	list := ui.ScrollArea("video-layers", &e.layerScroll, rows...).Gap(0).Height(trackSpace).OverlayScrollbars(true)
	drop := ui.Row("new-layer-drop", label("new-layer-hint", "拖到这里新建图层").Width(headerWidth), ui.Canvas("layer-guide", "", func(p *ui.Painter, r ui.Rect) { drawHead(p, r) }).Grow(1).Height(20)).Height(20)
	var nav *ui.Element
	if e.zoom > 0 && total > w.span {
		nav = ui.Slider("timeline-pan", "平移时间线", w.start.Seconds(), 0, (total - w.span).Seconds(), max(.000001, (total-w.span).Seconds()/2000), func(v float64) { e.windowStart = time.Duration(v * float64(time.Second)) }).Grow(1).Height(18)
	} else {
		nav = ui.Slider("playhead", "播放位置", e.playhead.Seconds(), 0, max(.04, total.Seconds()), .01, func(v float64) { e.seek(time.Duration(v * float64(time.Second))) }).Disabled(e.busy || total == 0).Height(18).Grow(1)
	}
	return panelBox("timeline", toolbar,
		ui.Row("ruler-row", title("ruler-label", timecode(e.playhead)).Height(28).Width(headerWidth), e.timeRuler(w, total)).Height(28),
		ui.Row("caption-row", title("caption-label", "T   字幕").Height(32).Width(headerWidth), e.captionLane(w)).Height(32),
		ui.Column("layer-stack", drop, list).Height(20+trackSpace).Gap(0),
		ui.Row("timeline-nav", label("nav-label", fmt.Sprintf("%.1f×   ·   %s", math.Exp2(e.zoom), timecode(total))).Width(headerWidth).Height(18), nav).Height(18),
	).Height(height).Gap(1)
}

func (e *editor) exportDialog() *ui.Element {
	return appDialog("export-dialog", "导出时间线", e.exportOpen, func() { e.exportOpen = false },
		e.exportControls(), label("export-settings", "工程画幅 "+e.canvasRatio().label+" · MP4 · H.264 / AAC · "+fmt.Sprint(e.frameRate())+" fps"),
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
		action("export-mp3", "导出 MP3", 126, false, func() { e.export(exportMP3) }).Variant(ui.Secondary), e.subtitleExports(),
	)
}

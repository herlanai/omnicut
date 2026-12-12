package main

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func (p project) frameRate() int {
	if p.FPS == 24 || p.FPS == 60 {
		return p.FPS
	}
	return 30
}
func (p project) projectFormat() string {
	r := p.canvasRatio()
	size := export1080p.forCanvas(r)
	return fmt.Sprintf("%s  ·  %d×%d  ·  %d fps", r.label, size.width, size.height, p.frameRate())
}
func (e *editor) clearMediaFilter() {
	e.mediaKind = ""
	e.mediaQuery = ui.NewTextBuffer("")
	e.libraryScroll = ui.ScrollState{}
}
func (e *editor) filteredMedia() []int {
	q := strings.ToLower(strings.TrimSpace(e.mediaQuery.String()))
	var matches []int
	for i, m := range e.Media {
		kind := "视频"
		if m.AudioOnly {
			kind = "音频"
		} else if m.Still {
			kind = "图片"
		}
		if (e.mediaKind == "" || e.mediaKind == kind) && strings.Contains(strings.ToLower(m.name()), q) {
			matches = append(matches, i)
		}
	}
	return matches
}

func studioTab(id, text string, selected bool, run func()) *ui.Element {
	b := action(id, text, 0, false, run).Variant(ui.Ghost).Height(28).FontSize(12).Grow(1)
	if selected {
		b.FontWeight(700).WithSurfacePainter(func(p *ui.Painter, s ui.SurfaceAppearance) bool {
			r := s.Bounds
			p.Line(r.X+3, r.Y+r.H-1, r.X+r.W-3, r.Y+r.H-1, 2, accent)
			return true
		}, false)
	}
	return b
}
func (e *editor) mediaTabs() *ui.Element {
	var tabs []*ui.Element
	for i, name := range []string{"媒体", "视频", "音频", "图片"} {
		kind := name
		if i == 0 {
			kind = ""
		}
		tabs = append(tabs, studioTab(fmt.Sprintf("media-tab-%d", i), name, e.mediaKind == kind, func() { e.mediaKind = kind; e.libraryScroll = ui.ScrollState{} }))
	}
	return ui.Row("media-tabs", tabs...).Gap(0).Height(28)
}
func (e *editor) inspectorTabs() *ui.Element {
	return ui.Row("side-tabs",
		studioTab("project-tab", "项目", e.projectTab, func() { e.projectTab = true }),
		studioTab("assistant-tab", "AI 剪辑", !e.projectTab, func() { e.projectTab = false })).Height(28).Grow(1).Gap(2)
}
func (e *editor) projectPanel() *ui.Element {
	header := ui.Row("side-header", e.inspectorTabs(), libraryIcon("rename-shortcut", "修改工程名", "pencil", e.busy, e.editTitle), libraryIcon("side-settings", "设置", "settings-2", e.busy, e.openSettings)).Height(28).Gap(4)
	setting := func(id, text string, opts []string, current string, set func(string)) *ui.Element {
		items := []*ui.Element{label(id+"-label", text).Height(28).Width(38)}
		for _, value := range opts {
			b := action(id+"-"+value, value, 0, e.busy, func() {
				if value != current {
					set(value)
					e.dirty = true
				}
			}).Height(28).FontSize(12).Grow(1)
			if current != value {
				b.Variant(ui.Secondary)
			}
			items = append(items, b)
		}
		return ui.Row(id, items...).Gap(3).Height(28)
	}
	count, music := 0, 0
	add := func(c clip) {
		count++
		if e.Media[c.Source].AudioOnly {
			music++
		}
	}
	for _, c := range e.Clips {
		add(c)
	}
	for _, l := range e.Layers {
		for _, o := range l {
			add(o.Clip)
		}
	}
	stat := func(id, k, v string) *ui.Element {
		return ui.Row(id, label(id+"-key", k).Grow(1).Height(20), ui.Text(id+"-value", v).FontSize(12).Height(20)).Height(20)
	}
	rows := []*ui.Element{
		title("overview-title", shortName(e.name(), 16)), label("overview-format", e.projectFormat()), ui.Separator("overview-line", false),
		setting("aspect", "画幅", []string{"16:9", "9:16", "1:1"}, e.canvasRatio().label, func(v string) { e.CanvasRatio = v }),
		setting("fps", "帧率", []string{"24", "30", "60"}, fmt.Sprint(e.frameRate()), func(v string) { fmt.Sscan(v, &e.FPS) }),
		ui.Separator("content-line", false), title("info-heading", "内容"),
		stat("info-clips", "片段", fmt.Sprint(count)), stat("info-media", "媒体", fmt.Sprint(len(e.Media))), stat("info-audio", "音乐片段", fmt.Sprint(music)), stat("info-length", "时长", timecode(e.duration())),
	}
	if e.asset >= 0 && e.asset < len(e.Media) {
		m := e.Media[e.asset]
		rows = append(rows, ui.Separator("asset-line", false), title("asset-info", "当前素材"), ui.Text("asset-name", m.name()).FontSize(12).Wrap(true), stat("asset-length", "源时长", timecode(m.Duration)))
		if !m.AudioOnly {
			rows = append(rows, stat("asset-size", "分辨率", fmt.Sprintf("%d × %d", m.Width, m.Height)))
		}
	}
	return panelBox("inspector", header, ui.ScrollArea("project-info", &e.projectScroll, rows...).Gap(6).Height(1).Grow(1).AutoHideScrollbars(true))
}

func (e *editor) openCommands() { e.commandQuery = ui.NewTextBuffer("") }
func (e *editor) commandsDialog() *ui.Element {
	if e.commandQuery == nil {
		return appDialog("commands-dialog", "搜索操作", false, nil)
	}
	close := func() { e.commandQuery = nil }
	q := strings.TrimSpace(e.commandQuery.String())
	var results []*ui.Element
	var first func()
	for i, cmd := range []struct {
		name    string
		run     func()
		enabled bool
	}{
		{"导入素材", e.importMedia, true}, {"修改工程名称", e.editTitle, true}, {"添加图层", e.addLayer, true},
		{"添加音乐", func() { e.chooseMusic(len(e.Layers) + 1) }, true},
		{"自动字幕与配音", e.openCaptions, len(e.Clips) > 0}, {"移除主轨静音", e.cutPauses, len(e.Clips) > 0 && e.ffmpeg != ""},
		{"AI 剪辑", func() { e.projectTab = false; e.rightHidden = false }, true}, {"项目设置 · 画幅与帧率", func() { e.projectTab = true; e.rightHidden = false }, true},
		{"导出视频或音频", func() { e.exportOpen = true }, e.duration() > 0 && e.ffmpeg != ""},
	} {
		if !strings.Contains(strings.ToLower(cmd.name), strings.ToLower(q)) {
			continue
		}
		run := func() { close(); cmd.run() }
		if first == nil && cmd.enabled {
			first = run
		}
		results = append(results, action(fmt.Sprintf("command-%d", i), cmd.name, 0, !cmd.enabled, run).Variant(ui.Ghost).Height(28))
	}
	if len(results) == 0 {
		results = append(results, label("commands-empty", "未找到匹配的操作"))
	}
	input := ui.Input("command-query", "搜索操作", e.commandQuery).Placeholder("搜索操作…").OnSubmit(func() {
		if first != nil {
			first()
		}
	})
	return appDialog("commands-dialog", "搜索操作", true, close, append([]*ui.Element{input}, results...)...).Width(380).AutoFocus("command-query")
}

func removePauses(c clip, pauses []cutRange) []clip {
	const margin = 100 * time.Millisecond
	start := c.In
	var kept []clip
	for _, pause := range pauses {
		if pause.EndMS-pause.StartMS < 500 {
			continue
		}
		end := c.In + time.Duration(pause.StartMS)*time.Millisecond + margin
		if end-start >= minimumCut {
			kept = append(kept, clip{Source: c.Source, In: start, Out: end})
		}
		start = c.In + time.Duration(pause.EndMS)*time.Millisecond - margin
	}
	if c.Out-start >= minimumCut {
		kept = append(kept, clip{Source: c.Source, In: start, Out: c.Out})
	}
	if len(kept) == 0 {
		return []clip{c}
	}
	return kept
}

func (e *editor) cutPauses() {
	snapshot, ff := e.project, e.ffmpeg
	e.task("正在检测主轨静音…", func(ctx context.Context) (func(), error) {
		var clips []clip
		for _, c := range snapshot.Clips {
			m := snapshot.Media[c.Source]
			if !m.Audio || m.AudioOnly {
				clips = append(clips, c)
				continue
			}
			out, err := exec.CommandContext(ctx, ff, "-nostdin", "-hide_banner", "-nostats", "-ss", seconds(c.In), "-t", seconds(c.length()), "-i", m.Path, "-map", "0:a:0", "-af", "silencedetect=noise=-35dB:d=0.5", "-f", "null", "-").CombinedOutput()
			if err != nil {
				return nil, fmt.Errorf("无法检测 %s 的静音区间：%w", m.name(), err)
			}
			pauses, _ := parseSignals(string(out), c.length().Milliseconds())
			clips = append(clips, removePauses(c, pauses)...)
		}
		saved := snapshot.start(len(snapshot.Clips)) - (project{Clips: clips}).duration()
		return func() {
			if saved <= 0 {
				e.status = "未检测到超过 0.5 秒的静音"
				return
			}
			previous := e.Clips
			e.Clips = clips
			e.finishEdit(previous, 0)
			e.status = "主轨已缩短 " + timecode(saved) + " · 其他图层位置不变 · 可撤销"
		}, nil
	})
}

func (e *editor) stepFrame(direction int) {
	fps := int64(e.frameRate())
	frame := (e.playhead.Nanoseconds()*fps + int64(time.Second)/2) / int64(time.Second)
	e.seek(time.Duration(frame+int64(direction)) * time.Second / time.Duration(fps))
}

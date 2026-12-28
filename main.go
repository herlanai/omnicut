package main

import (
	"context"
	_ "embed"
	"fmt"
	"image"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/herlanai/omnigo"
	ui "github.com/herlanai/omnigo/omniui/baseui"
)

//go:embed assets/icon.png
var appIcon []byte

const (
	appName          = "omnicut"
	projectExtension = appName
	initialHeight    = 750
)

type editor struct {
	markScroll              ui.ScrollState
	transcriptPage          int
	transcriptFilter        string
	toolsTab                bool
	toolsScroll             ui.ScrollState
	transcriptQuery         *ui.TextBuffer
	generator               *generatorForm
	rangeOnly               bool
	loudness                ui.SelectState
	snapEnabled             bool
	zoom                    float64
	windowStart             time.Duration
	textDraft               *textDraft
	scrubbing               bool
	projectTab, rightHidden bool
	mediaKind               string
	mediaQuery              *ui.TextBuffer
	projectScroll           ui.ScrollState

	titleDraft       *ui.TextBuffer
	overlaySelection int // 1-based, zero selects the main track
	trackDrag        *trackDrag
	assetDrag        *assetDrag
	overlayFrames    []image.Image
	selectedLevel    int
	layerScroll      ui.ScrollState
	ratioMenu        ui.MenuState
	clipMenu         ui.ContextMenuState
	recordOptions    recordingOptions
	recordDialogOpen bool
	recording        *recordingSession
	captionForm      *captionForm
	app              *omnigo.Application
	env              omnigo.WindowEnvironment
	ctx              context.Context

	project
	path, ffmpeg, status         string
	dirty, busy                  bool
	asset, selection             int
	source                       bool
	playhead, sourcePosition     time.Duration
	frame                        image.Image
	frameCancel, audioCancel     context.CancelFunc
	frameRequest                 uint64
	playing                      bool
	playEpoch                    time.Time
	undo, redo                   []timelineState
	filmstrip                    filmstripCache
	libraryWidth, inspectorWidth float64
	dividerDrag                  *dividerDrag
	viewportWidth                float64
	libraryCollapsed             bool
	librarySurface               *ui.Surface
	libraryScroll                ui.ScrollState
	viewportHeight               float64
	preferredTimelineHeight      float64
	exportOpen                   bool
	chat                         chatState
	aiOpen                       bool
	aiPrompt                     *ui.TextBuffer
	config                       aiSettings
	form                         *settingsForm
	historyOpen                  bool
	historyPage                  int
	historyScroll                ui.ScrollState
	aiPlan                       editPlan
	aiMessage                    string
	aiCancel                     context.CancelFunc
	autoEdit                     *autoEditRun
}

func main() {
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-psn_") && !strings.HasPrefix(os.Args[1], "-NS") {
		os.Exit(cliMain(os.Args[1:], os.Stdin, os.Stdout))
	}
	var app *omnigo.Application
	var err error
	app, err = omnigo.New(omnigo.Options{
		Name: appName, Icon: appIcon,
		GoWindow: func(env omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error) {
			ctx, cancel := context.WithCancel(context.Background())
			e := &editor{
				project: newProject(),
				app:     app, env: env, ctx: ctx, ffmpeg: findFFmpeg(), projectTab: true,
				asset: -1, selection: -1, status: "就绪",
			}
			settings, settingsErr := loadAISettings()
			e.config = settings
			if settingsErr != nil {
				e.status = "无法读取 AI 设置：" + settingsErr.Error()
			}
			menuUpdates := e.startStatusMenu()
			var nativeMenu *projectMenu
			var lastMenu statusMenuState
			var themedSurface *ui.Surface
			return omnigo.ContentWindowOptions{
				Title: appName, Width: 1220, Height: initialHeight, MinWidth: 980, MinHeight: 650,
				TitleBarHidden: func() bool { return env.SupportsTitleBar },
				WindowButtons: &omnigo.WindowButtonLayout{
					Left: 18, Top: workspacePadding + (headerHeight-16)/2, Spacing: 20,
				},
				DragRegion: "title-drag",
				View:       e.view,
				BeforeRender: func(s *ui.Surface) error {
					e.librarySurface = s
					state := e.statusMenuState()
					if nativeMenu == nil {
						var err error
						nativeMenu, err = installProjectMenu(state, func(id string) {
							env.RunTask(func() func() { return func() { e.handleMenu(id) } })
						})
						if err != nil {
							return err
						}
					}
					if state != lastMenu {
						nativeMenu.update(state)
						lastMenu = state
						select {
						case <-menuUpdates:
						default:
						}
						menuUpdates <- state
					}
					if bounds, ok := s.Bounds("workspace"); ok {
						e.viewportWidth, e.viewportHeight = bounds.W, bounds.H
					}
					if s == themedSurface {
						return nil
					}
					if err := s.SetTheme(editorTheme()); err != nil {
						return err
					}
					themedSurface = s
					return nil
				},
				Close: func() {
					e.pause()
					if nativeMenu != nil {
						nativeMenu.close()
					}
					cancel()
				},
			}, nil
		},
	})
	if err == nil {
		err = app.RunMain()
	}
	if err != nil {
		log.Fatal(err)
	}
}

func (e *editor) name() string {
	if e.Title != "" {
		return e.Title
	}
	if e.path == "" {
		return "未命名工程"
	}
	return strings.TrimSuffix(filepath.Base(e.path), filepath.Ext(e.path))
}

func (e *editor) task(status string, work func(context.Context) (func(), error)) {
	if e.busy {
		return
	}
	e.pause()
	e.busy = true
	e.status = status
	ctx := e.ctx
	e.env.RunTask(func() func() {
		apply, err := work(ctx)
		return func() {
			e.busy = false
			e.status = "就绪"
			if err != nil {
				e.status = err.Error()
			} else if apply != nil {
				apply()
			}
		}
	})
}

func (e *editor) importMedia() {
	app, dark := e.app, e.env.Dark
	e.task("请选择要导入的素材…", func(ctx context.Context) (func(), error) {
		result, err := app.OpenDialog(ctx, omnigo.FileDialogOptions{
			Parent: "main", ParentDark: dark, Title: "导入素材", ButtonLabel: "导入", Multiple: true,
			Filters: []omnigo.FileFilter{{MIMETypes: []string{"video/*", "audio/*"}, Extensions: append([]string{"mp4", "mov", "m4v", "mkv", "webm", "avi", "mts", "m2ts", "ts", "mpg", "mpeg", "flv", "wmv", "png", "jpg", "jpeg"}, musicExtensions...)}},
		})
		if err != nil || result.Canceled || len(result.Paths) == 0 {
			return nil, err
		}
		return func() { batch := newImportBatch(e.Media, result.Paths); e.importNext(&batch) }, nil
	})
}

type importBatch struct {
	paths                                []string
	processed, added, duplicates, failed int
	firstError                           string
}

func newImportBatch(library []media, paths []string) importBatch {
	var batch importBatch
	seen := make(map[string]bool, len(library))
	for _, m := range library {
		seen[m.Path] = true
	}
	for _, path := range paths {
		if seen[path] {
			batch.duplicates++
			continue
		}
		seen[path] = true
		batch.paths = append(batch.paths, path)
	}
	return batch
}

func (e *editor) importNext(b *importBatch) {
	if b.processed == len(b.paths) {
		e.status = fmt.Sprintf("已导入 %d 个素材", b.added)
		if b.duplicates > 0 {
			e.status += fmt.Sprintf(" · 已跳过 %d 个重复项", b.duplicates)
		}
		if b.failed > 0 {
			e.status += fmt.Sprintf(" · %d 个失败 · %s", b.failed, b.firstError)
		}
		return
	}
	path := b.paths[b.processed]
	ffmpeg := e.ffmpeg
	status := fmt.Sprintf("正在导入 %d/%d · %s", b.processed+1, len(b.paths), filepath.Base(path))
	e.task(status, func(ctx context.Context) (func(), error) {
		m, err := inspect(ctx, ffmpeg, path)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return func() {
			b.processed++
			if err != nil {
				b.failed++
				if b.failed == 1 {
					b.firstError = fmt.Sprintf("%s：%v", filepath.Base(path), err)
				}
			} else {
				e.addImportedMedia(m, b.added == 0)
				b.added++
			}
			e.importNext(b)
		}, nil
	})
}

func (e *editor) save() {
	app, path, snapshot := e.app, e.path, e.project
	defaultPath := e.name() + "." + projectExtension
	e.task("正在保存工程…", func(ctx context.Context) (func(), error) {
		if path == "" {
			result, err := app.SaveDialog(ctx, omnigo.FileDialogOptions{
				Title: "保存 omnicut 工程", DefaultPath: defaultPath,
				Filters: []omnigo.FileFilter{{Extensions: []string{projectExtension}}},
			})
			if err != nil || result.Canceled || len(result.Paths) == 0 {
				return nil, err
			}
			path = result.Paths[0]
		}
		if err := snapshot.save(path); err != nil {
			return nil, err
		}
		return func() { e.path, e.dirty, e.status = path, false, "工程已保存" }, nil
	})
}

func (e *editor) open() {
	app, ffmpeg, dirty := e.app, e.ffmpeg, e.dirty
	e.task("正在打开工程…", func(ctx context.Context) (func(), error) {
		result, err := app.OpenDialog(ctx, omnigo.FileDialogOptions{
			Title: "打开 omnicut 工程", Filters: []omnigo.FileFilter{{Extensions: []string{projectExtension}}},
		})
		if err != nil || result.Canceled || len(result.Paths) == 0 {
			return nil, err
		}
		if dirty {
			confirm, err := app.MessageDialog(ctx, omnigo.MessageDialogOptions{
				Title: "当前工程有未保存的修改", Message: "打开另一个工程会丢弃这些修改。",
				Buttons: []string{"取消", "丢弃并打开"}, DestructiveButtons: []int{1},
			})
			if err != nil || confirm.Response != 1 {
				return nil, err
			}
		}
		path := result.Paths[0]
		p, err := loadProject(ctx, ffmpeg, path)
		if err != nil {
			return nil, err
		}
		return func() {
			e.replaceProject(p, path)
			e.status = "工程已打开"
		}, nil
	})
}

func (e *editor) export(preset exportPreset) {
	options := e.deliveryOptions()
	e.exportOpen = false
	app, ffmpeg, snapshot, dark := e.app, e.ffmpeg, e.project, e.env.Dark
	e.task("正在导出 "+preset.name+"…", func(ctx context.Context) (func(), error) {
		result, err := app.SaveDialog(ctx, omnigo.FileDialogOptions{
			Parent: "main", ParentDark: dark, Title: "导出 " + preset.name, DefaultPath: appName + "." + preset.extension,
			Filters: []omnigo.FileFilter{{Extensions: []string{preset.extension}}},
		})
		if err != nil || result.Canceled || len(result.Paths) == 0 {
			return nil, err
		}
		if err := options.encode(ctx, ffmpeg, result.Paths[0], snapshot, preset); err != nil {
			return nil, err
		}
		return func() { e.status = "已导出 " + preset.name + " · " + filepath.Base(result.Paths[0]) }, nil
	})
}

func (e *editor) addImportedMedia(m media, selectIt bool) {
	e.mediaKind, e.mediaQuery = "", nil
	e.Media = append(e.Media, m)
	e.dirty = true
	if selectIt {
		e.selectMedia(len(e.Media) - 1)
	}
}

func (e *editor) selectMedia(i int) {
	if i < 0 || i >= len(e.Media) {
		return
	}
	e.pause()
	e.overlaySelection = 0
	e.asset, e.selection, e.source = i, -1, true
	e.sourcePosition = 0
	e.frame = e.Media[i].Poster
}

func (e *editor) finishEdit(previous []clip, at time.Duration) {
	e.commitTimeline(timelineState{e.Notes, e.Captions, e.MutedLayers, e.PositionedBase, previous, e.Layers}, at)
}
func (e *editor) commitTimeline(previous timelineState, at time.Duration) {
	e.recordTimeline(previous)
	e.seek(at)
}
func (e *editor) recordTimeline(previous timelineState) {
	if len(e.undo) >= 60 {
		e.undo = e.undo[1:]
	}
	e.undo = append(e.undo, previous)
	e.redo = nil
	e.dirty = true
}

func (e *editor) addMedia(index int) {
	if e.busy {
		return
	}
	if index >= 0 && index < len(e.Media) && e.Media[index].AudioOnly {
		e.addMusic(index, len(e.Layers)+1, e.playhead)
		return
	}
	if e.firstLevel() == 1 && index >= 0 && index < len(e.Media) {
		previous := e.timelineState()
		var at time.Duration
		bottom := e.Layers[0]
		if len(bottom) > 0 {
			at = bottom[len(bottom)-1].end()
		}
		pos, err := e.placeClip(clip{Source: index, Out: e.Media[index].Duration}, 1, at)
		if err != nil {
			e.status = err.Error()
			return
		}
		e.commitTimeline(previous, pos)
		e.selectedLevel, e.overlaySelection, e.selection = 1, len(e.Layers[0]), -1
		return
	}
	previous, at := e.Clips, e.start(len(e.Clips))
	if e.project.appendSource(index) {
		e.finishEdit(previous, at)
	}
}

func (e *editor) split() {
	if e.editUpperLayer(func(p *project, i int, offset time.Duration) (int, bool) { return i + 1, p.split(i, offset) }) {
		return
	}
	i, offset := e.clipAt(e.playhead)
	previous := e.Clips
	if !e.source && e.project.split(i, offset) {
		e.finishEdit(previous, e.playhead)
	}
}

func (e *editor) trim(trimStart bool) {
	if e.editUpperLayer(func(p *project, i int, offset time.Duration) (int, bool) { return i, p.trimAt(i, offset, trimStart) }) {
		return
	}
	index, offset := e.clipAt(e.playhead)
	previous := e.Clips
	if !e.busy && !e.source && e.project.trimAt(index, offset, trimStart) {
		at := e.start(index)
		if !trimStart {
			at += e.Clips[index].length() - 1
		}
		e.finishEdit(previous, at)
	}
}

func (e *editor) duplicate() {
	if e.editUpperLayer(func(p *project, i int, offset time.Duration) (int, bool) { return i + 1, p.duplicateClip(i) }) {
		return
	}
	index, previous := e.selection, e.Clips
	if !e.busy && !e.source && e.project.duplicateClip(index) {
		e.finishEdit(previous, e.start(index+1))
	}
}

func (e *editor) merge() {
	if e.editUpperLayer(func(p *project, i int, offset time.Duration) (int, bool) {
		if i+1 >= len(e.selectedClips()) || e.selectedClips()[i].end() != e.selectedClips()[i+1].Start {
			return i, false
		}
		return i, p.mergeNext(i)
	}) {
		return
	}
	index, previous := e.selection, e.Clips
	if !e.busy && !e.source && e.project.mergeNext(index) {
		e.finishEdit(previous, e.playhead)
	}
}

func (e *editor) remove() {
	if i := e.overlaySelection - 1; i >= 0 && i < len(e.selectedClips()) {
		previous := e.timelineState()
		e.setLayerClips(e.selectedLevel, slices.Delete(slices.Clone(e.selectedClips()), i, i+1))
		e.commitTimeline(previous, e.playhead)
		return
	}
	previous := e.Clips
	if e.project.removeClip(e.selection) {
		e.finishEdit(previous, e.playhead)
	}
}

func (e *editor) move(delta int) {
	if e.editUpperLayer(func(p *project, i int, offset time.Duration) (int, bool) { return i + delta, p.moveClip(i, i+delta) }) {
		return
	}
	previous, to := e.Clips, e.selection+delta
	if e.project.moveClip(e.selection, to) {
		e.finishEdit(previous, e.start(to))
	}
}

func (e *editor) history(from, to *[]timelineState) {
	if len(*from) == 0 {
		return
	}
	last := len(*from) - 1
	*to = append(*to, e.timelineState())
	e.Notes = (*from)[last].notes
	e.Captions = (*from)[last].captions
	e.MutedLayers = (*from)[last].muted
	e.PositionedBase = (*from)[last].positionedBase
	e.Clips, e.Layers = (*from)[last].main, (*from)[last].layers
	(*from)[last] = timelineState{}
	*from = (*from)[:last]
	e.dirty = true
	e.seek(e.playhead)
}

func (e *editor) pause() {
	if e.audioCancel != nil {
		e.audioCancel()
		e.audioCancel = nil
	}
	e.playing = false
	e.frameRequest++
	if e.frameCancel != nil {
		e.frameCancel()
		e.frameCancel = nil
	}
}

func (e *editor) seek(at time.Duration) {
	e.overlaySelection = 0
	e.pause()
	e.source = false
	e.playhead = min(max(0, at), e.duration())
	e.revealTime(e.playhead)
	e.updatePreview(false)
}

// The library monitor and the timeline retain independent play positions.
func (e *editor) monitorPosition() (*time.Duration, time.Duration) {
	if e.source {
		return &e.sourcePosition, e.Media[e.asset].Duration
	}
	return &e.playhead, e.duration()
}

func (e *editor) restartPreview() {
	if !e.source {
		e.seek(0)
		return
	}
	e.selectMedia(e.asset)
}

func (e *editor) togglePlayback() {
	if e.playing {
		e.pause()
		return
	}
	position, length := e.monitorPosition()
	if length <= 0 {
		return
	}
	e.pause()
	if *position >= length {
		*position = 0
	}
	e.overlaySelection = 0
	e.playing = true
	e.playEpoch = time.Now().Add(-*position)
	e.startPreviewAudio(*position)
	e.updatePreview(true)
}

func (e *editor) updatePreview(next bool) {
	var m media
	type layerFrame struct {
		path     string
		position time.Duration
		index    int
	}
	var videos []layerFrame
	var c clip
	var offset time.Duration
	previous := e.asset
	e.overlayFrames = nil
	if e.source {
		c = clip{Source: e.asset, Out: e.Media[e.asset].Duration}
		offset = e.sourcePosition
		m = e.Media[c.Source]
	} else {
		i, local := e.clipAt(e.playhead)
		e.selection = i
		if i >= 0 {
			c, offset = e.Clips[i], local
			e.asset = c.Source
			m = e.Media[c.Source]
		} else {
			e.frame = nil
		}
		at := min(e.playhead, max(0, e.duration()-1))
		for _, l := range e.Layers {
			if i := l.at(at); i >= 0 {
				o := l[i]
				m := e.Media[o.Clip.Source]
				if m.AudioOnly {
					continue
				}
				if !m.Still && m.Path != "" {
					videos = append(videos, layerFrame{m.Path, o.Clip.In + (at - o.Start), len(e.overlayFrames)})
				}
				e.overlayFrames = append(e.overlayFrames, m.Poster)
			}
		}
	}
	if !next || previous != c.Source || m.Still {
		e.frame = m.Poster
	}
	needBase := m.Path != "" && !m.Still && !m.AudioOnly
	needOverlay := len(videos) > 0
	if !next && !needBase && !needOverlay {
		return
	}

	ctx, cancel := context.WithCancel(e.ctx)
	e.frameCancel = cancel
	e.frameRequest++
	request, ffmpeg, epoch := e.frameRequest, e.ffmpeg, e.playEpoch
	position := min(c.In+offset, max(c.In, c.Out-40*time.Millisecond))
	e.env.RunTask(func() func() {
		defer cancel()
		start := time.Now()
		var frame image.Image
		if needBase && ffmpeg != "" {
			frame, _ = videoFrame(ctx, ffmpeg, m.Path, position)
		}
		frames := make([]image.Image, len(videos))
		for j, v := range videos {
			if ffmpeg != "" && ctx.Err() == nil {
				frames[j], _ = videoFrame(ctx, ffmpeg, v.path, v.position)
			}
		}
		if next {
			timer := time.NewTimer(max(0, time.Second/15-time.Since(start)))
			defer timer.Stop()
			select {
			case <-timer.C:
			case <-ctx.Done():
				return nil
			}
		}
		return func() {
			if e.frameRequest != request {
				return
			}
			for j, f := range frames {
				if f != nil {
					e.overlayFrames[videos[j].index] = f
				}
			}
			if frame != nil {
				e.frame = frame
			}
			if next {
				cursor, length := e.monitorPosition()
				*cursor = min(time.Since(epoch), length)
				if *cursor < length {
					e.updatePreview(true)
				} else {
					e.pause()
				}
			}
		}
	})
}

package main

import (
	"context"
	_ "embed"
	"fmt"
	"image"
	"log"
	"path/filepath"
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
	ratioMenu        ui.MenuState
	clipMenu         ui.MenuState
	recordOptions    recordingOptions
	recordDialogOpen bool
	recording        *recordingSession
	captionForm      *captionForm
	app              *omnigo.Application
	env              omnigo.WindowEnvironment
	ctx              context.Context

	project
	path, ffmpeg, status     string
	dirty, busy              bool
	asset, selection         int
	source                   bool
	playhead, sourcePosition time.Duration
	frame                    image.Image
	frameCancel              context.CancelFunc
	frameRequest             uint64
	playing                  bool
	playEpoch                time.Time
	undo, redo               [][]clip
	filmstrip                filmstripCache
	libraryCollapsed         bool
	librarySurface           *ui.Surface
	libraryScroll            ui.ScrollState
	viewportHeight           float64
	exportOpen               bool
	aiOpen                   bool
	aiPrompt                 *ui.TextBuffer
	config                   aiSettings
	form                     *settingsForm
	aiPlan                   editPlan
	aiMessage                string
	aiCancel                 context.CancelFunc
	autoEdit                 *autoEditRun
}

func main() {
	var app *omnigo.Application
	var err error
	app, err = omnigo.New(omnigo.Options{
		Name: appName, Icon: appIcon,
		GoWindow: func(env omnigo.WindowEnvironment) (omnigo.ContentWindowOptions, error) {
			ctx, cancel := context.WithCancel(context.Background())
			e := &editor{
				app: app, env: env, ctx: ctx, ffmpeg: findFFmpeg(),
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
						e.viewportHeight = bounds.H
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
			Filters: []omnigo.FileFilter{{MIMETypes: []string{"video/*"}, Extensions: []string{"mp4", "mov", "m4v", "mkv", "webm", "avi", "mts", "m2ts", "ts", "mpg", "mpeg", "flv", "wmv", "png", "jpg", "jpeg"}}},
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
	e.task("正在保存工程…", func(ctx context.Context) (func(), error) {
		if path == "" {
			result, err := app.SaveDialog(ctx, omnigo.FileDialogOptions{
				Title: "保存 omnicut 工程", DefaultPath: "未命名工程.omnicut",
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
		if err := encode(ctx, ffmpeg, result.Paths[0], snapshot, preset); err != nil {
			return nil, err
		}
		return func() { e.status = "已导出 " + preset.name + " · " + filepath.Base(result.Paths[0]) }, nil
	})
}

func (e *editor) addImportedMedia(m media, selectIt bool) {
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
	e.asset, e.selection, e.source = i, -1, true
	e.sourcePosition = 0
	e.frame = e.Media[i].Poster
}

func (e *editor) finishEdit(previous []clip, at time.Duration) {
	if len(e.undo) >= 60 {
		e.undo = e.undo[1:]
	}
	e.undo = append(e.undo, previous)
	e.redo = nil
	e.dirty = true
	e.seek(at)
}

func (e *editor) addMedia(index int) {
	if e.busy {
		return
	}
	previous, at := e.Clips, e.duration()
	if e.project.appendSource(index) {
		e.finishEdit(previous, at)
	}
}

func (e *editor) split() {
	i, offset := e.clipAt(e.playhead)
	previous := e.Clips
	if !e.source && e.project.split(i, offset) {
		e.finishEdit(previous, e.playhead)
	}
}

func (e *editor) trim(trimStart bool) {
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
	index, previous := e.selection, e.Clips
	if !e.busy && !e.source && e.project.duplicateClip(index) {
		e.finishEdit(previous, e.start(index+1))
	}
}

func (e *editor) merge() {
	index, previous := e.selection, e.Clips
	if !e.busy && !e.source && e.project.mergeNext(index) {
		e.finishEdit(previous, e.playhead)
	}
}

func (e *editor) remove() {
	previous := e.Clips
	if e.project.removeClip(e.selection) {
		e.finishEdit(previous, e.playhead)
	}
}

func (e *editor) move(delta int) {
	previous, to := e.Clips, e.selection+delta
	if e.project.moveClip(e.selection, to) {
		e.finishEdit(previous, e.start(to))
	}
}

func (e *editor) history(from, to *[][]clip) {
	if len(*from) == 0 {
		return
	}
	last := len(*from) - 1
	*to = append(*to, e.Clips)
	e.Clips = (*from)[last]
	(*from)[last] = nil
	*from = (*from)[:last]
	e.dirty = true
	e.seek(e.playhead)
}

func (e *editor) pause() {
	e.playing = false
	e.frameRequest++
	if e.frameCancel != nil {
		e.frameCancel()
		e.frameCancel = nil
	}
}

func (e *editor) seek(at time.Duration) {
	e.pause()
	e.source = false
	e.playhead = min(max(0, at), e.duration())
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
	e.playing = true
	e.playEpoch = time.Now().Add(-*position)
	e.updatePreview(true)
}

func (e *editor) updatePreview(next bool) {
	var c clip
	var offset time.Duration
	previous := e.asset
	if e.source {
		c = clip{Source: e.asset, Out: e.Media[e.asset].Duration}
		offset = e.sourcePosition
	} else {
		index, local := e.clipAt(e.playhead)
		e.selection = index
		if index < 0 {
			e.frame = nil
			return
		}
		c, offset = e.Clips[index], local
		e.asset = c.Source
	}
	m := e.Media[c.Source]
	if !next || previous != c.Source || m.Still {
		e.frame = m.Poster
	}
	if m.Still && !next {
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
		if !m.Still && ffmpeg != "" {
			frame, _ = videoFrame(ctx, ffmpeg, m.Path, position)
		}
		if next {
			timer := time.NewTimer(max(0, 160*time.Millisecond-time.Since(start)))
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
			if frame != nil {
				e.frame = frame
			}
			if next {
				cursor, length := e.monitorPosition()
				*cursor = min(time.Since(epoch), length)
				if *cursor < length {
					e.updatePreview(true)
				} else {
					e.playing = false
				}
			}
		}
	})
}

package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"image"
	"log"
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
	app *omnigo.Application
	env omnigo.WindowEnvironment
	ctx context.Context

	project
	path, ffmpeg, status string
	dirty, busy          bool
	asset, selection     int
	source               bool
	playhead             time.Duration
	frame                image.Image
	frameCancel          context.CancelFunc
	frameRequest         uint64
	playing              bool
	playEpoch            time.Time
	undo, redo           [][]clip
	libraryScroll        ui.ScrollState
	viewportHeight       float64
	exportOpen           bool
	aiOpen               bool
	aiPrompt             *ui.TextBuffer
	aiModel              *ui.TextBuffer
	aiPlan               editPlan
	aiMessage            string
	aiCancel             context.CancelFunc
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
				Close: cancel,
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
	app, ffmpeg := e.app, e.ffmpeg
	existing := make(map[string]bool, len(e.Media))
	for _, m := range e.Media {
		existing[m.Path] = true
	}
	e.task("正在导入素材…", func(ctx context.Context) (func(), error) {
		result, err := app.OpenDialog(ctx, omnigo.FileDialogOptions{
			Title: "导入素材", Multiple: true, Filters: []omnigo.FileFilter{{Extensions: []string{"mp4", "mov", "m4v", "mkv", "webm", "png", "jpg", "jpeg"}}},
		})
		if err != nil || result.Canceled {
			return nil, err
		}
		var imported []media
		var firstError error
		var rejected int
		for _, path := range result.Paths {
			if existing[path] {
				continue
			}
			m, err := inspect(ctx, ffmpeg, path)
			if err != nil {
				rejected++
				if firstError == nil {
					firstError = fmt.Errorf("%s：%w", filepath.Base(path), err)
				}
				continue
			}
			existing[path] = true
			imported = append(imported, m)
		}
		return func() {
			e.status = fmt.Sprintf("已导入 %d 个素材", len(imported))
			if rejected > 0 {
				e.status += fmt.Sprintf(" · %d 个失败 · %v", rejected, firstError)
			}
			if len(imported) > 0 {
				first := len(e.Media)
				e.Media = append(e.Media, imported...)
				e.dirty = true
				e.selectMedia(first)
			}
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
			if err != nil || result.Canceled {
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
		if err != nil || result.Canceled {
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
		doc, err := readProject(path)
		if err != nil {
			return nil, err
		}
		p := project{Clips: doc.Clips}
		for _, source := range doc.Sources {
			m, err := inspect(ctx, ffmpeg, source)
			if err != nil {
				return nil, fmt.Errorf("无法加载 %s：%w", filepath.Base(source), err)
			}
			p.Media = append(p.Media, m)
		}
		for _, c := range p.Clips {
			if c.Out > p.Media[c.Source].Duration {
				return nil, errors.New("素材时长已变更，片段超出素材范围")
			}
		}
		return func() {
			e.project, e.path, e.dirty = p, path, false
			e.asset, e.selection, e.undo, e.redo = -1, -1, nil, nil
			e.seek(0)
			e.status = "工程已打开"
		}, nil
	})
}

func (e *editor) export(preset exportPreset) {
	e.exportOpen = false
	app, ffmpeg, snapshot, dark := e.app, e.ffmpeg, e.project, e.env.Dark
	e.task("正在导出 "+preset.name+" MP4…", func(ctx context.Context) (func(), error) {
		result, err := app.SaveDialog(ctx, omnigo.FileDialogOptions{
			Parent: "main", ParentDark: dark, Title: "导出 " + preset.name + " 视频", DefaultPath: appName + ".mp4",
			Filters: []omnigo.FileFilter{{Extensions: []string{"mp4"}}},
		})
		if err != nil || result.Canceled {
			return nil, err
		}
		if err := encode(ctx, ffmpeg, result.Paths[0], snapshot, preset); err != nil {
			return nil, err
		}
		return func() { e.status = "已导出 " + preset.name + " · " + filepath.Base(result.Paths[0]) }, nil
	})
}

func (e *editor) selectMedia(i int) {
	e.pause()
	e.asset, e.selection, e.source = i, -1, true
	e.frame = e.Media[i].Poster
}

func (e *editor) checkpoint() {
	if len(e.undo) >= 60 {
		e.undo = e.undo[1:]
	}
	e.undo = append(e.undo, slices.Clone(e.Clips))
	e.redo = nil
	e.dirty = true
}

func (e *editor) add() {
	at := e.duration()
	e.checkpoint()
	e.Clips = append(e.Clips, clip{Source: e.asset, Out: e.Media[e.asset].Duration})
	e.seek(at)
}

func (e *editor) split() {
	i, offset := e.clipAt(e.playhead)
	if e.source || i < 0 || offset < 40*time.Millisecond || e.Clips[i].length()-offset < 40*time.Millisecond {
		return
	}
	e.checkpoint()
	e.project.split(i, offset)
	e.seek(e.playhead)
}

func (e *editor) remove() {
	i := e.selection
	e.checkpoint()
	e.Clips = slices.Delete(e.Clips, i, i+1)
	e.seek(min(e.playhead, e.duration()))
}

func (e *editor) move(delta int) {
	i := e.selection
	at := i + delta
	e.checkpoint()
	e.Clips[i], e.Clips[at] = e.Clips[at], e.Clips[i]
	e.seek(e.start(at))
}

func (e *editor) history(from, to *[][]clip) {
	last := len(*from) - 1
	*to = append(*to, slices.Clone(e.Clips))
	e.Clips = (*from)[last]
	*from = (*from)[:last]
	e.dirty = true
	e.seek(min(e.playhead, e.duration()))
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

func (e *editor) togglePlayback() {
	if e.playing {
		e.pause()
		return
	}
	e.pause()
	if e.playhead >= e.duration() {
		e.playhead = 0
	}
	e.source, e.playing = false, true
	e.playEpoch = time.Now().Add(-e.playhead)
	e.updatePreview(true)
}

func (e *editor) updatePreview(next bool) {
	index, offset := e.clipAt(e.playhead)
	e.selection = index
	if index < 0 {
		e.frame = nil
		return
	}
	c := e.Clips[index]
	m := e.Media[c.Source]
	previous := e.asset
	e.asset = c.Source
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
				e.playhead = min(time.Since(epoch), e.duration())
				if e.playhead < e.duration() {
					e.updatePreview(true)
				} else {
					e.playing = false
				}
			}
		}
	})
}

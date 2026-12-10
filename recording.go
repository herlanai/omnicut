package main

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

var cameraShapes = []ui.Option{{ID: "rectangle", Label: "原比例"}, {ID: "circle", Label: "圆形"}, {ID: "square", Label: "正方形"}, {ID: "rounded", Label: "圆角方形"}}

type recordingOptions struct {
	camera, microphone, mouseRay, clickZoom bool
	mode, shape, size                       string
}

type recordingSession struct {
	stop     chan struct{}
	stopping bool
	elapsed  int
	ready    bool
}

var errSelectionCancelled = errors.New("已取消录制范围选择")

func recorderPath() string {
	if path := os.Getenv("OMNICUT_RECORDER"); path != "" {
		return path
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Join(filepath.Dir(exe), "..", "Helpers", "omnicut-recorder")
}

func recordScreen(ctx context.Context, helper, root string, options recordingOptions, stop <-chan struct{}, progress func(int)) (string, error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return "", err
	}
	// Reserve a unique directory. The writer requires a destination that does not yet exist.
	dir, err := os.MkdirTemp(root, "录屏-"+time.Now().Format("20060102-150405")+"-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(dir) // Only removes empty directories after a failed start.
	path := filepath.Join(dir, "录屏-"+time.Now().Format("2006-01-02 15-04-05")+".mp4")
	flag := func(on bool) string {
		if on {
			return "on"
		}
		return "off"
	}
	cmd := exec.Command(helper, path, flag(options.camera), flag(options.microphone), cmp.Or(options.mode, "screen"), cmp.Or(options.shape, "rectangle"), cmp.Or(options.size, "medium"), flag(options.mouseRay), flag(options.clickZoom))
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return "", err
	}
	defer stdin.Close()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	defer stdout.Close()
	var diagnostics limitedOutput
	cmd.Stderr = &diagnostics
	if err = cmd.Start(); err != nil {
		return "", fmt.Errorf("无法启动录屏组件，请使用完整安装包：%w", err)
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-stop:
		case <-ctx.Done():
		case <-done:
			return
		}
		// EOF also lets the helper finalize if the application quits.
		stdin.Close()
		timer := time.NewTimer(30 * time.Second)
		defer timer.Stop()
		select {
		case <-done:
		case <-timer.C:
			_ = cmd.Process.Kill()
		}
	}()
	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "ready" {
			progress(0)
		} else if value, ok := strings.CutPrefix(line, "elapsed "); ok {
			if seconds, err := strconv.Atoi(value); err == nil && seconds > 0 {
				progress(seconds)
			}
		}
	}
	if err = cmd.Wait(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 2 {
			return "", errSelectionCancelled
		}
		message := strings.TrimSpace(diagnostics.buffer.String())
		if message == "" {
			message = err.Error()
		}
		if info, statErr := os.Stat(path); statErr == nil {
			if info.Size() > 0 {
				return path, fmt.Errorf("录屏中断：%s；文件保留在 %s", message, path)
			}
			_ = os.Remove(path)
		}
		return "", fmt.Errorf("录屏未完成：%s", message)
	}
	if err = scanner.Err(); err != nil {
		return path, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.Size() == 0 {
		_ = os.Remove(path)
		return "", errors.New("没有录到画面")
	}
	return path, nil
}

func (e *editor) beginRecording() {
	if e.busy || e.recording != nil {
		return
	}
	var preferenceWarning string
	if o := e.recordOptions; o.camera && o.shape != "" && o.shape != e.config.CameraShape {
		config := e.config
		config.CameraShape = o.shape
		path, err := settingsPath()
		if err == nil {
			err = config.save(path)
		}
		if err != nil {
			preferenceWarning = "（摄像头形状未保存：" + err.Error() + "）"
		} else {
			e.config = config
		}
	}
	e.recordDialogOpen = false
	r := &recordingSession{stop: make(chan struct{})}
	e.recording = r
	options, ffmpeg, dispatch := e.recordOptions, e.ffmpeg, e.env.RunTask
	options.mouseRay = e.config.MouseRay
	options.clickZoom = e.config.ClickZoom
	message := "正在准备屏幕录制…"
	if options.mode == "window" {
		message = "请选择要录制的窗口…"
	} else if options.mode == "region" {
		message = "请在要录制的屏幕上拖动框选区域…"
	}
	e.task(message, func(ctx context.Context) (func(), error) {
		var m media
		home, err := os.UserHomeDir()
		if err == nil {
			var path string
			path, err = recordScreen(ctx, recorderPath(), filepath.Join(home, "Movies", "omnicut"), options, r.stop, func(seconds int) {
				dispatch(func() func() {
					return func() {
						if e.recording == r && !r.stopping {
							r.ready = true
							r.elapsed = max(r.elapsed, seconds)
							e.status = fmt.Sprintf("正在录制 · %02d:%02d", r.elapsed/60, r.elapsed%60)
						}
					}
				})
			})
			if err == nil {
				m, err = inspect(ctx, ffmpeg, path)
				if err != nil {
					err = fmt.Errorf("录屏已保存至 %s，导入失败：%w", path, err)
				}
			}
		}
		return func() {
			e.recording = nil
			if err != nil {
				e.status = err.Error()
				return
			}
			e.addImportedMedia(m, true)
			e.status = "录屏已保存并导入 · " + m.name() + preferenceWarning
		}, nil
	})
}

func (e *editor) recordingButton() *ui.Element {
	if r := e.recording; r != nil {
		text, icon := "取消录制", "circle-stop"
		if r.ready {
			text = fmt.Sprintf("停止 %02d:%02d", r.elapsed/60, r.elapsed%60)
		}
		if r.stopping {
			text, icon = "正在保存", "loader-circle"
		}
		return libraryIcon("record-stop", text, icon, r.stopping, e.stopRecording)
	}
	return libraryIcon("record-screen", "录屏", "monitor-dot", e.busy || e.ffmpeg == "", e.openRecording)
}

func (e *editor) openRecording() {
	e.pause()
	e.recordOptions.shape = cmp.Or(e.config.CameraShape, "rectangle")
	e.recordDialogOpen = true
}
func (e *editor) stopRecording() {
	r := e.recording
	if r != nil && !r.stopping {
		r.stopping = true
		close(r.stop)
		e.status = "正在结束录制…"
	}

}

func (e *editor) recordingDialog() *ui.Element {
	o := &e.recordOptions
	fields := []*ui.Element{
		label("scope-label", "录制范围"),
		ui.Tabs("record-mode", "录制范围", cmp.Or(o.mode, "screen"), []ui.Option{{ID: "screen", Label: "全屏"}, {ID: "window", Label: "窗口"}, {ID: "region", Label: "选定区域"}}, func(v string) { o.mode = v }),
		ui.Checkbox("record-camera", "摄像头画中画（实时预览，可拖动）", o.camera, func(v bool) { o.camera = v }),
	}
	if o.camera {
		fields = append(fields, label("camera-shape-label", "摄像头形状"),
			ui.Tabs("camera-shape", "摄像头形状", cmp.Or(o.shape, "rectangle"), cameraShapes, func(v string) { o.shape = v }),
			label("camera-size-label", "摄像头大小"), ui.Tabs("camera-size", "摄像头大小", cmp.Or(o.size, "medium"), []ui.Option{{ID: "small", Label: "小"}, {ID: "medium", Label: "中"}, {ID: "large", Label: "大"}}, func(v string) { o.size = v }))
	}
	start := "开始录制"
	if o.mode == "window" {
		start = "选择窗口…"
	} else if o.mode == "region" {
		start = "框选区域…"
	}
	fields = append(fields, ui.Checkbox("record-mic", "录制麦克风旁白", o.microphone, func(v bool) { o.microphone = v }), label("record-location", "停止后自动导入媒体库，原片保存到「影片/omnicut」。").Wrap(true), action("record-start", start, 110, false, e.beginRecording))
	return ui.Dialog("record-dialog", "新建录屏", e.recordDialogOpen, func() { e.recordDialogOpen = false }, fields...).Width(440)
}

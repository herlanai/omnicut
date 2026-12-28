package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

// Kokoro v1.1-zh groups female voices before male voices in voices.bin.
var kokoroSpeakers = func() []ui.Option {
	female := []int{1, 2, 3, 4, 5, 6, 7, 8, 17, 18, 19, 21, 22, 23, 24, 26, 27, 28, 32, 36, 38, 39, 40, 42, 43, 44, 46, 47, 48, 49, 51, 59, 60, 67, 70, 71, 72, 73, 74, 75, 76, 77, 78, 79, 83, 84, 85, 86, 87, 88, 90, 92, 93, 94, 99}
	var result []ui.Option
	for _, gender := range []string{"女声", "男声"} {
		for i := 1; i <= 100; i++ {
			if slices.Contains(female, i) == (gender == "女声") {
				result = append(result, ui.Option{ID: strconv.Itoa(len(result) + 3), Label: fmt.Sprintf("%s %03d", gender, i)})
			}
		}
	}
	return result
}()

// Keep the original eight presets together, then page through the remaining voices.
var voicePages = func() [][]ui.Option {
	pages := [][]ui.Option{{}}
	var rest []ui.Option
	for _, o := range kokoroSpeakers {
		if slices.Contains([]string{"3", "4", "6", "10", "80", "81", "82", "83"}, o.ID) {
			pages[0] = append(pages[0], o)
		} else {
			rest = append(rest, o)
		}
	}
	for group := range slices.Chunk(rest, 8) {
		pages = append(pages, group)
	}
	return pages
}()

func (v voiceSettings) description(lang string) string {
	v = v.normalized()
	name := "macOS 系统声音"
	if v.Engine == "qwen3" && v.local(lang) {
		name = "Qwen3 · " + v.Qwen
	} else if v.local(lang) {
		name = "Kokoro · Maple"
		if lang == "zh" {
			for _, s := range kokoroSpeakers {
				if s.ID == strconv.Itoa(v.Speaker) {
					name = "Kokoro · " + s.Label
				}
			}
		}
	}
	return fmt.Sprintf("%s · %.2f×", name, float64(v.Speed)/100)
}

func (e *editor) voiceControls(f *settingsForm) []*ui.Element {
	rows := []*ui.Element{title("voice-title", "配音与文字旁白")}
	var engines []*ui.Element
	for _, item := range []ui.Option{{ID: "system", Label: "系统声音"}, {ID: "kokoro", Label: "Kokoro 82M"}, {ID: "qwen3", Label: "Qwen3-TTS"}} {
		b := action("engine-"+item.ID, item.Label, 0, e.busy, func() { f.voice.Engine = item.ID; f.voice = f.voice.normalized(); f.voiceStatus = "" })
		if f.voice.Engine != item.ID {
			b.Variant(ui.Secondary)
		}
		engines = append(engines, b.Grow(1))
	}
	rows = append(rows, ui.Row("voice-engines", engines...).Gap(6))
	missing := f.voice.Engine == "qwen3" && !qwenInstalled()
	if f.voice.Engine == "qwen3" {
		f.qSpeaker.Value = f.voice.normalized().Qwen
		rows = append(rows, label("qwen-info", "Qwen3-TTS 0.6B · 4 位量化 · 本机 MLX 推理，首次安装需要 uv。").Wrap(true), ui.Select("qwen-speaker", "音色", &f.qSpeaker, qwenSpeakers, func(id string) { f.voice.Qwen = id }).Disabled(e.busy))
		if missing {
			rows = append(rows, action("download-qwen", "安装 Qwen3 · 模型约 1.69 GB", 0, e.busy, func() { e.voiceTask(f, true) }))
		}
	}
	if f.voice.Engine == "kokoro" {
		f.speaker.Value = strconv.Itoa(f.voice.Speaker)
		page := 0
		for i, g := range voicePages {
			for _, o := range g {
				if o.ID == f.speaker.Value {
					page = i
				}
			}
		}
		move := func(delta int) func() {
			return func() {
				f.voice.Speaker, _ = strconv.Atoi(voicePages[(page+delta+len(voicePages))%len(voicePages)][0].ID)
			}
		}
		rows = append(rows, label("voice-info", "100 个中文音色 · 英文使用 Maple，其他语言使用系统声音。").Wrap(true),
			ui.Row("voice-picker", ui.Select("voice-speaker", "中文音色", &f.speaker, voicePages[page], func(v string) { f.voice.Speaker, _ = strconv.Atoi(v) }).Disabled(e.busy).Grow(1),
				action("prev-voices", "‹", 32, e.busy, move(-1)).Variant(ui.Secondary), ui.Row("voice-page-cell", label("voice-page", fmt.Sprintf("%d / %d", page+1, len(voicePages))).Height(32)).
					Width(48).Height(32).BoxLayout(ui.BoxLayout{Justify: ui.BoxCenter}), action("next-voices", "›", 32, e.busy, move(1)).Variant(ui.Secondary)).Gap(6))
		if !f.installed {
			rows = append(rows, action("download-voice", "下载模型 · 147 MB", 0, e.busy, func() { e.voiceTask(f, true) }))
		}
	}
	rows = append(rows, ui.Row("voice-speed-row", label("speed-label", fmt.Sprintf("语速 %.2f×", float64(f.voice.Speed)/100)).Width(85).Height(30),
		ui.Slider("voice-speed", "语速", float64(f.voice.Speed), 70, 140, 5, func(v float64) { f.voice.Speed = int(v) }).Disabled(e.busy).Grow(1)).Height(30),
		ui.Input("voice-sample", "试听文稿", f.sample).Disabled(e.busy))
	if f.voiceCancel != nil {
		rows = append(rows, action("stop-voice", "停止", 0, false, f.voiceCancel).Variant(ui.Secondary))
	} else {
		rows = append(rows, action("preview-voice", "试听中文", 0, e.busy || missing || f.voice.Engine == "kokoro" && !f.installed || strings.TrimSpace(f.sample.String()) == "", func() { e.voiceTask(f, false) }).Variant(ui.Secondary))
	}
	if f.voiceStatus != "" {
		rows = append(rows, label("voice-status", f.voiceStatus).Wrap(true))
	}
	return rows
}

func (e *editor) voiceTask(f *settingsForm, download bool) {
	if e.busy {
		return
	}
	ctx, cancel := context.WithCancel(e.ctx)
	f.voiceCancel = cancel
	v, sample, dispatch := f.voice, shortName(f.sample.String(), 160), e.env.RunTask
	f.voiceStatus = "正在生成试听…"
	if download {
		f.voiceStatus = "正在连接模型仓库…"
		if v.Engine == "qwen3" {
			f.voiceStatus = "正在安装 MLX 并下载 Qwen3，首次安装可能需要几分钟…"
		}
	}
	e.task(f.voiceStatus, func(context.Context) (func(), error) {
		defer cancel()
		var err error
		progress := func(percent int) {
			dispatch(func() func() {
				return func() {
					if e.form != f || f.voiceCancel == nil || ctx.Err() != nil {
						return
					}
					f.voiceStatus = fmt.Sprintf("正在下载模型 · %d%%", percent)
					if percent >= 100 {
						f.voiceStatus = "正在校验并准备模型…"
					}
				}
			})
		}
		if download && v.Engine == "qwen3" {
			err = installQwen(ctx, progress)
		} else if download {
			var dir string
			dir, err = voiceModelDir()
			if err == nil {
				err = installVoice(ctx, dir, progress)
			}
		} else {
			err = previewVoice(ctx, v, sample)
		}
		stopped := ctx.Err() != nil
		return func() {
			if e.form != f {
				return
			}
			f.voiceCancel = nil
			switch {
			case stopped:
				f.voiceStatus = "已停止"
			case err != nil:
				f.voiceStatus = shortName(err.Error(), 100)
			case download:
				if v.Engine == "kokoro" {
					f.installed = true
				}
				f.voiceStatus = "模型已就绪，可离线使用。"
			default:
				f.voiceStatus = "试听结束"
			}
		}, nil
	})
}

func previewVoice(ctx context.Context, v voiceSettings, text string) error {
	dir, err := os.MkdirTemp("", "omnicut-voice-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	speaker := narrator{ctx: ctx, config: v, dir: dir}
	defer speaker.close()
	path, err := speaker.speak(text, "zh")
	if err != nil {
		return err
	}
	return exec.CommandContext(ctx, "/usr/bin/afplay", path).Run()
}

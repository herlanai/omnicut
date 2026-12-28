package main

import (
	"context"
	"fmt"
	"math"
	"os"

	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/plugins/motion/animation"
	"github.com/herlanai/omnigo/omniui/plugins/motion/audio"
	motionexport "github.com/herlanai/omnigo/omniui/plugins/motion/export"
	"github.com/herlanai/omnigo/omniui/plugins/motion/timeline"
)

type generatorForm struct {
	markBars                    bool
	kind, style, language, bars ui.SelectState
	words, bpm, seed            *ui.TextBuffer
	message                     string
	cancel                      context.CancelFunc
}

func (e *editor) openGenerator() {
	e.pause()
	f := &generatorForm{words: ui.NewTextBuffer(""), bpm: ui.NewTextBuffer("96"), seed: ui.NewTextBuffer("13")}
	f.kind.Value, f.style.Value, f.language.Value, f.bars.Value = "music", "3", "zh", "4"
	e.generator = f
}

func (e *editor) generatorDialog() *ui.Element {
	f := e.generator
	if f == nil {
		return appDialog("generator", "生成素材", false, nil)
	}
	close := func() {
		if f.cancel != nil {
			f.cancel()
		}
		e.generator = nil
	}
	choose := func(id, name string, state *ui.SelectState, opts []ui.Option) *ui.Element {
		return ui.Select(id, name, state, opts, func(v string) { state.Value = v; f.message = "" }).Disabled(e.busy)
	}
	items := []*ui.Element{choose("generate-kind", "生成类型", &f.kind, []ui.Option{{ID: "music", Label: "原创配乐 · WAV"}, {ID: "video", Label: "音乐频谱视频 · MP4"}, {ID: "voice", Label: "文字旁白"}})}
	if f.kind.Value == "voice" {
		items = append(items, choose("voice-language", "朗读语言", &f.language, subtitleLanguages), ui.Textarea("voice-script", "旁白文稿", f.words).Disabled(e.busy).Placeholder("输入要朗读的文稿…").Height(106), label("voice-engine", e.config.Voice.description(f.language.Value)))
	} else {
		styles := []ui.Option{{ID: "3", Label: "Lo-Fi"}, {ID: "4", Label: "电影感"}, {ID: "1", Label: "抒情"}, {ID: "2", Label: "舞曲"}, {ID: "5", Label: "放克"}, {ID: "6", Label: "爵士"}, {ID: "0", Label: "琶音"}}
		items = append(items, choose("music-style", "配乐风格", &f.style, styles),
			choose("music-bars", "小节数", &f.bars, []ui.Option{{ID: "2", Label: "2 小节"}, {ID: "4", Label: "4 小节"}, {ID: "8", Label: "8 小节"}, {ID: "16", Label: "16 小节"}}),
			label("tempo-label", "速度（60–180 BPM）"), ui.Input("music-bpm", "速度", f.bpm).Disabled(e.busy),
			label("seed-label", "编曲种子 · 换个数字生成另一版"), ui.Input("music-seed", "编曲种子", f.seed).Disabled(e.busy))
		if bpm, _ := strconv.Atoi(f.bpm.String()); bpm >= 60 && bpm <= 180 {
			bars, _ := strconv.Atoi(f.bars.Value)
			items = append(items, ui.Checkbox("mark-bars", "在每小节第一拍添加时间标记", f.markBars, func(v bool) { f.markBars = v }).Disabled(e.busy), label("generated-duration", fmt.Sprintf("Omni Motion  ·  %.1f 秒  ·  本机生成", float64(bars*240)/float64(bpm))))
		}
	}
	items = append(items, label("generate-note", "文件保存到「影片/omnicut/生成素材」，并从播放头位置开始。").Wrap(true), label("generate-status", f.message).Wrap(true), ui.Row("generate-actions", action("generator-cancel", "取消", 90, false, close).Variant(ui.Secondary), spacer("generator-space"), action("generator-run", "生成并加入时间线", 174, e.busy, e.generateAsset)))
	return appDialog("generator", "生成素材", true, close, items...).Width(430)
}

type generation struct {
	voice                 voiceSettings
	kind, words, language string
	score                 audio.Arrangement
	size                  exportPreset
	fps                   int
}

func (e *editor) generateAsset() {
	f := e.generator
	if f == nil || e.busy {
		return
	}
	g := generation{voice: e.config.Voice, kind: f.kind.Value, words: strings.TrimSpace(f.words.String()), language: f.language.Value, size: export720p.forCanvas(e.canvasRatio()), fps: e.frameRate()}
	if g.kind == "voice" {
		if g.words == "" || len([]rune(g.words)) > 5000 {
			f.message = "请输入 1 到 5000 字旁白"
			return
		}
	} else {
		bpm, err := strconv.Atoi(f.bpm.String())
		seed, seedErr := strconv.ParseUint(f.seed.String(), 10, 64)
		if err != nil || bpm < 60 || bpm > 180 || seedErr != nil {
			f.message = "请输入 60–180 的整数速度和非负整数种子"
			return
		}
		style, _ := strconv.Atoi(f.style.Value)
		bars, _ := strconv.Atoi(f.bars.Value)
		g.score = audio.Arrangement{Style: audio.Style(style), Bars: bars, Tempo: float64(bpm), Seed: seed, Humanize: .12}
	}
	ctx, cancel := context.WithCancel(e.ctx)
	f.cancel = cancel
	f.message = "正在本机生成，可取消…"
	markBars := f.markBars && g.kind != "voice"
	at, ff := e.playhead, e.ffmpeg
	e.task(f.message, func(context.Context) (func(), error) {
		defer cancel()
		home, err := os.UserHomeDir()
		var m media
		if err == nil {
			m, err = g.render(ctx, ff, filepath.Join(home, "Movies", "omnicut", "生成素材"))
		}
		return func() {
			if e.generator != f {
				if err == nil {
					os.Remove(m.Path)
				}
				return
			}
			f.cancel = nil
			if err != nil {
				f.message = err.Error()
				e.status = f.message
				return
			}
			e.generator = nil
			previous := e.timelineState()
			level := len(e.Layers) + 1
			if e.duration() == 0 && len(e.Layers) == 0 {
				level = 0
			}
			index := len(e.Media)
			next := e.project
			next.Media = append(next.Media, m)
			if _, err := next.placeClip(clip{Source: index, Out: m.Duration}, level, at); err != nil {
				e.status = err.Error()
				os.Remove(m.Path)
				return
			}
			if markBars {
				next.Notes = next.Notes.withBars(at, g.score)
			}
			e.project = next
			e.clearMediaFilter()
			e.commitTimeline(previous, at)
			e.layerScroll.Y = 0
			if level > 0 {
				e.selectedLevel, e.selection, e.overlaySelection = level, -1, 1
			}
			e.status = "已加入 " + m.name() + " · 可撤销"
		}, nil
	})
}

func (g generation) render(ctx context.Context, ff, dir string) (media, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return media{}, err
	}
	pattern := map[string]string{"voice": "旁白-*.aiff", "music": "配乐-*.wav", "video": "频谱-*.mp4"}[g.kind]
	if g.kind == "voice" && g.voice.local(g.language) {
		pattern = "旁白-*.wav"
	}
	file, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return media{}, err
	}
	path := file.Name()
	complete := false
	defer func() {
		if !complete {
			os.Remove(path)
		}
	}()
	if err = file.Close(); err != nil {
		return media{}, err
	}
	if g.kind == "voice" {
		work, err := os.MkdirTemp(dir, ".narration-")
		if err != nil {
			return media{}, err
		}
		defer os.RemoveAll(work)
		speaker := narrator{ctx: ctx, dir: work, config: g.voice}
		defer speaker.close()
		generated, err := speaker.speak(g.words, g.language)
		if err != nil {
			return media{}, err
		}
		if err = os.Rename(generated, path); err != nil {
			return media{}, err
		}
	} else {
		score, err := audio.Arrange(g.score)
		if err != nil {
			return media{}, err
		}
		sound, err := audio.Render(ctx, score)
		if err != nil {
			return media{}, err
		}
		if g.kind == "music" {
			err = audio.WAV(ctx, sound, path)
		} else {
			composition := timeline.Composition{Width: g.size.width, Height: g.size.height, FPS: g.fps, Frames: int(math.Ceil(sound.Duration().Seconds() * float64(g.fps))), Sound: sound, Background: rgb(0x091510), Draw: spectrumScene(sound)}
			err = motionexport.Video(ctx, composition, path, motionexport.Options{FFmpeg: ff, Workers: 2})
		}
		if err != nil {
			return media{}, err
		}
	}
	m, err := inspect(ctx, ff, path)
	complete = err == nil
	return m, err
}

func spectrumScene(sound audio.Sound) timeline.DrawFunc {
	return func(p *ui.Painter, f animation.Frame) {
		var spectrum [56]float64
		sound.Spectrum(f.Time, spectrum[:])
		w, h := float64(f.Width), float64(f.Height)
		step := w * .84 / float64(len(spectrum))
		for i, level := range spectrum {
			x := w*.08 + float64(i)*step
			height := 4 + h*.64*math.Min(1, math.Log1p(48*level)/3)
			tint := rgb(0x54e978)
			if i%7 == 0 {
				tint = rgb(0xa8f5b4)
			}
			p.Fill(ui.Rect{X: x, Y: (h - height) / 2, W: step * .68, H: height}, tint, step*.34)
		}
		p.Line(.08*w, .9*h, .92*w, .9*h, 2, border)
		p.Line(.08*w, .9*h, (.08+.84*f.Progress())*w, .9*h, 3, rgb(0xa8f5b4))
	}
}

func (n timelineNotes) withBars(start time.Duration, score audio.Arrangement) timelineNotes {
	marks := slices.Clone(n.Marks)
	for i := 0; i < score.Bars; i++ {
		offset := time.Duration(math.Round(float64(i*240) * float64(time.Second) / score.Tempo))
		marks = append(marks, start+offset)
	}
	slices.Sort(marks)
	n.Marks = slices.Compact(marks)
	return n
}

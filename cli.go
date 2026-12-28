package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	ossignal "os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

type cliJSON map[string]any

var commands = map[string]string{
	"voices":     "list voice IDs and local availability",
	"install":    "--engine kokoro|qwen3",
	"tts":        "[--text TEXT | stdin] [--lang zh] --out FILE.wav|mp3",
	"inspect":    "--input MEDIA|PROJECT",
	"project":    "--out FILE.omnicut [--ratio 16:9] MEDIA ...",
	"transcribe": "--input MEDIA|PROJECT [--lang auto] --out FILE.srt|vtt",
	"export":     "--input MEDIA|PROJECT [--start 0 --end SECONDS] [--height 720|1080] [--subtitles FILE.srt|vtt --lang zh] [--dub] --out FILE.mp4|mp3",
}

func cliMain(args []string, in io.Reader, out io.Writer) int {
	ctx, stop := ossignal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	data, err := runCLI(ctx, args, in)
	result := cliJSON{"ok": err == nil}
	if err != nil {
		result["error"] = err.Error()
	} else {
		result["result"] = data
	}
	if json.NewEncoder(out).Encode(result) != nil || err != nil {
		return 1
	}
	return 0
}

func runCLI(ctx context.Context, args []string, in io.Reader) (any, error) {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		return cliJSON{"version": 1, "commands": commands, "voice_options": "tts/export: [--engine system|kokoro|qwen3] [--voice ID] [--speed 0.70..1.40]", "output": "JSON stdout; exit 0 on success; never overwrites files"}, nil
	}
	cmd := args[0]
	if commands[cmd] == "" {
		return nil, fmt.Errorf("未知命令 %q，请运行 omnicut help", cmd)
	}
	if len(args) == 2 && args[1] == "--help" {
		return commands[cmd], nil
	}
	if cmd == "voices" && len(args) == 1 {
		dir, _ := voiceModelDir()
		return cliJSON{"system": true, "kokoro": cliJSON{"installed": voiceInstalled(dir), "voices": kokoroSpeakers}, "qwen3": cliJSON{"installed": qwenInstalled(), "voices": qwenSpeakers}}, nil
	}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var input, out, engine, id, lang, script, subs, ratio string
	var speed, start, end float64
	var height int
	var dub bool
	if cmd != "install" && cmd != "voices" && cmd != "inspect" {
		fs.StringVar(&out, "out", "", "")
	}
	if cmd == "inspect" || cmd == "export" || cmd == "transcribe" {
		fs.StringVar(&input, "input", "", "")
	}
	if cmd == "install" || cmd == "tts" || cmd == "export" {
		fs.StringVar(&engine, "engine", "", "")
	}
	if cmd == "tts" || cmd == "export" {
		fs.StringVar(&id, "voice", "", "")
		fs.Float64Var(&speed, "speed", 1, "")
		fs.StringVar(&lang, "lang", "zh", "")
	}
	if cmd == "tts" {
		fs.StringVar(&script, "text", "", "")
	}
	if cmd == "transcribe" {
		fs.StringVar(&lang, "lang", "auto", "")
	}
	if cmd == "project" {
		fs.StringVar(&ratio, "ratio", "16:9", "")
	}
	if cmd == "export" {
		fs.StringVar(&subs, "subtitles", "", "")
		fs.IntVar(&height, "height", 1080, "")
		fs.BoolVar(&dub, "dub", false, "")
		fs.Float64Var(&start, "start", 0, "")
		fs.Float64Var(&end, "end", 0, "")
	}
	if err := fs.Parse(args[1:]); err != nil {
		return nil, err
	}
	if cmd != "project" && fs.NArg() != 0 {
		return nil, errors.New("多余的参数")
	}
	if cmd == "install" {
		switch engine {
		case "kokoro":
			dir, err := voiceModelDir()
			if err != nil {
				return nil, err
			}
			return engine, installVoice(ctx, dir, func(int) {})
		case "qwen3":
			return engine, installQwen(ctx, nil)
		}
		return nil, errors.New("请指定 --engine kokoro 或 qwen3")
	}
	if cmd == "voices" {
		return nil, errors.New("voices 不接受参数")
	}
	if lang != "" && !(cmd == "transcribe" && lang == "auto") && qwenLanguages[lang] == "" {
		return nil, errors.New("不支持的语言")
	}
	ff := findFFmpeg()
	if ff == "" {
		return nil, errors.New("找不到 FFmpeg")
	}
	p := newProject()
	if cmd == "project" {
		if fs.NArg() == 0 {
			return nil, errors.New("缺少素材")
		}
		p.CanvasRatio = ratio
		if p.canvasRatio().label != ratio {
			return nil, errors.New("不支持的画幅")
		}
		for _, src := range fs.Args() {
			path, err := filepath.Abs(src)
			if err != nil {
				return nil, err
			}
			m, err := inspect(ctx, ff, path)
			if err != nil {
				return nil, err
			}
			p.Media = append(p.Media, m)
			if !p.appendSource(len(p.Media) - 1) {
				return nil, errors.New("无法添加素材")
			}
		}
	} else if cmd != "tts" {
		if input == "" {
			return nil, errors.New("缺少 --input")
		}
		path, err := filepath.Abs(input)
		if err != nil {
			return nil, err
		}
		if strings.EqualFold(filepath.Ext(path), ".omnicut") {
			p, err = loadProject(ctx, ff, path)
			if err != nil {
				return nil, err
			}
		} else {
			m, err := inspect(ctx, ff, path)
			if err != nil {
				return nil, err
			}
			p.Media = []media{m}
			p.appendSource(0)
			p.CanvasRatio = "16:9"
			if m.Height > m.Width {
				p.CanvasRatio = "9:16"
			}
		}
		if cmd == "inspect" {
			return cliJSON{"duration_ms": p.duration().Milliseconds(), "media": p.Media, "clips": len(p.Clips), "layers": len(p.Layers) + 1 - p.firstLevel(), "captions": len(p.Captions.Cues), "ratio": p.canvasRatio().label}, nil
		}
	}
	ext := strings.ToLower(filepath.Ext(out))
	valid := map[string]string{"tts": ".wav .mp3", "transcribe": ".srt .vtt", "export": ".mp4 .mp3", "project": ".omnicut"}
	if ext == "" || !strings.Contains(" "+valid[cmd]+" ", " "+ext+" ") {
		return nil, fmt.Errorf("请指定 --out，支持 %s", valid[cmd])
	}
	dest, err := filepath.Abs(out)
	if err != nil {
		return nil, err
	}
	if _, err = os.Lstat(dest); !os.IsNotExist(err) {
		return nil, errors.New("目标文件已存在或不可访问")
	}
	dir, err := os.MkdirTemp(filepath.Dir(dest), ".omnicut-cli-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	tmp := filepath.Join(dir, "output"+ext)
	var v voiceSettings
	if cmd == "tts" || cmd == "export" {
		cfg, err := loadAISettings()
		if err != nil {
			return nil, err
		}
		v = cfg.Voice.normalized()
		if engine != "" {
			v.Engine = engine
		}
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "speed" {
				if !(speed >= 0.7 && speed <= 1.4) {
					v.Speed = -1
				} else {
					v.Speed = int(speed*100 + 0.5)
				}
			}
		})
		if id != "" {
			switch v.Engine {
			case "kokoro":
				v.Speaker, err = strconv.Atoi(id)
				if err != nil || v.Speaker < 3 {
					return nil, errors.New("无效的 Kokoro 音色")
				}
			case "qwen3":
				v.Qwen = id
			default:
				return nil, errors.New("系统声音按语言自动选择")
			}
		}
		if err = v.validate(); err != nil {
			return nil, err
		}
	}
	switch cmd {
	case "project":
		err = p.save(tmp)
	case "tts":
		err = cliNarrate(ctx, ff, dir, tmp, script, lang, in, v)
	case "transcribe":
		p.Captions, err = recognizeCaptions(ctx, ff, p, lang)
		if err == nil {
			err = os.WriteFile(tmp, subtitleData(p.Captions, p.timelineCaptions(), ext == ".vtt"), 0600)
		}
	case "export":
		err = cliExport(ctx, ff, tmp, p, cliExportOptions{height: height, start: start, end: end, subs: subs, lang: lang, dub: dub, voice: v})
	}
	if err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if err = os.Link(tmp, dest); err != nil {
		return nil, err
	}
	return cliJSON{"path": dest}, nil
}

func cliNarrate(ctx context.Context, ff, dir, tmp, script, lang string, in io.Reader, v voiceSettings) error {

	if script == "" {
		if f, ok := in.(*os.File); ok {
			if info, e := f.Stat(); e == nil && info.Mode()&os.ModeCharDevice != 0 {
				return errors.New("请传入 --text 或通过 stdin 输入文稿")
			}
		}
		b, e := io.ReadAll(io.LimitReader(in, 65537))
		if e != nil {
			return e
		}
		script = string(b)
	}
	if strings.TrimSpace(script) == "" || len(script) > 65536 || !utf8.ValidString(script) || strings.ContainsRune(script, 0) {
		return errors.New("请输入不超过 64 KiB 的 UTF-8 文稿")
	}
	n := narrator{ctx: ctx, config: v, dir: dir}
	defer n.close()
	file, e := n.speak(script, lang)
	if e != nil {
		return e
	}
	return runFFmpeg(ctx, ff, dir, "-i", file, "-vn", tmp)
}

type cliExportOptions struct {
	height     int
	start, end float64
	subs, lang string
	dub        bool
	voice      voiceSettings
}

func cliExport(ctx context.Context, ff, tmp string, p project, o cliExportOptions) error {
	if o.height != 720 && o.height != 1080 {
		return errors.New("导出高度仅支持 720 或 1080")
	}
	preset := export1080p
	if o.height == 720 {
		preset = export720p
	}
	if filepath.Ext(tmp) == ".mp3" {
		preset = exportMP3
	} else {
		preset = preset.forCanvas(p.canvasRatio())
	}
	d := delivery{voice: o.voice, start: time.Duration(o.start * 1e9), end: p.duration()}
	if o.end != 0 {
		d.end = time.Duration(o.end * 1e9)
	}
	if d.start < 0 || d.end <= d.start || d.end > p.duration() {
		return errors.New("导出时间范围无效")
	}
	if o.subs != "" {
		file, e := os.Open(o.subs)
		if e != nil {
			return e
		}
		defer file.Close()
		b, e := io.ReadAll(io.LimitReader(file, maxProjectSize+1))
		if e != nil {
			return e
		}
		p.Captions, e = p.importedCaptions(b, o.lang)
		if e != nil {
			return e
		}
	}
	if o.dub {
		if len(d.captions(p)) == 0 {
			return errors.New("配音需要字幕")
		}
		p.Captions.Dub = true
	}
	return d.encode(ctx, ff, tmp, p, preset)
}

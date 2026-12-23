package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func subtitleTime(d time.Duration) string {
	ms := d.Milliseconds()
	return fmt.Sprintf("%02d:%02d:%02d,%03d", ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
}

func writeSRT(path string, t captionTrack, lines []timedCaption) error {
	return os.WriteFile(path, subtitleData(t, lines, false), 0600)
}

func systemVoice(list, lang string) (string, error) {
	preferred := map[string]string{"en": "Samantha", "zh": "Tingting", "ja": "Kyoko", "ko": "Yuna", "fr": "Thomas", "de": "Anna", "es": "Mónica"}
	var fallback string
	for _, row := range strings.Split(list, "\n") {
		before, _, _ := strings.Cut(row, "#")
		fields := strings.Fields(before)
		if len(fields) < 2 {
			continue
		}
		locale := fields[len(fields)-1]
		if !strings.HasPrefix(locale, lang+"_") {
			continue
		}
		name := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(before), locale))
		if fallback == "" {
			fallback = name
		}
		if name == preferred[lang] || strings.HasPrefix(name, preferred[lang]+" (") {
			return name, nil
		}
	}
	if fallback != "" {
		return fallback, nil
	}
	return "", fmt.Errorf("缺少 %s 配音，请在 macOS 系统设置中下载该语言的朗读声音", lang)
}

const voiceRate = 24000

func voiceBytes(d time.Duration) int64 {
	return 2 * (int64(d/time.Second)*voiceRate + int64(d%time.Second)*voiceRate/int64(time.Second))
}

// Use sample offsets so quiet gaps and clip boundaries survive both MP3 and MP4 export.
func renderVoice(ctx context.Context, ffmpeg, dir string, p project, lines []timedCaption, length time.Duration) error {
	voices, err := exec.CommandContext(ctx, "/usr/bin/say", "-v", "?").Output()
	if err != nil {
		return err
	}
	out, err := os.Create(filepath.Join(dir, "voice.raw"))
	if err != nil {
		return err
	}
	defer out.Close()
	if err = out.Truncate(voiceBytes(length)); err != nil {
		return err
	}
	for _, line := range lines {
		c := p.Captions.Cues[line.index]
		lang := p.Captions.Target
		if lang == "" {
			lang = c.Language
		}
		voice, err := systemVoice(string(voices), lang)
		if err != nil {
			return err
		}
		text := filepath.Join(dir, "line.txt")
		if err = os.WriteFile(text, []byte(c.display()), 0600); err != nil {
			return err
		}
		cmd := exec.CommandContext(ctx, "/usr/bin/say", "-v", voice, "-o", "line.aiff", "-f", text)
		cmd.Dir = dir
		if err = cmd.Run(); err != nil {
			return fmt.Errorf("生成 %s 配音失败：%w", lang, err)
		}
		if err = runFFmpeg(ctx, ffmpeg, dir, "-y", "-i", "line.aiff", "-ar", "24000", "-ac", "1", "-f", "s16le", "line.raw"); err != nil {
			return err
		}
		size, err := os.Stat(filepath.Join(dir, "line.raw"))
		if err != nil {
			return err
		}
		if size.Size() == 0 {
			return errors.New("系统语音未生成声音，请检查已安装的声音")
		}
		limit := voiceBytes(line.end) - voiceBytes(line.start)
		if limit <= 0 {
			continue
		}
		filename := "line.raw"
		if size.Size() > limit {
			tempo := float64(size.Size()) / float64(limit)
			filters := []string{}
			for tempo > 2 {
				filters = append(filters, "atempo=2")
				tempo /= 2
			}
			filters = append(filters, "atempo="+strconv.FormatFloat(tempo, 'f', 6, 64))
			filename = "fitted.raw"
			if err = runFFmpeg(ctx, ffmpeg, dir, "-y", "-f", "s16le", "-ar", "24000", "-ac", "1", "-i", "line.raw", "-af", strings.Join(filters, ","), "-f", "s16le", filename); err != nil {
				return err
			}
		}
		if _, err = out.Seek(voiceBytes(line.start), io.SeekStart); err != nil {
			return err
		}
		in, err := os.Open(filepath.Join(dir, filename))
		if err != nil {
			return err
		}
		_, err = io.Copy(out, io.LimitReader(in, limit))
		in.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

func (p project) exportStreams(ctx context.Context, ffmpeg, dir string, preset exportPreset, d delivery) ([]string, error) {
	args := []string{"-f", "concat", "-i", "segments.txt"}
	lines := d.captions(p)
	voice := p.Captions.Dub && len(lines) > 0
	next := 1
	if voice {
		if err := renderVoice(ctx, ffmpeg, dir, p, lines, d.end-d.start); err != nil {
			return nil, err
		}
		args = append(args, "-f", "s16le", "-ar", "24000", "-ac", "1", "-i", "voice.raw")
		next++
	}
	video := preset.extension == "mp4"
	if video && len(lines) > 0 {
		if err := writeSRT(filepath.Join(dir, "captions.srt"), p.Captions, lines); err != nil {
			return nil, err
		}
		args = append(args, "-f", "srt", "-i", "captions.srt")
	}
	if video {
		args = append(args, "-map", "0:v:0", "-c:v", "copy")
	}
	normalize := d.loudness == "-14" || d.loudness == "-16" || d.loudness == "-23"
	graph := ""
	if voice {
		graph = "[0:a]volume=0.20[bed];[bed][1:a]amix=inputs=2:duration=first:normalize=0"
	}
	if normalize {
		if voice {
			graph += ","
		} else {
			graph = "[0:a]"
		}
		graph += "loudnorm=I=" + d.loudness + ":TP=-1.5:LRA=11,aresample=48000"
	}
	if graph != "" {
		args = append(args, "-filter_complex", graph+"[mix]", "-map", "[mix]")
	} else {
		args = append(args, "-map", "0:a:0")
	}
	if !video {
		return append(args, "-c:a", "libmp3lame", "-b:a", "192k"), nil
	}
	if graph != "" {
		args = append(args, "-c:a", "aac", "-b:a", "192k")
	} else {
		args = append(args, "-c:a", "copy")
	}
	if len(lines) > 0 {
		lang := p.Captions.Target
		if lang == "" {
			lang = p.Captions.Cues[lines[0].index].Language
		}
		iso := map[string]string{"zh": "zho", "en": "eng", "ja": "jpn", "ko": "kor", "de": "deu", "fr": "fra", "es": "spa"}[lang]
		if iso == "" {
			iso = "und"
		}
		args = append(args, "-map", fmt.Sprintf("%d:s:0", next), "-c:s", "mov_text", "-metadata:s:s:0", "language="+iso, "-disposition:s:0", "default")
	}
	return append(args, "-movflags", "+faststart"), nil
}

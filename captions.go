package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// Cue times are relative to the source so edits and undo keep captions in sync.
type caption struct {
	Source         int
	Start, End     time.Duration
	Language, Text string
	Translation    string `json:",omitempty"`
}

type captionTrack struct {
	Cues   []caption
	Target string `json:",omitempty"`
	Dub    bool   `json:",omitempty"`
}

func (c caption) display() string {
	if c.Translation != "" {
		return c.Translation
	}
	return c.Text
}

func (t captionTrack) validate(media []media) error {
	for i, c := range t.Cues {
		if c.Source < 0 || c.Source >= len(media) || c.Start < 0 || c.End <= c.Start || c.End > media[c.Source].Duration || strings.TrimSpace(c.Text) == "" {
			return fmt.Errorf("字幕 %d 的内容或时间无效", i+1)
		}
		if i > 0 {
			prev := t.Cues[i-1]
			if c.Source < prev.Source || c.Source == prev.Source && c.Start < prev.End {
				return errors.New("工程字幕顺序无效")
			}
		}
	}
	return nil
}

func (t captionTrack) from(source int, at time.Duration) int {
	return sort.Search(len(t.Cues), func(i int) bool { c := t.Cues[i]; return c.Source > source || c.Source == source && c.End > at })
}

type timedCaption struct {
	index      int
	start, end time.Duration
}

func (p project) timelineCaptions() []timedCaption {
	var out []timedCaption
	var at time.Duration
	for n, cl := range p.Clips {
		for i := p.Captions.from(cl.Source, cl.In); i < len(p.Captions.Cues); i++ {
			c := p.Captions.Cues[i]
			if c.Source != cl.Source || c.Start >= cl.Out {
				break
			}
			start, end := at+(max(c.Start, cl.In)-cl.In), at+(min(c.End, cl.Out)-cl.In)
			if n > 0 && len(out) > 0 && out[len(out)-1].index == i && p.Clips[n-1].Out == cl.In && out[len(out)-1].end == start {
				out[len(out)-1].end = end
			} else {
				out = append(out, timedCaption{i, start, end})
			}
		}
		at += cl.length()
	}
	return out
}

func speechPaths() (string, string) {
	exe, _ := os.Executable()
	contents := filepath.Dir(filepath.Dir(exe))
	cli := os.Getenv("OMNICUT_WHISPER")
	if cli == "" {
		cli = filepath.Join(contents, "Helpers", "whisper-cli")
	}
	model := os.Getenv("OMNICUT_WHISPER_MODEL")
	if model == "" {
		model = filepath.Join(contents, "Resources", "ggml-tiny.bin")
	}
	return cli, model
}

func recognizeCaptions(ctx context.Context, ffmpeg string, p project, language string) (captionTrack, error) {
	var ranges []clip
	for _, c := range p.Clips {
		if p.Media[c.Source].Audio {
			ranges = append(ranges, c)
		}
	}
	if len(ranges) == 0 {
		return captionTrack{}, errors.New("时间线上没有可识别的音轨")
	}
	slices.SortFunc(ranges, func(a, b clip) int {
		if a.Source != b.Source {
			return cmp.Compare(a.Source, b.Source)
		}
		return cmp.Compare(a.In, b.In)
	})
	merged := ranges[:0]
	for _, c := range ranges {
		n := len(merged)
		if n > 0 && merged[n-1].Source == c.Source && merged[n-1].Out >= c.In {
			merged[n-1].Out = max(merged[n-1].Out, c.Out)
		} else {
			merged = append(merged, c)
		}
	}
	cli, model := speechPaths()
	dir, err := os.MkdirTemp("", "omnicut-speech-*")
	if err != nil {
		return captionTrack{}, err
	}
	defer os.RemoveAll(dir)
	var track captionTrack
	for _, c := range merged {
		for start := c.In; start < c.Out; {
			end := start + min(5*time.Minute, c.Out-start)
			if err = runFFmpeg(ctx, ffmpeg, dir, "-y", "-ss", seconds(start), "-i", p.Media[c.Source].Path, "-t", seconds(end-start), "-map", "0:a:0", "-ar", "16000", "-ac", "1", "-c:a", "pcm_s16le", "speech.wav"); err != nil {
				return captionTrack{}, err
			}
			cmd := exec.CommandContext(ctx, cli, "-m", model, "-f", "speech.wav", "-l", language, "-oj", "-of", "result", "-ml", "48", "-sow", "-sns", "-nt")
			cmd.Dir = dir
			if err = cmd.Run(); err != nil {
				return captionTrack{}, fmt.Errorf("Whisper 识别失败，请检查程序和多语言模型：%w", err)
			}
			data, err := os.ReadFile(filepath.Join(dir, "result.json"))
			if err != nil {
				return captionTrack{}, err
			}
			var result struct {
				Result        struct{ Language string }
				Transcription []struct {
					Offsets struct{ From, To int64 }
					Text    string
				}
			}
			if err = json.Unmarshal(data, &result); err != nil {
				return captionTrack{}, err
			}
			last := start
			for _, s := range result.Transcription {
				a := max(last, start+time.Duration(s.Offsets.From)*time.Millisecond)
				b := min(end, start+time.Duration(s.Offsets.To)*time.Millisecond)
				text := strings.TrimSpace(s.Text)
				if b > a && text != "" {
					track.Cues = append(track.Cues, caption{Source: c.Source, Start: a, End: b, Language: result.Result.Language, Text: text})
					last = b
				}
			}
			start = end
		}
	}
	if len(track.Cues) == 0 {
		return captionTrack{}, errors.New("没有识别到人声")
	}
	return track, track.validate(p.Media)
}

func (t captionTrack) translated(ctx context.Context, config aiSettings, target string) (captionTrack, error) {
	t.Cues = slices.Clone(t.Cues)
	t.Target = target
	for i := 0; i < len(t.Cues); {
		n := min(20, len(t.Cues)-i)
		texts := make([]string, n)
		for j := range texts {
			texts[j] = t.Cues[i+j].Text
			t.Cues[i+j].Translation = ""
		}
		if target != "" {
			input, err := json.Marshal(texts)
			if err != nil {
				return captionTrack{}, err
			}
			output, err := config.requestJSON(ctx, "Translate each subtitle into "+target+". Preserve order and count. Return one translation per input without commentary.", `{"type":"object","properties":{"translations":{"type":"array","items":{"type":"string"}}},"required":["translations"]}`, input, nil)
			if err != nil {
				return captionTrack{}, err
			}
			var reply struct{ Translations []string }
			if json.Unmarshal([]byte(output), &reply) != nil || len(reply.Translations) != n {
				return captionTrack{}, errors.New("翻译返回的字幕数量不符，请重试")
			}
			for j, line := range reply.Translations {
				line = strings.TrimSpace(line)
				if line == "" {
					return captionTrack{}, errors.New("翻译返回了空字幕")
				}
				t.Cues[i+j].Translation = line
			}
		}
		i += n
	}
	return t, nil
}

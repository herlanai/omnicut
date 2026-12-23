package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/herlanai/omnigo"
	motionmedia "github.com/herlanai/omnigo/omniui/plugins/motion/media"
)

// Translate timeline cues back into source coordinates, including cuts across files.
func (p project) importedCaptions(data []byte, language string) (captionTrack, error) {
	var track captionTrack
	if len(data) > maxProjectSize || !utf8.Valid(data) {
		return track, errors.New("请选择 8 MB 以内的 UTF-8 字幕")
	}
	text := string(data)
	vtt := strings.HasPrefix(strings.TrimPrefix(text, "\ufeff"), "WEBVTT")
	cues, err := motionmedia.ParseCaptions(text)
	if err != nil {
		return track, fmt.Errorf("无法解析字幕：%w", err)
	}
	if language == "auto" {
		language = "zh"
	}
	var start time.Duration
	idx := 0
	for i, line := range cues {
		if i > 0 && line.Start < cues[i-1].End {
			return captionTrack{}, fmt.Errorf("第 %d 条字幕时间重叠或乱序", i+1)
		}
		if vtt {
			line.Text = html.UnescapeString(line.Text)
		}
		for idx < len(p.Clips) && start+p.Clips[idx].length() <= line.Start {
			start += p.Clips[idx].length()
			idx++
		}
		at := start
		for j := idx; j < len(p.Clips) && at < line.End; j++ {
			c := p.Clips[j]
			end := at + c.length()
			cue := caption{Source: c.Source, Start: c.In + (max(at, line.Start) - at), End: c.In + (min(end, line.End) - at), Text: line.Text, Language: language}
			// Rejoin two halves of the same line at a non-destructive split.
			if j > idx && len(track.Cues) > 0 {
				last := &track.Cues[len(track.Cues)-1]
				if last.Source == cue.Source && last.End == cue.Start {
					last.End = cue.End
					at = end
					continue
				}
			}
			track.Cues = append(track.Cues, cue)
			at = end
		}
	}
	if len(track.Cues) == 0 {
		return track, errors.New("主轨范围内没有可导入的字幕")
	}
	slices.SortFunc(track.Cues, func(a, b caption) int {
		if a.Source != b.Source {
			return cmp.Compare(a.Source, b.Source)
		}
		return cmp.Compare(a.Start, b.Start)
	})
	track.Cues = slices.Compact(track.Cues)
	if err := track.validate(p.Media); err != nil {
		return captionTrack{}, fmt.Errorf("重复素材上的字幕存在冲突：%w", err)
	}
	return track, nil
}

func (e *editor) importSubtitles() {
	f := e.captionForm
	if f == nil || e.busy {
		return
	}
	app, dark, p, language := e.app, e.env.Dark, e.project, f.source.Value
	e.task("选择 SRT 或 WebVTT 字幕…", func(ctx context.Context) (func(), error) {
		result, err := app.OpenDialog(ctx, omnigo.FileDialogOptions{Parent: "main", ParentDark: dark, Title: "导入字幕", Filters: []omnigo.FileFilter{{Extensions: []string{"srt", "vtt"}}}})
		if err != nil || result.Canceled || len(result.Paths) == 0 {
			return nil, err
		}
		file, err := os.Open(result.Paths[0])
		if err != nil {
			return nil, err
		}
		defer file.Close()
		data, err := io.ReadAll(io.LimitReader(file, maxProjectSize+1))
		if err != nil {
			return nil, err
		}
		track, err := p.importedCaptions(data, language)
		return func() {
			if e.captionForm != f {
				return
			}
			if err != nil {
				f.message = err.Error()
				return
			}
			e.recordTimeline(e.timelineState())
			e.Captions = track
			e.closeCaptions()
			e.seek(e.playhead)
			e.status = fmt.Sprintf("已导入 %d 条字幕 · 可撤销", len(track.Cues))
		}, nil
	})
}

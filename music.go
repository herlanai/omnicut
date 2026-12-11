package main

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/herlanai/omnigo"
)

var musicExtensions = []string{"mp3", "wav", "m4a", "aac", "flac", "ogg", "opus", "aif", "aiff"}

func (e *editor) toggleMute(level int) {
	if e.busy || level < e.firstLevel() || level > len(e.Layers) {
		return
	}
	previous := e.timelineState()
	muted := make(map[int]bool, len(e.MutedLayers)+1)
	for i, v := range e.MutedLayers {
		if i != level && v {
			muted[i] = true
		}
	}
	if !e.MutedLayers[level] {
		muted[level] = true
	}
	e.MutedLayers = muted
	e.recordTimeline(previous)
	if e.playing && !e.source {
		if e.audioCancel != nil {
			e.audioCancel()
			e.audioCancel = nil
		}
		e.startPreviewAudio(e.playhead)
	}
}

// Keep mute settings attached to surviving tracks, including promotion to the base.
func (p *project) removeMuteLevel(level int) {
	muted := make(map[int]bool)
	for i, v := range p.MutedLayers {
		if i == level {
			continue
		}
		if i > level && level > 0 {
			i--
		}
		muted[i] = v
	}
	p.MutedLayers = muted
}

func (e *editor) chooseMusic(level int) {
	app, dark, ffmpeg, at := e.app, e.env.Dark, e.ffmpeg, e.playhead
	e.task("选择音乐…", func(ctx context.Context) (func(), error) {
		result, err := app.OpenDialog(ctx, omnigo.FileDialogOptions{Parent: "main", ParentDark: dark, Title: "添加音乐", ButtonLabel: "添加", Filters: []omnigo.FileFilter{{Extensions: musicExtensions}}})
		if err != nil || result.Canceled || len(result.Paths) == 0 {
			return nil, err
		}
		m, err := inspect(ctx, ffmpeg, result.Paths[0])
		if err != nil {
			return nil, err
		}
		if !m.AudioOnly {
			return nil, errors.New("请选择音乐文件")
		}
		return func() {
			index := slices.IndexFunc(e.Media, func(item media) bool { return item.Path == m.Path })
			if index < 0 {
				index = len(e.Media)
				e.addImportedMedia(m, false)
			}
			e.addMusic(index, level, at)
		}, nil
	})
}

func (e *editor) addMusic(index, level int, at time.Duration) {
	previous := e.timelineState()
	c := clip{Source: index, Out: e.Media[index].Duration}
	if remaining := e.duration() - at; remaining > 0 {
		c.Out = min(c.Out, remaining)
	}
	// Sequential insertion would shift the picture. Use an independent track instead.
	if level == 0 && at != e.start(len(e.Clips)) {
		level = len(e.Layers) + 1
	}
	if level > 0 && level <= len(e.Layers) {
		for _, o := range e.Layers[level-1] {
			if o.Start < at+c.length() && at < o.end() {
				level = len(e.Layers) + 1
				break
			}
		}
	}
	pos, err := e.placeClip(c, level, at)
	if err != nil {
		e.status = err.Error()
		return
	}
	e.commitTimeline(previous, pos)
	if level > 0 {
		e.selectedLevel, e.selection = level, -1
		e.overlaySelection = e.selectedClips().at(pos) + 1
		if level == len(e.Layers) {
			e.layerScroll.Y = 0
		}
	}
	e.status = fmt.Sprintf("音乐已添加到图层 %d", level+1-e.firstLevel())
}

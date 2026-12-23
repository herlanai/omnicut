package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const maxProjectSize = 8 << 20

type projectFile struct {
	Notes          timelineNotes `json:",omitzero"`
	FPS            int           `json:",omitempty"`
	Title          string        `json:",omitempty"`
	MutedLayers    map[int]bool  `json:",omitempty"`
	PositionedBase bool          `json:",omitempty"`
	Layers         []videoLayer  `json:",omitempty"`
	Overlays       []overlayClip `json:",omitempty"`
	EditRecords    []editRecord  `json:",omitempty"`
	CanvasRatio    string        `json:",omitempty"`
	Captions       *captionTrack `json:",omitempty"`
	Version        int
	Sources        []string
	Clips          []clip
}

func (p project) save(path string) error {
	if err := p.validateTimeline(p.Clips); err != nil {
		return err
	}
	doc := projectFile{Notes: p.Notes, FPS: p.FPS, Title: p.Title, MutedLayers: p.MutedLayers, EditRecords: p.EditRecords, Version: 1, Clips: p.Clips, CanvasRatio: p.CanvasRatio}
	if len(p.Captions.Cues) > 0 {
		if err := p.Captions.validate(p.Media); err != nil {
			return err
		}
		doc.Captions = &p.Captions
		doc.Version = 2
	}
	if len(p.Layers) > 0 {
		if err := p.validateOverlays(); err != nil {
			return err
		}
		doc.Version = 4
		doc.Layers = p.Layers
		doc.PositionedBase = p.firstLevel() == 1
	}
	for _, m := range p.Media {
		doc.Sources = append(doc.Sources, m.Path)
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	if len(data) > maxProjectSize {
		return errors.New("工程文件过大")
	}
	return writeProject(path, data)
}

func writeProject(path string, data []byte) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".omnicut-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func readProject(path string) (projectFile, error) {
	var doc projectFile
	file, err := os.Open(path)
	if err != nil {
		return doc, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxProjectSize+1))
	if err != nil {
		return doc, err
	}
	if len(data) > maxProjectSize {
		return doc, errors.New("工程文件过大")
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return doc, err
	}
	if doc.Version != 1 && doc.Version != 2 && doc.Version != 3 && doc.Version != 4 {
		return doc, fmt.Errorf("不支持工程版本 %d", doc.Version)
	}
	if doc.CanvasRatio != "" && (project{CanvasRatio: doc.CanvasRatio}).canvasRatio().label != doc.CanvasRatio {
		return doc, fmt.Errorf("不支持的工程画幅 %q", doc.CanvasRatio)
	}
	for _, c := range doc.Clips {
		if c.Source < 0 || c.Source >= len(doc.Sources) || c.In < 0 || c.Out <= c.In {
			return doc, errors.New("工程包含无效片段")
		}
	}
	return doc, nil
}

func loadProject(ctx context.Context, ffmpeg, path string) (project, error) {
	doc, err := readProject(path)
	if err != nil {
		return project{}, err
	}
	if doc.Notes.In < 0 || doc.Notes.Out < doc.Notes.In {
		return project{}, errors.New("工程的导出区间无效")
	}
	for i, at := range doc.Notes.Marks {
		if at < 0 || i > 0 && at <= doc.Notes.Marks[i-1] {
			return project{}, errors.New("工程的时间标记无效")
		}
	}
	p := project{Notes: doc.Notes, FPS: doc.FPS, Title: doc.Title, CanvasRatio: doc.CanvasRatio, EditRecords: doc.EditRecords[max(0, len(doc.EditRecords)-maxEditRecords):]}
	for _, source := range doc.Sources {
		m, err := inspect(ctx, ffmpeg, source)
		if err != nil {
			return project{}, fmt.Errorf("无法加载 %s：%w", filepath.Base(source), err)
		}
		p.Media = append(p.Media, m)
	}
	if err := p.replaceTimeline(doc.Clips); err != nil {
		return project{}, err
	}
	if doc.Captions != nil {
		if err := doc.Captions.validate(p.Media); err != nil {
			return project{}, err
		}
		p.Captions = *doc.Captions
	}
	p.MutedLayers = doc.MutedLayers
	p.Layers = doc.Layers
	p.PositionedBase = doc.PositionedBase
	if doc.Version <= 3 && len(doc.Overlays) > 0 {
		p.Layers = []videoLayer{doc.Overlays}
	}
	for level := range p.MutedLayers {
		if level < p.firstLevel() || level > len(p.Layers) {
			return project{}, errors.New("无效的静音图层")
		}
	}
	if err := p.validateOverlays(); err != nil {
		return project{}, err
	}
	return p, nil
}

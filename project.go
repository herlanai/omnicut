package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"time"
)

type media struct {
	Path     string
	Duration time.Duration
	Still    bool
	Audio    bool
	Width    int
	Height   int
	Poster   image.Image `json:"-"`
}

func (m media) name() string { return filepath.Base(m.Path) }

type clip struct {
	Source  int
	In, Out time.Duration
}

func (c clip) length() time.Duration { return c.Out - c.In }

type project struct {
	Media []media
	Clips []clip
}

func (p project) duration() time.Duration {
	var total time.Duration
	for _, c := range p.Clips {
		total += c.length()
	}
	return total
}

func (p project) clipAt(at time.Duration) (int, time.Duration) {
	for i, c := range p.Clips {
		if at < c.length() || i == len(p.Clips)-1 {
			return i, min(at, c.length())
		}
		at -= c.length()
	}
	return -1, 0
}

func (p project) start(index int) time.Duration {
	var at time.Duration
	for _, c := range p.Clips[:index] {
		at += c.length()
	}
	return at
}

func (p *project) split(index int, offset time.Duration) bool {
	if index < 0 {
		return false
	}
	c := p.Clips[index]
	if offset < 40*time.Millisecond || c.length()-offset < 40*time.Millisecond {
		return false
	}
	right := c
	right.In = c.In + offset
	p.Clips[index].Out = right.In
	p.Clips = slices.Insert(p.Clips, index+1, right)
	return true
}

type projectFile struct {
	Version int
	Sources []string
	Clips   []clip
}

func (p project) save(path string) error {
	doc := projectFile{Version: 1, Clips: p.Clips}
	for _, m := range p.Media {
		doc.Sources = append(doc.Sources, m.Path)
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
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
	info, err := os.Stat(path)
	if err != nil {
		return doc, err
	}
	if info.Size() > 8<<20 {
		return doc, errors.New("工程文件过大")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return doc, err
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return doc, err
	}
	if doc.Version != 1 {
		return doc, fmt.Errorf("不支持工程版本 %d", doc.Version)
	}
	for _, c := range doc.Clips {
		if c.Source < 0 || c.Source >= len(doc.Sources) || c.In < 0 || c.Out <= c.In {
			return doc, errors.New("工程包含无效片段")
		}
	}
	return doc, nil
}

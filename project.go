package main

import (
	"errors"
	"fmt"
	"image"
	"math"
	"path/filepath"
	"slices"
	"time"
)

type media struct {
	Path      string
	Duration  time.Duration
	Still     bool
	Audio     bool
	AudioOnly bool
	Width     int
	Height    int
	Poster    image.Image `json:"-"`
}

func (m media) name() string { return filepath.Base(m.Path) }

type clip struct {
	Source  int
	In, Out time.Duration
}

func (c clip) length() time.Duration { return c.Out - c.In }

type aspectRatio struct {
	label         string
	width, height int
}

var canvasRatios = []aspectRatio{
	{"16:9", 16, 9}, {"9:16", 9, 16}, {"3:4", 3, 4}, {"4:3", 4, 3},
	{"1:1", 1, 1},
}

func newProject() project { return project{CanvasRatio: "9:16"} }

// A missing ratio is the landscape canvas used by existing projects.
func (p project) canvasRatio() aspectRatio {
	for _, ratio := range canvasRatios {
		if ratio.label == p.CanvasRatio {
			return ratio
		}
	}
	return canvasRatios[0]
}

type project struct {
	Notes          timelineNotes
	FPS            int
	Title          string
	MutedLayers    map[int]bool
	PositionedBase bool
	Layers         []videoLayer
	EditRecords    []editRecord
	CanvasRatio    string
	Captions       captionTrack
	Media          []media
	Clips          []clip
}

func (p project) duration() time.Duration {
	var total time.Duration
	for _, c := range p.Clips {
		total += c.length()
	}
	for _, l := range p.Layers {
		if n := len(l); n > 0 {
			total = max(total, l[n-1].end())
		}
	}
	return total
}

func (p project) clipAt(at time.Duration) (int, time.Duration) {
	at = max(0, at)
	for i, c := range p.Clips {
		if at < c.length() || (i == len(p.Clips)-1 && at == c.length() && p.start(len(p.Clips)) == p.duration()) {
			return i, min(at, c.length())
		}
		at -= c.length()
	}
	return -1, 0
}

func (p project) start(index int) time.Duration {
	var at time.Duration
	for _, c := range p.Clips[:min(max(index, 0), len(p.Clips))] {
		at += c.length()
	}
	return at
}

const minimumCut = 40 * time.Millisecond

func (p project) canSplit(index int, offset time.Duration) bool {
	return index >= 0 && index < len(p.Clips) && offset >= minimumCut && offset <= p.Clips[index].length()-minimumCut
}

// Edits publish new clip slices so history and background jobs keep stable snapshots.
func (p *project) split(index int, offset time.Duration) bool {
	if !p.canSplit(index, offset) {
		return false
	}
	left := p.Clips[index]
	right := left
	right.In += offset
	left.Out = right.In
	p.Clips = slices.Replace(slices.Clone(p.Clips), index, index+1, left, right)
	return true
}

func (p *project) appendSource(source int) bool {
	if source < 0 || source >= len(p.Media) {
		return false
	}
	length := p.Media[source].Duration
	if length <= 0 || length > math.MaxInt64-p.duration() {
		return false
	}
	p.Clips = append(slices.Clip(p.Clips), clip{Source: source, Out: length})
	return true
}

// Trimming shortens the source range; subsequent clips follow automatically.
func (p *project) trimAt(index int, offset time.Duration, trimStart bool) bool {
	if index < 0 || index >= len(p.Clips) {
		return false
	}
	c := p.Clips[index]
	if offset <= 0 || offset >= c.length() {
		return false
	}
	cut := c.In + offset
	if trimStart {
		c.In = cut
	} else {
		c.Out = cut
	}
	if c.length() < minimumCut {
		return false
	}
	p.Clips = slices.Clone(p.Clips)
	p.Clips[index] = c
	return true
}

func (p *project) duplicateClip(index int) bool {
	if index < 0 || index >= len(p.Clips) {
		return false
	}
	c := p.Clips[index]
	if c.length() > math.MaxInt64-p.duration() {
		return false
	}
	p.Clips = slices.Insert(slices.Clip(p.Clips), index+1, c)
	return true
}

func (p project) canMergeNext(index int) bool {
	if index < 0 || index >= len(p.Clips)-1 {
		return false
	}
	a, b := p.Clips[index], p.Clips[index+1]
	return a.Source == b.Source && a.Out == b.In
}

func (p *project) mergeNext(index int) bool {
	if !p.canMergeNext(index) {
		return false
	}
	next := slices.Clone(p.Clips)
	next[index].Out = next[index+1].Out
	p.Clips = slices.Delete(next, index+1, index+2)
	return true
}

func (p *project) removeClip(index int) bool {
	if index < 0 || index >= len(p.Clips) {
		return false
	}
	p.Clips = slices.Delete(slices.Clone(p.Clips), index, index+1)
	return true
}

func (p *project) moveClip(from, to int) bool {
	if from < 0 || from >= len(p.Clips) || to < 0 || to >= len(p.Clips) || from == to {
		return false
	}
	next := slices.Clone(p.Clips)
	moved := next[from]
	if from < to {
		copy(next[from:to], next[from+1:to+1])
	} else {
		copy(next[to+1:from+1], next[to:from])
	}
	next[to] = moved
	p.Clips = next
	return true
}

func (p project) validateTimeline(clips []clip) error {
	var total time.Duration
	for i, c := range clips {
		if c.Source < 0 || c.Source >= len(p.Media) || c.In < 0 || c.Out <= c.In || c.Out > p.Media[c.Source].Duration {
			return fmt.Errorf("片段 %d 的素材引用或入出点无效", i+1)
		}
		if c.length() > math.MaxInt64-total {
			return errors.New("时间线总时长超出范围")
		}
		total += c.length()
	}
	return nil
}

func (p *project) replaceTimeline(clips []clip) error {
	if err := p.validateTimeline(clips); err != nil {
		return err
	}
	p.Clips = slices.Clone(clips)
	return nil
}

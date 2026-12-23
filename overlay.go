package main

import (
	"errors"
	"math"
	"slices"
	"sort"
	"time"
)

type overlayClip struct {
	Clip  clip
	Start time.Duration
}

func (o overlayClip) end() time.Duration { return o.Start + o.Clip.length() }

type timelineState struct {
	notes          timelineNotes
	captions       captionTrack
	muted          map[int]bool
	positionedBase bool
	main           []clip
	layers         []videoLayer
}

func (p project) timelineState() timelineState {
	return timelineState{p.Notes, p.Captions, p.MutedLayers, p.PositionedBase, p.Clips, p.Layers}
}

type videoLayer []overlayClip

func (l videoLayer) at(at time.Duration) int {
	i := sort.Search(len(l), func(i int) bool { return l[i].end() > at })
	if i < len(l) && l[i].Start <= at {
		return i
	}
	return -1
}
func (p project) validateOverlays() error {
	for _, l := range p.Layers {
		var end time.Duration
		for _, o := range l {
			if err := p.validateTimeline([]clip{o.Clip}); err != nil {
				return err
			}
			if o.Start < end || o.Start > math.MaxInt64-o.Clip.length() {
				return errors.New("同层片段的时间超界或重叠")
			}
			end = o.end()
		}
	}
	return nil
}

// Transfer the source range intact. Main-track edits ripple, overlay positions are absolute.
func (p *project) dropClip(fromLayer, index, toLayer int, at time.Duration) (time.Duration, error) {
	next := *p
	var c clip
	if fromLayer > 0 {
		if fromLayer > len(p.Layers) {
			return 0, errors.New("找不到图层")
		}
		l := p.Layers[fromLayer-1]
		if index < 0 || index >= len(l) {
			return 0, errors.New("找不到图层中的片段")
		}
		c = l[index].Clip
		next.Layers = slices.Clone(p.Layers)
		next.Layers[fromLayer-1] = slices.Delete(slices.Clone(l), index, index+1)
	} else {
		if index < 0 || index >= len(p.Clips) {
			return 0, errors.New("找不到图层 1 的片段")
		}
		c = p.Clips[index]
		next.removeClip(index)
	}
	position, err := next.placeClip(c, toLayer, at)
	if err == nil {
		p.Clips, p.Layers = next.Clips, next.Layers
	}
	return position, err
}

func (p *project) placeClip(c clip, toLayer int, at time.Duration) (time.Duration, error) {
	next := *p
	if toLayer < 0 || toLayer > len(next.Layers)+1 {
		return 0, errors.New("找不到图层")
	}
	if toLayer > 0 {
		next.Layers = slices.Clone(next.Layers)
		if toLayer > len(next.Layers) {
			next.Layers = append(next.Layers, nil)
		}
		l := next.Layers[toLayer-1]
		at = max(0, at)
		pos := sort.Search(len(l), func(i int) bool { return l[i].Start >= at })
		next.Layers[toLayer-1] = slices.Insert(slices.Clip(l), pos, overlayClip{c, at})
		if err := next.validateOverlays(); err != nil {
			return 0, err
		}
	} else {
		i := 0
		var start time.Duration
		for ; i < len(next.Clips); i++ {
			length := next.Clips[i].length()
			if at < start+length/2 {
				break
			}
			start += length
		}
		next.Clips = slices.Insert(slices.Clip(next.Clips), i, c)
		if err := next.validateTimeline(next.Clips); err != nil {
			return 0, err
		}
		at = start
	}
	p.Clips, p.Layers = next.Clips, next.Layers
	return at, nil
}

func (e *editor) selectedClips() videoLayer {
	if e.selectedLevel < 1 || e.selectedLevel > len(e.Layers) {
		return nil
	}
	return e.Layers[e.selectedLevel-1]
}
func (e *editor) setLayerClips(level int, clips videoLayer) {
	e.Layers = slices.Clone(e.Layers)
	e.Layers[level-1] = clips
}
func (e *editor) addLayer() {
	if e.busy {
		return
	}
	previous := e.timelineState()
	e.Layers = append(slices.Clip(e.Layers), nil)
	e.layerScroll.Y = 0
	e.commitTimeline(previous, e.playhead)
}

// A promoted bottom layer retains absolute positions when it contains gaps.
func (p project) firstLevel() int {
	if p.PositionedBase && len(p.Clips) == 0 && len(p.Layers) > 0 {
		return 1
	}
	return 0
}

func (e *editor) deleteLayer(level int) {
	if e.busy || level < e.firstLevel() || level > len(e.Layers) {
		return
	}
	previous := e.timelineState()
	if level == 0 {
		if len(e.Layers) == 0 && len(e.Clips) == 0 {
			return
		}
		e.Clips = nil
		e.removeMuteLevel(0)
		e.PositionedBase = len(e.Layers) > 0
	} else {
		e.removeMuteLevel(level)
		e.Layers = slices.Delete(slices.Clone(e.Layers), level-1, level)
	}
	if e.PositionedBase && len(e.Clips) == 0 && len(e.Layers) > 0 {
		// Contiguous clips can use the ordinary sequential editing controls.
		var pos time.Duration
		var clips []clip
		for _, o := range e.Layers[0] {
			if o.Start != pos {
				break
			}
			clips = append(clips, o.Clip)
			pos = o.end()
		}
		if len(clips) == len(e.Layers[0]) {
			e.Clips = clips
			bottomMuted := e.MutedLayers[1]
			e.removeMuteLevel(1)
			if bottomMuted {
				e.MutedLayers[0] = true
			}
			e.Layers = slices.Delete(slices.Clone(e.Layers), 0, 1)
			e.PositionedBase = false
		}
	}
	if len(e.Layers) == 0 {
		e.PositionedBase = false
	}
	e.selectedLevel = 0
	e.trackDrag = nil
	e.commitTimeline(previous, e.playhead)
}

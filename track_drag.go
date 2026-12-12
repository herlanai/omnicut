package main

import (
	"fmt"
	"math"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

const (
	trackInset         = 10
	mainTrackHeight    = 60
	overlayTrackHeight = mainTrackHeight
)

type trackDrag struct {
	dropAt time.Duration
	index  int
	scrub  bool
	target int
	offset time.Duration
	x      float64
}

func trackTime(r ui.Rect, x float64, total time.Duration) time.Duration {
	width := r.W - 2*trackInset
	if width <= 0 {
		return 0
	}
	fraction := min(1, max(0, (x-r.X-trackInset)/width))
	at := total
	if fraction < 1 {
		at = time.Duration(fraction * float64(total))
	}
	return at
}

func (e *editor) trackPointer(level int) func(ui.PointerEvent, ui.Rect) {
	return func(ev ui.PointerEvent, r ui.Rect) {
		width := r.W - 2*trackInset
		total := e.duration()
		if width <= 0 || total == 0 {
			return
		}
		w := e.windowFor(total)
		at := w.at(r, ev.X)
		switch ev.Kind {
		case "down":
			i, offset := e.clipAt(at)
			head := w.x(r, e.playhead)
			scrub := !e.source && math.Abs(ev.X-head) <= 5
			if level > 0 {
				i = e.Layers[level-1].at(at)
				if i >= 0 {
					offset = at - e.Layers[level-1][i].Start
				}
			}
			e.trackDrag = &trackDrag{target: -1, index: i, scrub: scrub || i < 0, offset: offset, x: ev.X}
			e.seek(at)
			if level > 0 && i >= 0 {
				e.selectedLevel = level
				e.overlaySelection = i + 1
				e.selection = -1
			}
		case "cancel":
			e.trackDrag = nil
		case "move", "up":
			d := e.trackDrag
			if d == nil {
				return
			}
			if ev.Kind == "up" {
				defer func() { e.trackDrag = nil }()
			}
			if d.scrub {
				if at != e.playhead {
					e.seek(at)
				}
				return
			}
			to, _ := e.layerTarget(ev.X, ev.Y)
			cross := to >= 0 && to != level
			d.target = -1
			if cross {
				d.target = to
			}
			d.dropAt = max(0, at-d.offset)
			if to > 0 && d.index >= 0 {
				var length time.Duration
				if level == 0 {
					length = e.Clips[d.index].length()
				} else {
					length = e.Layers[level-1][d.index].Clip.length()
				}
				d.dropAt = e.snapStart(r, d.dropAt, length, level, d.index)
			}
			if ev.Kind == "move" {
				if level == 0 && !cross && r.Contains(ev.X, ev.Y) && at != e.playhead {
					e.seek(at)
				}
				return
			}
			if to < 0 || !cross && (level == 0 || !r.Contains(ev.X, ev.Y) || math.Abs(ev.X-d.x) < 3) {
				return
			}
			start := at
			if to > 0 {
				start = d.dropAt
			}
			previous := e.timelineState()
			position, err := e.dropClip(level, d.index, to, start)
			if err != nil {
				e.status = err.Error()
				return
			}
			e.commitTimeline(previous, position)
			if to > 0 {
				e.selectedLevel = to
				e.overlaySelection = e.selectedClips().at(position) + 1
				if to == len(e.Layers) {
					e.layerScroll.Y = 0
				}
				e.selection = -1
			}
		}
	}
}

type assetDrag struct {
	source  int
	x, y    float64
	showAdd bool
}

func (e *editor) assetPointer(index int, showAdd bool) func(ui.PointerEvent, ui.Rect) {
	return func(ev ui.PointerEvent, r ui.Rect) {
		switch ev.Kind {
		case "down":
			e.assetDrag = &assetDrag{index, ev.X, ev.Y, showAdd}
		case "cancel":
			e.assetDrag = nil
		case "up":
			d := e.assetDrag
			e.assetDrag = nil
			if d == nil || d.source != index || e.busy {
				return
			}
			if math.Hypot(ev.X-d.x, ev.Y-d.y) < 4 && r.Contains(ev.X, ev.Y) {
				e.selectMedia(index)
				return
			}
			if e.librarySurface == nil {
				return
			}
			level, target := e.layerTarget(ev.X, ev.Y)
			if level >= 0 {
				at := e.windowFor(e.duration()).at(target, ev.X)
				if level > 0 {
					at = e.snapStart(target, at, e.Media[index].Duration, -1, -1)
				}
				if e.Media[index].AudioOnly {
					e.addMusic(index, level, at)
					return
				}
				previous := e.timelineState()
				at, err := e.placeClip(clip{Source: index, Out: e.Media[index].Duration}, level, at)
				if err != nil {
					e.status = err.Error()
					return
				}
				e.commitTimeline(previous, at)
				if level > 0 {
					e.selectedLevel = level
					if level == len(e.Layers) {
						e.layerScroll.Y = 0
					}
					e.overlaySelection = e.selectedClips().at(at) + 1
					e.selection = -1
				}
				return
			}
		}
	}
}

func layerID(level int) string {
	if level == 0 {
		return "track-clips"
	}
	return fmt.Sprintf("layer-%d-clips", level+1)
}
func (e *editor) layerTarget(x, y float64) (int, ui.Rect) {
	s := e.librarySurface
	if s == nil {
		return -1, ui.Rect{}
	}
	if drop, ok := s.Bounds("new-layer-drop"); ok && drop.Contains(x, y) {
		if first, ok := s.Bounds(layerID(len(e.Layers))); ok {
			drop.X, drop.W = first.X, first.W
		}
		return len(e.Layers) + 1, drop
	}
	if list, ok := s.Bounds("video-layers"); ok && list.Contains(x, y) {
		for i := len(e.Layers); i >= 0; i-- {
			if r, ok := s.Bounds(layerID(i)); ok && r.Contains(x, y) {
				return i, r
			}
		}
	}
	return -1, ui.Rect{}
}

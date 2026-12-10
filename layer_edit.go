package main

import (
	"slices"
	"time"
)

// Apply the same clip tools to the positioned layer, retaining gaps between edits.
func (e *editor) editUpperLayer(change func(*project, int, time.Duration) (int, bool)) bool {
	i := e.overlaySelection - 1
	if i < 0 || i >= len(e.selectedClips()) {
		return false
	}
	if e.busy || e.source {
		return true
	}
	p := project{Media: e.Media}
	var gaps []time.Duration
	var end time.Duration
	for _, o := range e.selectedClips() {
		p.Clips = append(p.Clips, o.Clip)
		gaps = append(gaps, o.Start-end)
		end = o.end()
	}
	selected, ok := change(&p, i, e.playhead-e.selectedClips()[i].Start)
	if !ok {
		return true
	}
	switch len(p.Clips) - len(gaps) {
	case 1:
		gaps = slices.Insert(gaps, i+1, 0)
	case -1:
		gaps = slices.Delete(gaps, i+1, i+2)
	}
	end = 0
	var clips videoLayer
	for j, c := range p.Clips {
		start := end + gaps[j]
		clips = append(clips, overlayClip{c, start})
		end = clips[j].end()
	}
	p.Layers = []videoLayer{clips}
	if err := p.validateOverlays(); err != nil {
		e.status = err.Error()
		return true
	}
	previous := e.timelineState()
	e.setLayerClips(e.selectedLevel, clips)
	e.commitTimeline(previous, e.selectedClips()[selected].Start)
	e.overlaySelection, e.selection = selected+1, -1
	return true
}

func (e *editor) selectAdjacent(delta int) {
	if i := e.overlaySelection - 1; i >= 0 {
		next := i + delta
		if next >= 0 && next < len(e.selectedClips()) {
			e.seek(e.selectedClips()[next].Start)
			e.overlaySelection, e.selection = next+1, -1
		}
		return
	}
	e.seek(e.start(e.selection + delta))
}

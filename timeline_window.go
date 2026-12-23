package main

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"math"
	"time"
)

const maxZoom = 6

// All tracks, ruler and pointer gestures use the same visible interval.
type timeWindow struct{ start, span time.Duration }

func (e *editor) windowFor(total time.Duration) timeWindow {
	if total <= 0 {
		total = 10 * time.Second
	}
	span := max(time.Nanosecond, time.Duration(float64(total)/math.Exp2(e.zoom)))
	start := min(max(0, e.windowStart), total-span)
	return timeWindow{start, span}
}
func (e *editor) zoomTo(level float64) {
	total := e.duration()
	old := e.windowFor(total)
	anchor := e.playhead
	if anchor < old.start || anchor > old.start+old.span {
		anchor = old.start + old.span/2
	}
	e.zoom = min(float64(maxZoom), max(0, level))
	span := e.windowFor(total).span
	e.windowStart = anchor - time.Duration(float64(span)*float64(anchor-old.start)/float64(old.span))
	e.windowStart = e.windowFor(total).start
}
func (e *editor) revealTime(at time.Duration) {
	w := e.windowFor(e.duration())
	if at < w.start || at > w.start+w.span {
		e.windowStart = at - w.span/2
	}
	e.windowStart = e.windowFor(e.duration()).start
}
func (w timeWindow) at(r ui.Rect, x float64) time.Duration { return w.start + trackTime(r, x, w.span) }
func (w timeWindow) x(r ui.Rect, at time.Duration) float64 {
	return r.X + trackInset + max(0, r.W-2*trackInset)*float64(at-w.start)/float64(w.span)
}
func (w timeWindow) head(p *ui.Painter, r ui.Rect, at time.Duration) {
	if at < w.start || at > w.start+w.span {
		return
	}
	x := w.x(r, at)
	p.Line(x, r.Y, x, r.Y+r.H, 2, playheadColor)
}
func (w timeWindow) visible(r ui.Rect, start, end time.Duration) (ui.Rect, bool) {
	a, b := max(w.start, start), min(w.start+w.span, end)
	if b <= a {
		return ui.Rect{}, false
	}
	x := w.x(r, a)
	return ui.Rect{X: x, Y: r.Y + 2, W: max(1, w.x(r, b)-x-2), H: r.H - 4}, true
}
func (w timeWindow) clipBox(r ui.Rect, start time.Duration, c clip) (ui.Rect, clip, bool) {
	end := start + c.length()
	box, ok := w.visible(r, start, end)
	if ok {
		c.In += max(0, w.start-start)
		c.Out -= max(0, end-(w.start+w.span))
	}
	return box, c, ok
}
func (e *editor) timeRuler(w timeWindow, total time.Duration) *ui.Element {
	ticks := ui.Canvas("ruler", "时间刻度", func(p *ui.Painter, r ui.Rect) {
		if e.Notes.valid(total) {
			if box, ok := w.visible(r, e.Notes.In, e.Notes.Out); ok {
				p.Fill(ui.Rect{X: box.X, Y: r.Y + r.H - 4, W: box.W, H: 4}, accent, 1)
			}
		}
		for _, at := range e.Notes.Marks {
			if at >= w.start && at <= w.start+w.span && at <= total {
				x := w.x(r, at)
				p.Fill(ui.Rect{X: x - 3, Y: r.Y + 17, W: 6, H: 9}, rgb(0xffbf56), 2)
			}
		}
		step := time.Millisecond
		for n := 0; float64(w.span)/float64(step) > max(1, r.W/100); n++ {
			if n%3 == 1 {
				step = step / 2 * 5
			} else {
				step *= 2
			}
		}
		minor := max(time.Microsecond, step/5)
		for at := w.start - w.start%minor; at <= w.start+w.span; at += minor {
			if at < w.start {
				continue
			}
			x := w.x(r, at)
			if at%step == 0 {
				head := w.x(r, e.playhead)
				if x+80 < r.X+r.W && (total == 0 || e.source || head < r.X+trackInset || head > r.X+r.W-trackInset || x+78 < head-40 || x > head+40) {
					p.StyledText(x+2, r.Y+13, timecode(at), ui.TextSpan{}, 11, muted)
				}
				p.Line(x, r.Y+17, x, r.Y+r.H, 1, muted)
			} else {
				p.Line(x, r.Y+22, x, r.Y+r.H, 1, border)
			}
		}
		if total > 0 && !e.source && e.playhead >= w.start && e.playhead <= w.start+w.span {
			x := w.x(r, e.playhead)
			left := min(max(r.X, x-40), r.X+r.W-80)
			p.Fill(ui.Rect{X: left, Y: r.Y, W: 80, H: 19}, playheadColor, 5)
			p.StyledText(left+8, r.Y+14, timecode(e.playhead), ui.TextSpan{}, 12, panel)
			p.Line(x, r.Y+19, x, r.Y+r.H, 2, playheadColor)
		}
	}).Height(28).Grow(1)
	if !e.busy && total > 0 {
		ticks.OnPointer(func(ev ui.PointerEvent, r ui.Rect) {
			if ev.Kind == "down" || ev.Kind == "move" && e.scrubbing {
				e.scrubbing = true
				e.seek(w.at(r, ev.X))
			}
			if ev.Kind == "up" || ev.Kind == "cancel" {
				e.scrubbing = false
			}
		})
	}
	return ticks
}

// Snap in screen space so the tolerance stays constant at every zoom level.
func (e *editor) snapStart(r ui.Rect, at, length time.Duration, from, index int) time.Duration {
	if !e.snapEnabled || r.W <= 2*trackInset {
		return at
	}
	tolerance := time.Duration(7 * float64(e.windowFor(e.duration()).span) / (r.W - 2*trackInset))
	best := at
	consider := func(edge time.Duration) {
		for _, start := range []time.Duration{edge, edge - length} {
			if start >= 0 && (start-at).Abs() < tolerance {
				best = start
				tolerance = (start - at).Abs()
			}
		}
	}
	consider(0)
	total := e.duration()
	for _, mark := range e.Notes.Marks {
		if mark <= total {
			consider(mark)
		}
	}
	pos := time.Duration(0)
	for _, c := range e.Clips {
		pos += c.length()
		consider(pos)
	}
	for level, l := range e.Layers {
		for i, o := range l {
			if from != level+1 || index != i {
				consider(o.Start)
				consider(o.end())
			}
		}
	}
	return best
}

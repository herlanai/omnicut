package main

import (
	"context"
	"image"
	"math"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
	"github.com/herlanai/omnigo/omniui/icon/lucide"
)

type stripKey struct {
	path    string
	in, out time.Duration
	count   int
}

type stripEntry struct {
	frames  []image.Image
	visible bool
}

type filmstripCache struct {
	entries map[stripKey]*stripEntry
	loading *stripEntry
	cancel  context.CancelFunc
}

func (cache *filmstripCache) reset() {
	if cache.cancel != nil {
		cache.cancel()
	}
	*cache = filmstripCache{}
}

// Keep only strips used in this paint. Trimming and resizing can change the
// source range or number of cells even when the media path stays the same.
func (cache *filmstripCache) prune() {
	for k, entry := range cache.entries {
		if !entry.visible {
			if entry == cache.loading {
				cache.cancel()
			}
			delete(cache.entries, k)
		}
		entry.visible = false
	}
}

func loadStrip(ctx context.Context, ffmpeg string, key stripKey) []image.Image {
	frames := make([]image.Image, key.count)
	for i := range frames {
		if ctx.Err() != nil {
			break
		}
		// Sample the middle of each cell, in source time rather than timeline time.
		at := key.in + time.Duration((float64(i)+0.5)/float64(key.count)*float64(key.out-key.in))
		frames[i], _ = scaledVideoFrame(ctx, ffmpeg, key.path, at, "192:96")
	}
	return frames
}

func (e *editor) stripFrames(key stripKey) []image.Image {
	cache := &e.filmstrip
	if cache.entries == nil {
		cache.entries = make(map[stripKey]*stripEntry)
	}
	entry := cache.entries[key]
	if entry == nil {
		entry = &stripEntry{}
		cache.entries[key] = entry
	}
	entry.visible = true
	if entry.frames == nil && cache.loading == nil && e.ffmpeg != "" && e.ctx != nil && e.env.RunTask != nil {
		ctx, cancel := context.WithCancel(e.ctx)
		cache.loading, cache.cancel = entry, cancel
		ffmpeg := e.ffmpeg
		e.env.RunTask(func() func() {
			defer cancel()
			frames := loadStrip(ctx, ffmpeg, key)
			return func() {
				if cache.loading == entry {
					entry.frames = frames
					cache.loading, cache.cancel = nil, nil
				}
			}
		})
	}
	return entry.frames
}

func (e *editor) drawFilmstrip(p *ui.Painter, box ui.Rect, m media, c clip) {
	area := ui.Rect{X: box.X + 2, Y: box.Y + 2, W: box.W - 4, H: box.H - 20}
	if area.W <= 0 || area.H <= 0 {
		return
	}
	if m.AudioOnly {
		if box.W >= 26 {
			p.Icon(lucide.Must("music"), ui.Rect{X: box.X + 5, Y: box.Y + box.H/2 - 8, W: 16, H: 16}, rgb(0xffffff), 1.5)
		}
		if room := int((box.W - 32) / 13); room > 0 {
			p.Text(box.X+26, box.Y+box.H/2+5, shortName(m.name(), room), rgb(0xffffff))
		}
		return
	}
	aspect := 16.0 / 9
	if m.Poster != nil && !m.Poster.Bounds().Empty() {
		b := m.Poster.Bounds()
		aspect = float64(b.Dx()) / float64(b.Dy())
	}
	count := min(64, max(1, int(math.Round(area.W/max(12, area.H*aspect)))))
	var frames []image.Image
	if !m.Still {
		frames = e.stripFrames(stripKey{path: m.Path, in: c.In, out: c.Out, count: count})
	}
	cell := area.W / float64(count)
	for i := 0; i < count; i++ {
		frame := m.Poster
		if i < len(frames) && frames[i] != nil {
			frame = frames[i]
		}
		if frame == nil || frame.Bounds().Empty() {
			continue
		}
		b := frame.Bounds()
		scale := min(cell/float64(b.Dx()), area.H/float64(b.Dy()))
		w, h := float64(b.Dx())*scale, float64(b.Dy())*scale
		p.Image(ui.Rect{X: area.X + float64(i)*cell + (cell-w)/2, Y: area.Y + (area.H-h)/2, W: w, H: h}, frame, 0)
	}
	if room := int((box.W - 12) / 13); room > 0 {
		p.Text(box.X+5, box.Y+box.H-4, shortName(m.name(), room), rgb(0xffffff))
	}
}

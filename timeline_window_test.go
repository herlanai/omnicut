package main

import (
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"testing"
	"time"
)

func TestZoomAndCaptionControls(t *testing.T) {
	e := editor{asset: -1, selection: -1, viewportWidth: 980, viewportHeight: 650, project: project{Media: []media{{Still: true, Duration: 10 * time.Second}}, Clips: []clip{{Out: 10 * time.Second}}}}
	e.seek(5 * time.Second)
	s, err := ui.NewSurface(980, 650, editorTheme())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	e.librarySurface = s
	mount := func() {
		if err := s.Mount(e.view()); err != nil {
			t.Fatal(err)
		}
	}
	click := func(id string) {
		t.Helper()
		r, ok := s.Bounds(id)
		if !ok || r.W <= 0 || r.X+r.W > 980 || r.Y+r.H > 650 {
			t.Fatal(id, r)
		}
		for _, k := range []string{"down", "up"} {
			if err := s.Pointer(ui.PointerEvent{Kind: k, X: r.X + r.W/2, Y: r.Y + r.H/2}); err != nil {
				t.Fatal(err)
			}
			mount()
		}
	}
	mount()
	click("zoom-in")
	w := e.windowFor(e.duration())
	if w.start != 2500*time.Millisecond || w.span != 5*time.Second {
		t.Fatal(w)
	}
	r, _ := s.Bounds("track-clips")
	_, cut, ok := w.clipBox(r, 0, e.Clips[0])
	if !ok || cut.In != w.start || cut.Out != w.start+w.span {
		t.Fatal(cut)
	}
	click("caption-lane")
	if e.textDraft == nil || e.textDraft.cue.Start != 5*time.Second {
		t.Fatal(e.textDraft)
	}
	e.textDraft.text.Set("第一句")
	e.textDraft.duration.Set("1.5")
	mount()
	click("cue-save")
	if len(e.Captions.Cues) != 1 || e.Captions.Cues[0].End != 6500*time.Millisecond {
		t.Fatal(e.Captions)
	}
	if _, ok := s.Bounds("preview-subtitle"); ok {
		t.Fatal("caption on monitor")
	}
	click("add-caption")
	click("cue-delete")
	if len(e.Captions.Cues) != 0 {
		t.Fatal("delete")
	}
	click("undo")
	if len(e.Captions.Cues) != 1 {
		t.Fatal("undo")
	}
	click("snap")
	if got := e.snapStart(r, 9*time.Second-time.Millisecond, time.Second, 1, 0); got != 9*time.Second {
		t.Fatal(got)
	}
	click("timeline-zoom")
	if e.zoom <= 1 {
		t.Fatal(e.zoom)
	}
	click("timeline-pan")
	click("zoom-fit")
	if e.zoom != 0 || e.windowStart != 0 || e.duration() != 10*time.Second {
		t.Fatal(e.zoom, e.windowStart)
	}
}

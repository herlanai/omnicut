package main

import (
	"math"
	"slices"
	"testing"
	"time"
)

func TestRejectedEditsPreserveHistory(t *testing.T) {
	e := editor{project: project{Media: []media{{Duration: time.Second}}, Clips: []clip{{Out: time.Second}}}, asset: 2, selection: 2}
	e.addMedia(e.asset)
	e.remove()
	e.move(-1)
	e.split() // Playhead at the start.
	e.history(&e.undo, &e.redo)
	e.aiPlan = editPlan{Clips: []clip{{Source: 1, Out: time.Second}}}
	e.applyAI()
	if len(e.undo) != 0 || len(e.redo) != 0 || e.dirty || !slices.Equal(e.Clips, []clip{{Out: time.Second}}) {
		t.Fatal("invalid edit changed the timeline or history")
	}
}

func TestTimelineSnapshotsAndLimits(t *testing.T) {
	p := project{Media: []media{{Duration: time.Duration(math.MaxInt64)}}}
	plan := []clip{{Out: 2 * minimumCut}}
	if err := p.replaceTimeline(plan); err != nil {
		t.Fatal(err)
	}
	plan[0].Out = 0
	snapshot := p
	if p.split(1, minimumCut) || p.split(0, minimumCut-1) || !p.split(0, minimumCut) {
		t.Fatal("incorrect split boundary")
	}
	if !p.moveClip(0, 1) || !p.removeClip(0) || p.Clips[0].In != 0 {
		t.Fatal("incorrect clip order")
	}
	if p.appendSource(0) {
		t.Fatal("timeline duration overflow")
	}
	if err := p.replaceTimeline([]clip{{Out: time.Duration(math.MaxInt64)}, {Out: 1}}); err == nil {
		t.Fatal("accepted overflowing replacement")
	}
	if snapshot.duration() != 2*minimumCut || len(snapshot.Clips) != 1 || p.duration() != minimumCut {
		t.Fatal("timeline snapshot was modified")
	}
}

func TestClipToolBoundaries(t *testing.T) {
	p := project{Clips: []clip{{In: time.Second, Out: 2 * time.Second}, {In: 3 * time.Second, Out: 4 * time.Second}}}
	if p.mergeNext(0) || p.trimAt(0, minimumCut-1, false) || p.trimAt(0, time.Second-minimumCut+1, true) {
		t.Fatal("accepted a source gap or a trim below the minimum duration")
	}
	p.Clips[1] = clip{Source: 1, In: 2 * time.Second, Out: 3 * time.Second}
	if p.mergeNext(0) {
		t.Fatal("merged clips from different sources")
	}
	p.Clips = []clip{{Out: math.MaxInt64}}
	if p.duplicateClip(0) {
		t.Fatal("duplicated a clip past the timeline duration limit")
	}
}

func TestCanvasOutputDimensions(t *testing.T) {
	for ratio, size := range map[string][2]int{
		"": {1920, 1080}, "16:9": {1920, 1080}, "9:16": {1080, 1920}, "3:4": {1080, 1440},
		"4:3": {1440, 1080}, "1:1": {1080, 1080},
	} {
		preset := export1080p.forCanvas((project{CanvasRatio: ratio}).canvasRatio())
		if preset.width != size[0] || preset.height != size[1] {
			t.Errorf("ratio %q: got %dx%d, want %v", ratio, preset.width, preset.height, size)
		}
	}
}

func TestNewProjectPortrait(t *testing.T) {
	e := editor{project: project{CanvasRatio: "1:1"}, asset: -1, selection: -1}
	e.newProject()
	size := export1080p.forCanvas(e.canvasRatio())
	if e.CanvasRatio != "9:16" || size.width != 1080 || size.height != 1920 {
		t.Fatal(e.projectFormat())
	}
}

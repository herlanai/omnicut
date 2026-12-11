package main

import (
	"context"
	"path/filepath"
	"testing"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func TestProjectTitle(t *testing.T) {
	e := editor{asset: -1, selection: -1, viewportWidth: 980, viewportHeight: 650}
	s, err := ui.NewSurface(980, 650, editorTheme())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	mount := func() {
		t.Helper()
		if err := s.Mount(e.view()); err != nil {
			t.Fatal(err)
		}
	}
	open := func() {
		mount()
		r, ok := s.Bounds("project-name")
		x, y := r.X+r.W/2, r.Y+r.H/2
		if !ok || r.W < 30 || s.CanStartWindowDrag("title-drag", x, y) {
			t.Fatal("title is not clickable", r)
		}
		for _, kind := range []string{"down", "up"} {
			if err := s.Pointer(ui.PointerEvent{Kind: kind, X: x, Y: y}); err != nil {
				t.Fatal(err)
			}
			mount()
		}
		if e.titleDraft == nil || s.Focused() != "project-title" || e.titleDraft.Selected() != e.name() {
			t.Fatal("expected selected title", s.Focused())
		}
	}
	key := func(k string) {
		mount()
		if err := s.Key(ui.KeyEvent{Key: k}); err != nil {
			t.Fatal(err)
		}
		mount()
	}
	open()
	e.titleDraft.Set("临时标题")
	key("Escape")
	if e.titleDraft != nil || e.dirty || e.name() != "未命名工程" {
		t.Fatal("cancel changed project")
	}
	open()
	for _, bad := range []string{"  ", "../path"} {
		e.titleDraft.Set(bad)
		key("Enter")
		if e.titleDraft == nil || e.dirty {
			t.Fatal("accepted invalid name")
		}
	}
	e.titleDraft.Set("  周末旅行 🎬  ")
	key("Enter")
	if e.titleDraft != nil || !e.dirty || e.name() != "周末旅行 🎬" {
		t.Fatal("rename failed", e.name())
	}
	path := filepath.Join(t.TempDir(), "旧标题.omnicut")
	for _, p := range []project{e.project, {}} {
		if err := p.save(path); err != nil {
			t.Fatal(err)
		}
		loaded, err := loadProject(context.Background(), "", path)
		if err != nil {
			t.Fatal(err)
		}
		e.replaceProject(loaded, path)
		want := p.Title
		if want == "" {
			want = "旧标题"
		}
		if e.name() != want {
			t.Fatal("title after reopen", e.name())
		}
		open()
		key("Enter")
		if e.dirty {
			t.Fatal("unchanged title marked dirty")
		}
		open()
		e.titleDraft.Set("新标题")
		key("Enter")
		if e.path != path || e.name() != "新标题" || !e.dirty {
			t.Fatal("rename saved project")
		}
	}
}

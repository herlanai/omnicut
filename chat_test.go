package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func TestAgentChat(t *testing.T) {
	for _, backend := range []string{"codex", "codebuddy", "claude"} {
		t.Run(backend, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, backend)
			flags := "--output-format text --tools  --strict-mcp-config"
			if backend == "codex" {
				flags = "--sandbox read-only"
			}
			script := `#!/bin/sh
case "$*" in *'` + flags + `'*) ;; *) exit 1;; esac
data=$(cat)
case "$data" in *private*) exit 2;; esac
case "$data" in
 *'"recent":'*) printf '%s' '{"reply":"可以继续裁剪","cuts":[],"mute":[],"unmute":[],"song":0,"song_start_ms":0}';;
 *duration_ms*) printf '%s' '{"reply":"已裁剪并添加音乐","cuts":[{"clip":1,"start_ms":100,"end_ms":1100}],"mute":[1],"unmute":[],"song":1,"song_start_ms":0}';;
 *) exit 3;;
esac
`
			if err := os.WriteFile(path, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			config := defaultSettings()
			config.Backend = backend
			config.CodexPath, config.CodeBuddyPath, config.ClaudePath = path, path, path
			config.KeyFile = "not-a-real-key"
			e := editor{ctx: context.Background(), config: config, asset: -1, selection: -1, project: project{Media: []media{{Path: "/private/image.png", Still: true, Duration: 2 * time.Second}, {Path: "/private/song.wav", Audio: true, AudioOnly: true, Duration: 3 * time.Second}}}}
			var apply func()
			e.env.RunTask = func(work func() func()) { apply = work() }
			e.chatPanel()
			e.chat.input.Set("剪成一秒，静音并添加配乐")
			e.sendChat()
			if apply == nil {
				t.Fatal(e.chat.notice)
			}
			apply()
			if e.duration() != time.Second || len(e.Clips) != 1 || !e.MutedLayers[0] || len(e.Layers) != 1 || len(e.undo) != 1 {
				t.Fatal(e.chat.notice, e.project)
			}
			e.chat.input.Set("还能继续剪吗")
			e.sendChat()
			apply()
			if len(e.undo) != 1 || len(e.EditRecords) != 2 || e.EditRecords[1].Status != "已回复" {
				t.Fatal(e.chat.notice, e.EditRecords)
			}
			if len(e.chatContext("", "other").Recent) != 0 {
				t.Fatal("cross-provider history")
			}
			e.history(&e.undo, &e.redo)
			if e.duration() != 0 || len(e.MutedLayers) != 0 {
				t.Fatal("partial undo")
			}
			e.chat.input.Set("停止")
			e.sendChat()
			e.chat.cancel()
			apply()
			if e.duration() != 0 || !strings.Contains(e.chat.notice, "停止") {
				t.Fatal("late reply applied")
			}
		})
	}
}

func TestInvalidChatIsAtomic(t *testing.T) {
	p := project{Media: []media{{Duration: 2 * time.Second}}, Clips: []clip{{Out: 2 * time.Second}}, MutedLayers: map[int]bool{0: true}}
	next, _, err := resolveChat(p, p.Clips, chatResponse{Cuts: []plannedCut{{1, cutRange{0, 1000}}}, Unmute: []int{1}, Song: 3})
	if err == nil || !p.MutedLayers[0] || !next.MutedLayers[0] || next.duration() != p.duration() {
		t.Fatal("partial write")
	}
}

func TestChatLayout(t *testing.T) {
	home := t.TempDir()
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "AppData", "CODEX_HOME"} {
		t.Setenv(k, home)
	}
	if err := os.WriteFile(filepath.Join(home, "models_cache.json"), []byte(`{"models":[{"slug":"demo-model","visibility":"list","supported_reasoning_levels":[{"effort":"high"}]}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, w := range []int{980, 1220} {
		e := editor{config: defaultSettings(), viewportWidth: float64(w), viewportHeight: 650, asset: -1, selection: -1}
		s, err := ui.NewSurface(w, 650, editorTheme())
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		mount := func() {
			if err := s.Mount(e.view()); err != nil {
				t.Fatal(err)
			}
		}
		mount()
		click := func(id string) {
			r, ok := s.Bounds(id)
			if !ok || r.W <= 0 || r.X+r.W > float64(w) || r.Y+r.H > 650 {
				t.Fatal(id, r)
			}
			for _, k := range []string{"down", "up"} {
				if err := s.Pointer(ui.PointerEvent{Kind: k, X: r.X + r.W/2, Y: r.Y + r.H/2}); err != nil {
					t.Fatal(err)
				}
				mount()
			}
		}
		if _, ok := s.Bounds("chat-example-0"); ok {
			t.Fatal("unexpected recommendation")
		}
		click("chat-input")
		e.chat.input.Set("把前两秒剪掉")
		mount()
		click("chat-agent/trigger")
		click("chat-agent/item/codex")
		if e.chat.provider != "codex" {
			t.Fatal("provider selection")
		}
		click("chat-model")
		click("model-option-demo-model")
		click("effort-high")
		click("model-apply")
		got, err := loadAISettings()
		if err != nil || got.Models.Codex != (modelChoice{"demo-model", "high"}) || got.Backend != "ollama" {
			t.Fatal(err, got.Models)
		}
		click("chat-model")
		click("model-option-")
		click("model-cancel")
		if e.config.Models.Codex != got.Models.Codex {
			t.Fatal("cancel changed model")
		}
		e.recordEdit(editRecord{Mode: chatMode, Prompt: "剪视频", Backend: "codex"}, "已回复", editPlan{Summary: strings.Repeat("文字", 200)})
		mount()
		box, _ := s.Bounds("chat-composer")
		for _, id := range []string{"chat-input", "chat-agent/trigger", "chat-model", "chat-send"} {
			r, ok := s.Bounds(id)
			if !ok || r.X < box.X || r.Y < box.Y || r.X+r.W > box.X+box.W || r.Y+r.H > box.Y+box.H {
				t.Fatal(id, r, box)
			}
		}
		thread, _ := s.Bounds("chat-thread")
		input, _ := s.Bounds("chat-input")
		send, _ := s.Bounds("chat-send")
		if thread.Y+thread.H > input.Y || input.Y+input.H > send.Y || send.X+send.W > float64(w) {
			t.Fatal(thread, input, send)
		}
	}
}

package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestVisibleAutoEdit(t *testing.T) {
	for _, stop := range []bool{false, true} {
		name := "complete"
		if stop {
			name = "stop"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			command := filepath.Join(t.TempDir(), "planner")
			script := "#!/bin/sh\ncat >/dev/null\nprintf '%s' '{\"summary\":\"取两段\",\"cuts\":[{\"clip\":1,\"start_ms\":100,\"end_ms\":600},{\"clip\":1,\"start_ms\":900,\"end_ms\":1600}]}'\n"
			if err := os.WriteFile(command, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			config := defaultSettings()
			config.Backend = "codebuddy"
			config.CodeBuddyPath = command
			original := []clip{{Out: 2 * time.Second}}
			e := &editor{ctx: ctx, source: true, asset: 0, selection: -1, project: project{Media: []media{{Path: "sample.png", Still: true, Duration: 3 * time.Second}}, Clips: slices.Clone(original)}}
			callbacks := make(chan func(), 16)
			e.env.RunTask = func(work func() func()) {
				go func() {
					apply := work()
					select {
					case callbacks <- apply:
					case <-ctx.Done():
					}
				}()
			}
			e.startAutoEdit(config, "取两段")
			var analysis, planning, first, second bool
			for e.busy {
				select {
				case apply := <-callbacks:
					if apply != nil {
						apply()
					}
					switch {
					case strings.HasPrefix(e.status, "分析素材"):
						analysis = true
					case strings.Contains(e.status, "正在编排"):
						planning = true
					case strings.HasPrefix(e.status, "写入时间线 1/2"):
						first = true
						if len(e.Clips) != 1 || e.Clips[0].In != 100*time.Millisecond || e.selection != 0 {
							t.Fatal("first cut not visible")
						}
						if stop {
							e.endAutoEdit(e.autoEdit, "已停止并还原", "已停止")
						}
					case strings.HasPrefix(e.status, "写入时间线 2/2"):
						second = true
						if len(e.Clips) != 2 || e.selection != 1 {
							t.Fatal("second cut not visible")
						}
					}
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
			}
			if !analysis || !planning || !first {
				t.Fatal("missing progress")
			}
			if stop {
				// Drain the cancelled worker's final callback, as the host will.
				select {
				case apply := <-callbacks:
					if apply != nil {
						apply()
					}
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				}
				if !e.dirty || len(e.EditRecords) != 1 || e.EditRecords[0].Status != "已停止并还原" || len(e.undo) != 0 || !e.source || !slices.Equal(e.Clips, original) {
					t.Fatal("stop did not restore original state")
				}
			} else {
				if len(e.EditRecords) != 1 || len(e.EditRecords[0].Clips) != 2 || e.EditRecords[0].Status != "已完成" || !second || !e.playing || len(e.undo) != 1 {
					t.Fatal("edit was not committed and previewed")
				}
				e.history(&e.undo, &e.redo)
				if !slices.Equal(e.Clips, original) {
					t.Fatal("undo did not restore timeline")
				}
			}
		})
	}
}

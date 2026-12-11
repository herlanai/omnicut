package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestModelArguments(t *testing.T) {
	for _, backend := range []string{"codex", "codebuddy", "claude"} {
		for _, level := range []string{"", "low", "medium", "high"} {
			t.Run(backend+"-"+level, func(t *testing.T) {
				file := filepath.Join(t.TempDir(), "cli")
				args := file + ".args"
				t.Setenv("TEST_CLI_ARGS", args)
				if err := os.WriteFile(file, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$TEST_CLI_ARGS\"\ncat >/dev/null\necho '{}'\n"), 0700); err != nil {
					t.Fatal(err)
				}
				s := defaultSettings()
				s.Backend = backend
				s.CodexPath, s.ClaudePath, s.CodeBuddyPath = file, file, file
				v := modelChoice{}
				if level != "" {
					v = modelChoice{"test-model", level}
				}
				s.setChoice(backend, v)
				if _, err := s.requestJSON(context.Background(), "edit", "{}", []byte("{}"), nil); err != nil {
					t.Fatal(err)
				}
				b, err := os.ReadFile(args)
				if err != nil {
					t.Fatal(err)
				}
				actual := string(b)
				if level == "" {
					if strings.Contains(actual, "--model") || strings.Contains(actual, "effort") {
						t.Fatal(actual)
					}
					return
				}
				expect := "--effort\n" + level + "\n"
				if backend == "codex" {
					expect = "-c\nmodel_reasoning_effort=" + level + "\n-\n"
				}
				if !strings.Contains(actual, "--model\ntest-model\n") || !strings.Contains(actual, expect) {
					t.Fatal(actual)
				}
			})
		}
	}
}

func TestModelCatalog(t *testing.T) {
	entries := codexCatalog(strings.NewReader(`{"models":[{"slug":"limited","supported_reasoning_levels":[{"effort":"low"}]},{"slug":"internal","visibility":"hide"},{"slug":"limited"}]}`))
	if len(entries) != 1 {
		t.Fatal(entries)
	}
	picker := modelPicker{backend: "codex", entries: entries, choice: modelChoice{Effort: "high"}}
	picker.selectModel("limited")
	if picker.choice.Effort != "" || picker.supports("high") || !picker.supports("low") {
		t.Fatal(picker.choice)
	}
	buddy := buddyCatalog("  --model <model> Currently supported: (fast-model, example, example)\n--other xyz")
	if len(buddy) != 2 || buddy[1].ID != "example" {
		t.Fatal(buddy)
	}
}

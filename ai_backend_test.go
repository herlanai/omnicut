package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAISettingsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "prefs", "ai.json")
	s, err := readSettingsFile(path)
	if err != nil || s != defaultSettings() {
		t.Fatal(s, err)
	}
	s.CameraShape = "circle"
	s.MouseRay = true
	s.ClickZoom = true
	s.Backend = "pi"
	s.DeepSeekKey = "fixture"
	s.PiModel = "pi-flash"
	s.DSHModel = "dsh-flash"
	if err = s.save(path); err != nil {
		t.Fatal(err)
	}
	restored, err := readSettingsFile(path)
	if err != nil || restored != s {
		t.Fatal(restored, err)
	}
	s.PiModel = ""
	if err = s.save(path); err == nil {
		t.Fatal("saved invalid model")
	}
	restored, err = readSettingsFile(path)
	if err != nil || restored.PiModel != "pi-flash" {
		t.Fatal(restored, err)
	}
}

type aiTestTransport func(*http.Request) (*http.Response, error)

func (f aiTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestRoughCutBackends(t *testing.T) {
	const edit = `{"summary":"保留开头","cuts":[{"clip":1,"start_ms":0,"end_ms":1000}]}`
	for _, backend := range []string{"codebuddy", "pi", "dsh-go"} {
		t.Run(backend, func(t *testing.T) {
			config := defaultSettings()
			config.Backend = backend
			config.DeepSeekKey = "fixture"
			t.Setenv("DEEPSEEK_API_KEY", "environment-fixture")
			var client *http.Client
			if backend == "dsh-go" {

				client = &http.Client{Transport: aiTestTransport(func(r *http.Request) (*http.Response, error) {
					var body struct{ Model string }
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Model != "deepseek-flash" || r.Header.Get("Authorization") != "Bearer fixture" {
						t.Fatal(body, err)
					}
					chunk := fmt.Sprintf("data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\ndata: [DONE]\n\n", edit)
					return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader(chunk))}, nil
				})}
			} else {
				command := filepath.Join(t.TempDir(), backend)
				flags := "--output-format text"
				if backend == "pi" {
					flags = "--provider deepseek --model deepseek-flash"
				}
				script := "#!/bin/sh\ncase \"$*\" in *'" + flags + "'*) ;; *) exit 2;; esac\ngrep -q 'duration_ms' || exit 3\nprintf '%s' '" + edit + "'\n"
				if backend == "pi" {
					script = strings.Replace(script, "case ", "[ \"$DEEPSEEK_API_KEY\" = fixture ] || exit 4\ncase ", 1)
				}
				if err := os.WriteFile(command, []byte(script), 0700); err != nil {
					t.Fatal(err)
				}
				config.CodeBuddyPath, config.PiPath = command, command
			}
			draft, err := config.requestEdit(context.Background(), "保留开头", []clipAnalysis{{Clip: 1, Kind: "image", DurationMS: 3000}}, client)
			if err != nil {
				t.Fatal(err)
			}
			plan, err := resolveEdit([]clip{{Out: 3 * time.Second}}, draft)
			if err != nil || len(plan.Clips) != 1 || plan.duration() != time.Second {
				t.Fatal(plan, err)
			}
		})
	}
}

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIContract(t *testing.T) {
	for _, args := range [][]string{{"help"}, {"voices"}, {"tts", "--help"}, {"bad-command"}, {"export", "--bad-option"}, {"voices", "anything"}} {
		var out bytes.Buffer
		code := cliMain(args, strings.NewReader(""), &out)
		var r struct {
			OK     bool
			Error  string
			Result json.RawMessage
		}
		if err := json.Unmarshal(out.Bytes(), &r); err != nil || r.OK != (code == 0) || r.OK != (r.Error == "") {
			t.Fatal(args, code, out.String(), err)
		}
		if (code == 0) != (args[0] == "help" || args[0] == "tts" || args[0] == "voices" && len(args) == 1) {
			t.Fatal(args, code)
		}
	}
}

func TestSpeakerCatalog(t *testing.T) {
	ids := map[string]bool{}
	labels := map[string]bool{}
	for _, group := range voicePages {
		if len(group) > 8 {
			t.Fatal(group)
		}
		for _, voice := range group {
			if ids[voice.ID] || labels[voice.Label] {
				t.Fatal(voice)
			}
			ids[voice.ID] = true
			labels[voice.Label] = true
		}
	}
	if len(ids) != 100 || !ids["102"] || !labels["男声 100"] || len(qwenSpeakers) != 9 {
		t.Fatal(ids)
	}
	for _, s := range qwenSpeakers {
		v := voiceSettings{Engine: "qwen3", Qwen: s.ID}
		if v.validate() != nil || !v.local("zh") || !v.local("ja") || v.local("xyz") {
			t.Fatal(v)
		}
	}
	if (voiceSettings{Engine: "qwen3", Qwen: "invalid"}).validate() == nil {
		t.Fatal("unknown voice accepted")
	}
}

func TestCLIPipeline(t *testing.T) {
	if os.Getenv("OMNICUT_KOKORO") == "" || os.Getenv("OMNICUT_TTS") == "" {
		t.Skip("needs Kokoro")
	}
	dir := t.TempDir()
	speech := filepath.Join(dir, "旁白.wav")
	proj := filepath.Join(dir, "剪辑.omnicut")
	sub := filepath.Join(dir, "字幕.srt")
	audio := filepath.Join(dir, "成品.mp3")
	video := filepath.Join(dir, "成品.mp4")
	run := func(ok bool, args ...string) {
		t.Helper()
		var out bytes.Buffer
		code := cliMain(args, strings.NewReader("欢迎使用剪辑工作室。今天我们一起制作视频。"), &out)
		if (code == 0) != ok || !json.Valid(out.Bytes()) {
			t.Fatal(args, code, out.String())
		}
	}
	run(false, "tts", "--engine", "qwen3", "--voice", "fake", "--out", speech)
	run(false, "tts", "--speed", "NaN", "--out", speech)
	run(true, "tts", "--engine", "kokoro", "--voice", "102", "--out", speech)
	run(false, "tts", "--out", speech)
	run(true, "project", "--out", proj, "--ratio", "9:16", speech)
	run(true, "inspect", "--input", proj)
	run(true, "export", "--input", proj, "--start", "0.1", "--end", "1.0", "--out", audio)
	if os.Getenv("OMNICUT_WHISPER") != "" {
		run(true, "transcribe", "--lang", "zh", "--input", proj, "--out", sub)
		run(true, "export", "--input", proj, "--subtitles", sub, "--dub", "--engine", "kokoro", "--height", "720", "--out", video)
		run(true, "inspect", "--input", video)
	}
}

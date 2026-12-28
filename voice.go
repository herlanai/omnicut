package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type voiceSettings struct {
	Engine  string
	Qwen    string `json:",omitempty"`
	Speaker int
	Speed   int
}

func (v voiceSettings) normalized() voiceSettings {
	if v.Engine == "qwen3" && v.Qwen == "" {
		v.Qwen = "Vivian"
	}
	if v.Engine == "" {
		v.Engine = "system"
	}
	if v.Speed == 0 {
		v.Speed = 100
	}
	if v.Speaker == 0 {
		v.Speaker = 3
	}
	return v
}

func (v voiceSettings) validate() error {
	v = v.normalized()
	if v.Engine == "qwen3" {
		found := false
		for _, s := range qwenSpeakers {
			if v.Qwen == s.ID {
				found = true
				break
			}
		}
		if !found {
			return errors.New("未知的 Qwen3 音色")
		}
	}
	if v.Engine != "qwen3" && v.Engine != "system" && v.Engine != "kokoro" || v.Speed < 70 || v.Speed > 140 || v.Speaker < 3 || v.Speaker > 102 {
		return errors.New("请重新选择语音模型、音色和语速")
	}
	return nil
}

func (v voiceSettings) local(lang string) bool {
	return v.Engine == "qwen3" && qwenLanguages[lang] != "" || v.Engine == "kokoro" && (lang == "zh" || lang == "en")
}

func voiceHelper() string {
	if helper := os.Getenv("OMNICUT_TTS"); helper != "" {
		return helper
	}
	exe, _ := appExecutable()
	return filepath.Join(filepath.Dir(exe), "..", "Helpers", "omnicut-tts")
}

type narrator struct {
	config  voiceSettings
	ctx     context.Context
	dir     string
	voices  string
	cmd     *exec.Cmd
	input   io.WriteCloser
	replies *bufio.Scanner
}

func (n *narrator) close() {
	if n.input != nil {
		n.input.Close()
		n.cmd.Wait()
	}
}

func (n *narrator) start(path string) error {
	dir, err := voiceModelDir()
	if err != nil {
		return err
	}
	if !voiceInstalled(dir) {
		return errors.New("请在设置 → 语音模型中下载 Kokoro")
	}
	n.cmd = exec.CommandContext(n.ctx, voiceHelper(), dir, path, fmt.Sprintf("%.2f", float64(n.config.Speed)/100))
	return n.connect(n.cmd)
}
func (n *narrator) connect(cmd *exec.Cmd) error {
	n.cmd = cmd
	out, err := n.cmd.StdoutPipe()
	if err != nil {
		return err
	}
	in, err := n.cmd.StdinPipe()
	if err != nil {
		return err
	}
	if err = n.cmd.Start(); err != nil {
		in.Close()
		return fmt.Errorf("无法启动语音组件：%w", err)
	}
	n.input = in
	n.replies = bufio.NewScanner(out)
	return nil
}

// The helper reuses one inference session and writes each utterance before acknowledging it.
func (n *narrator) speak(text, lang string) (string, error) {
	n.config = n.config.normalized()
	if err := n.config.validate(); err != nil {
		return "", err
	}
	if n.config.Engine == "qwen3" && n.config.local(lang) {
		return n.qwenSpeech(text, lang)
	}
	if n.config.local(lang) {
		path := filepath.Join(n.dir, "voice.wav")
		if n.input == nil {
			if err := n.start(path); err != nil {
				return "", err
			}
		}
		speaker := n.config.Speaker
		if lang == "en" {
			speaker = 0
		}
		text = strings.Join(strings.Fields(text), " ")
		if _, err := fmt.Fprintln(n.input, speaker, text); err != nil {
			return "", err
		}
		if !n.replies.Scan() || n.replies.Text() != "ok" {
			return "", errors.New("Kokoro 合成失败，请检查模型文件或更换音色")
		}
		return path, nil
	}
	if n.voices == "" {
		data, err := exec.CommandContext(n.ctx, "/usr/bin/say", "-v", "?").Output()
		if err != nil {
			return "", err
		}
		n.voices = string(data)
	}
	voice, err := systemVoice(n.voices, lang)
	if err != nil {
		return "", err
	}
	path := filepath.Join(n.dir, "voice.aiff")
	args := []string{"-v", voice, "-o", path}
	if n.config.Speed != 100 {
		args = append(args, "-r", strconv.Itoa(180*n.config.Speed/100))
	}
	cmd := exec.CommandContext(n.ctx, "/usr/bin/say", append(args, "-f", "-")...)
	cmd.Stdin = strings.NewReader(text)
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("生成 %s 配音失败：%w", lang, err)
	}
	return path, nil
}

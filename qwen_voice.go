package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	ui "github.com/herlanai/omnigo/omniui/baseui"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

//go:embed scripts/qwen_voice.py
var qwenWorker string
var qwenSpeakers = []ui.Option{
	{ID: "Vivian", Label: "Vivian · 明亮女声"}, {ID: "Serena", Label: "Serena · 温柔女声"}, {ID: "Uncle_Fu", Label: "Uncle Fu · 醇厚男声"},
	{ID: "Dylan", Label: "Dylan · 北京青年"}, {ID: "Eric", Label: "Eric · 四川男声"}, {ID: "Ryan", Label: "Ryan · 活力英语"},
	{ID: "Aiden", Label: "Aiden · 阳光美音"}, {ID: "Ono_Anna", Label: "Ono Anna · 俏皮日语"}, {ID: "Sohee", Label: "Sohee · 温暖韩语"},
}
var qwenLanguages = map[string]string{"zh": "chinese", "en": "english", "ja": "japanese", "ko": "korean", "fr": "french", "de": "german", "es": "spanish", "ru": "russian", "it": "italian", "pt": "portuguese"}

func qwenPath() string {
	path, err := settingsPath()
	if err != nil {
		return ""
	}
	return filepath.Join(filepath.Dir(path), "models", "qwen3-mlx-v1")
}
func qwenInstalled() bool {
	dir := qwenPath()
	if dir == "" {
		return false
	}
	for _, file := range []string{"ready", "bin/python"} {
		if info, e := os.Stat(filepath.Join(dir, file)); e != nil || !info.Mode().IsRegular() {
			return false
		}
	}
	return true
}
func qwenCommand(ctx context.Context, dest string) *exec.Cmd {
	dir := qwenPath()
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "bin/python"), "-I", "-u", "-c", qwenWorker, dest)
	cmd.Env = append(os.Environ(), "HF_HOME="+filepath.Join(dir, "hf"), "HF_HUB_DISABLE_TELEMETRY=1", "HF_HUB_DISABLE_XET=1")
	if dest != "install" {
		cmd.Env = append(cmd.Env, "HF_HUB_OFFLINE=1")
	}
	return cmd
}
func installQwen(ctx context.Context, progress func(int)) error {
	if qwenInstalled() {
		return nil
	}
	dir := qwenPath()
	if dir == "" {
		return errors.New("无法定位语音目录")
	}
	home, _ := os.UserHomeDir()
	var uv string
	for _, path := range []string{filepath.Join(home, ".local/bin/uv"), "/opt/homebrew/bin/uv", "/usr/local/bin/uv", "uv"} {
		if bin, e := exec.LookPath(path); e == nil {
			uv = bin
			break
		}
	}
	if uv == "" {
		return errors.New("请先安装 uv（brew install uv），再安装 Qwen3")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Hour)
	defer cancel()
	if err := os.MkdirAll(filepath.Dir(dir), 0700); err != nil {
		return err
	}
	python := filepath.Join(dir, "bin/python")
	if _, err := os.Stat(python); os.IsNotExist(err) {
		if err = exec.CommandContext(ctx, uv, "venv", "--python", "3.12", dir).Run(); err != nil {
			return fmt.Errorf("创建 Python 3.12 环境失败：%w", err)
		}
	}
	if err := exec.CommandContext(ctx, uv, "pip", "install", "--python", python, "mlx-audio==0.6.13", "mlx==0.32.5", "transformers==5.27.1", "soundfile==0.14.0").Run(); err != nil {
		return fmt.Errorf("MLX 安装失败，请检查 macOS 版本和 PyPI 网络：%w", err)
	}
	if progress != nil {
		go watchQwenDownload(ctx, dir, progress)
	}
	if err := qwenCommand(ctx, "install").Run(); err != nil {
		return fmt.Errorf("Qwen3 下载或加载失败，请检查 Hugging Face 网络和可用空间：%w", err)
	}
	return os.WriteFile(filepath.Join(dir, "ready"), []byte("1"), 0600)
}
func (n *narrator) qwenSpeech(text, lang string) (string, error) {
	if !qwenInstalled() {
		return "", errors.New("请先安装 Qwen3-TTS，运行 omnicut install --engine qwen3")
	}
	path := filepath.Join(n.dir, "qwen.wav")
	if n.input == nil {
		if err := n.connect(qwenCommand(n.ctx, path)); err != nil {
			return "", err
		}
	}
	if err := json.NewEncoder(n.input).Encode(map[string]string{"text": strings.TrimSpace(text), "speaker": n.config.Qwen, "language": qwenLanguages[lang]}); err != nil {
		return "", err
	}
	if !n.replies.Scan() || n.replies.Text() != "ok" {
		return "", errors.New("Qwen3 合成失败，请检查本地模型和可用内存")
	}
	if n.config.Speed == 100 {
		return path, nil
	}
	dst := filepath.Join(n.dir, "speed.wav")
	return dst, runFFmpeg(n.ctx, findFFmpeg(), n.dir, "-y", "-i", path, "-af", fmt.Sprintf("atempo=%.2f", float64(n.config.Speed)/100), dst)
}

// Hugging Face streams weights into its blobs directory before renaming them.
func watchQwenDownload(ctx context.Context, dir string, progress func(int)) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	prev := -1
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			files, _ := filepath.Glob(filepath.Join(dir, "hf", "hub", "models--*", "blobs", "*"))
			var bytes int64
			for _, name := range files {
				if info, err := os.Stat(name); err == nil && len(filepath.Base(name)) >= 64 {
					bytes += info.Size()
				}
			}
			percent := min(100, int(bytes*100/(1006772520+682293092)))
			if percent != prev {
				progress(percent)
				prev = percent
			}
		}
	}
}

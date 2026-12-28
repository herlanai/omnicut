package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

func settingsPath() (string, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, appName, "ai.json"), nil
}
func loadAISettings() (aiSettings, error) {
	defaults := defaultSettings()
	path, err := settingsPath()
	if err != nil {
		return defaults, err
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		dirs := agentDirs()
		for _, id := range []string{"codex", "codebuddy", "claude"} {
			s := defaults
			s.Backend = id
			if _, err := agentBinary(s.command(), dirs); err == nil {
				return s, nil
			}
		}
	}
	return readSettingsFile(path)
}

func readSettingsFile(path string) (aiSettings, error) {
	defaults := defaultSettings()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return defaults, nil
	}
	if err != nil {
		return defaults, err
	}
	s := defaults
	if err = json.Unmarshal(data, &s); err != nil {
		return defaults, err
	}
	if err = s.validate(); err != nil {
		return defaults, err
	}
	return s, nil
}
func (s aiSettings) save(path string) error {
	if err := s.validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return writeProject(path, data)
}

type settingsForm struct {
	voice                                                       voiceSettings
	speaker, qSpeaker                                           ui.SelectState
	sample                                                      *ui.TextBuffer
	installed                                                   bool
	voiceCancel                                                 context.CancelFunc
	voiceStatus                                                 string
	section                                                     string
	selected                                                    string
	codex, claude, buddy, pi, piModel, dshModel, ollama, apiKey *ui.TextBuffer
	cameraShape                                                 string
	clearKey, mouseRay, clickZoom                               bool
	message                                                     string
}

var backendOptions = []ui.Option{{ID: "codex", Label: "Codex"}, {ID: "codebuddy", Label: "CodeBuddy"}, {ID: "claude", Label: "Claude Code"}, {ID: "ollama", Label: "Ollama"}, {ID: "pi", Label: "Pi Agent"}, {ID: "dsh-go", Label: "dsh-go"}}

func (e *editor) openSettings() {
	s := e.config
	if s.Backend == "" {
		s = defaultSettings()
	}
	e.pause()
	dir, _ := voiceModelDir()
	e.form = &settingsForm{voice: s.Voice.normalized(), sample: ui.NewTextBuffer("欢迎来到剪辑工作室。让我们一起，把精彩的瞬间留在画面里。"), installed: voiceInstalled(dir), section: "ai", cameraShape: s.CameraShape, mouseRay: s.MouseRay, clickZoom: s.ClickZoom, selected: s.Backend, codex: ui.NewTextBuffer(s.CodexPath), claude: ui.NewTextBuffer(s.ClaudePath), buddy: ui.NewTextBuffer(s.CodeBuddyPath), pi: ui.NewTextBuffer(s.PiPath), piModel: ui.NewTextBuffer(s.PiModel), dshModel: ui.NewTextBuffer(s.DSHModel), ollama: ui.NewTextBuffer(s.OllamaModel), apiKey: ui.NewTextBuffer("")}
}
func (e *editor) settingsDialog() *ui.Element {
	f := e.form
	if f == nil {
		return appDialog("settings", "设置", false, nil)
	}
	var buttons []*ui.Element
	for _, b := range backendOptions {
		button := action("backend-"+b.ID, b.Label, 0, false, func() { f.selected = b.ID; f.message = "" }).Grow(1)
		if b.ID != f.selected {
			button.Variant(ui.Secondary)
		}
		buttons = append(buttons, button)
	}
	controls := []*ui.Element{title("settings-ai-heading", "剪辑助手"), ui.Row("backends", buttons[:3]...).Gap(5), ui.Row("other-backends", buttons[3:]...).Gap(5)}
	field := func(id, name string, value *ui.TextBuffer) {
		controls = append(controls, label(id+"-label", name), ui.Input(id, name, value))
	}
	switch f.selected {
	case "ollama":
		field("ollama-model", "本机 Ollama 模型", f.ollama)
	case "codex":
		field("codex-path", "Codex 命令或绝对路径", f.codex)
	case "claude":
		field("claude-path", "Claude Code 命令或绝对路径", f.claude)
	case "codebuddy":
		field("buddy-path", "CodeBuddy CLI 命令或绝对路径", f.buddy)
	case "pi":
		field("pi-path", "Pi CLI 命令或绝对路径", f.pi)
		field("pi-model", "DeepSeek 模型", f.piModel)
	case "dsh-go":
		field("dsh-model", "DeepSeek 模型", f.dshModel)
	}
	if f.selected == "dsh-go" || f.selected == "pi" {
		hasKey := (e.config.DeepSeekKey != "" || e.config.KeyFile != "") && !f.clearKey
		name := "DeepSeek API Key"
		if hasKey {
			name += "（已配置，输入新 Key 可替换）"
		}
		field("ai-api-key", name, f.apiKey)
		if hasKey {
			controls = append(controls, action("clear-api-key", "清除已保存的 Key", 150, false, func() { f.clearKey = true; f.apiKey.Set("") }).Variant(ui.Secondary))
		}
		hint := "未配置时读取 DEEPSEEK_API_KEY。"
		if f.selected == "pi" {
			hint += "也支持 Pi 已配置的凭据。"
		}
		controls = append(controls, label("ai-key-hint", hint))
	}
	if f.selected == "codex" || f.selected == "claude" || f.selected == "codebuddy" {
		controls = append(controls, label("buddy-login", "使用本机 CLI 已登录的账号和模型，可能调用云端服务。"))
	}
	menu := ui.Sidebar("settings-menu", f.section, []ui.NavigationItem{
		{ID: "ai", Label: "AI 设置", Action: func() { f.section = "ai" }},
		{ID: "voice", Label: "语音模型", Action: func() { f.section = "voice" }},
		{ID: "recording", Label: "录屏设置", Action: func() { f.section = "recording" }},
	}).Width(120).Padding(6).Label("设置分类")
	if f.section == "recording" {
		controls = []*ui.Element{
			title("settings-camera-heading", "摄像头小窗形状"),
			ui.Tabs("settings-camera-shape", "摄像头小窗形状", f.cameraShape, cameraShapes, func(v string) { f.cameraShape = v }),
			title("settings-recording-heading", "鼠标效果"),
			ui.Checkbox("record-mouse-ray", "显示鼠标跟踪射线", f.mouseRay, func(v bool) { f.mouseRay = v }),
			label("mouse-ray-hint", "鼠标移动时在成片中留下短暂的亮色轨迹。").Wrap(true),
			ui.Checkbox("record-click-zoom", "点击时自动放大", f.clickZoom, func(v bool) { f.clickZoom = v }),
			label("click-zoom-hint", "录制时，画面会平滑放大到点击处，短暂停留后恢复全景。").Wrap(true),
		}
	}
	if f.section == "voice" {
		controls = e.voiceControls(f)
	}
	body := ui.Row("settings-body", backgroundOf(menu, inset, 6), ui.Column("settings-"+f.section+"-section", controls...).Gap(8).Grow(1)).Gap(16)
	controls = []*ui.Element{body}
	close := func() {
		if f.voiceCancel != nil {
			f.voiceCancel()
		}
		e.form = nil
	}
	if f.message != "" {
		controls = append(controls, label("settings-error", f.message).Wrap(true))
	}
	controls = append(controls, ui.Row("settings-actions", spacer("settings-action-space"), action("settings-cancel", "取消", 75, false, close).Variant(ui.Secondary), action("settings-save", "保存设置", 100, e.busy, func() {
		val := func(b *ui.TextBuffer) string { return strings.TrimSpace(b.String()) }
		if f.voice.Engine == "kokoro" && !f.installed || f.voice.Engine == "qwen3" && !qwenInstalled() {
			f.section = "voice"
			f.voiceStatus = "请先下载模型，或选择系统声音"
			return
		}
		s := aiSettings{Voice: f.voice, Models: e.config.Models, CameraShape: f.cameraShape, MouseRay: f.mouseRay, ClickZoom: f.clickZoom, Backend: f.selected, CodexPath: val(f.codex), ClaudePath: val(f.claude), PiPath: val(f.pi), CodeBuddyPath: val(f.buddy), PiModel: val(f.piModel), DSHModel: val(f.dshModel), OllamaModel: val(f.ollama), DeepSeekKey: e.config.DeepSeekKey, KeyFile: e.config.KeyFile}
		if key := val(f.apiKey); key != "" || f.clearKey {
			s.DeepSeekKey = key
			s.KeyFile = ""
		}
		path, err := settingsPath()
		if err == nil {
			err = s.save(path)
		}
		if err != nil {
			f.message = fmt.Sprintf("无法保存：%v", err)
			return
		}
		e.config = s
		e.chat.provider = ""
		e.chat.menu = ui.MenuState{}
		e.chat.available = nil
		e.status = "设置已保存"
		close()
	})))
	return appDialog("settings", "设置", true, close, controls...).Width(650)
}

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	dshgo "github.com/herlanai/omnigo/omniui/plugins/dsh-go"
)

type aiSettings struct {
	Voice                                        voiceSettings `json:",omitzero"`
	Models                                       agentPreferences
	CameraShape                                  string `json:",omitempty"`
	MouseRay, ClickZoom                          bool   `json:",omitempty"`
	Backend                                      string
	CodexPath, ClaudePath, CodeBuddyPath, PiPath string
	PiModel, DSHModel, OllamaModel               string
	DeepSeekKey                                  string `json:",omitempty"`
	KeyFile                                      string `json:",omitempty"` // Compatibility with previously saved settings.
}

func defaultSettings() aiSettings {
	return aiSettings{CameraShape: "rectangle", Backend: "ollama", CodexPath: "codex", ClaudePath: "claude", PiPath: "pi", CodeBuddyPath: "codebuddy", PiModel: "deepseek-flash", DSHModel: "deepseek-flash", OllamaModel: defaultAIModel}
}

func (s aiSettings) validate() error {
	if err := s.Voice.validate(); err != nil {
		return err
	}
	if err := s.choice(s.Backend).validate(); err != nil {
		return err
	}
	switch s.Backend {
	case "ollama":
		if s.OllamaModel == "" || strings.Contains(strings.ToLower(s.OllamaModel), "cloud") {
			return errors.New("请填写本机 Ollama 模型名")
		}
	case "codex", "claude":
		if s.command() == "" {
			return errors.New("请填写 Agent 命令或绝对路径")
		}
	case "codebuddy":
		if s.CodeBuddyPath == "" {
			return errors.New("请填写 CodeBuddy CLI 命令或绝对路径")
		}
	case "pi":
		if s.PiPath == "" || s.PiModel == "" {
			return errors.New("请填写 Pi 命令和模型名")
		}
	case "dsh-go":
		if s.DSHModel == "" {
			return errors.New("请填写 DeepSeek 模型名")
		}
	default:
		return errors.New("未知的 AI 后端")
	}
	return nil
}

func editInput(prompt string, clips []clipAnalysis) ([]byte, error) {
	return json.Marshal(struct {
		Instruction string         `json:"instruction"`
		Clips       []clipAnalysis `json:"clips"`
	}{prompt, clips})
}

func (s aiSettings) requestEdit(ctx context.Context, prompt string, clips []clipAnalysis, client *http.Client) (modelEdit, error) {
	input, err := editInput(prompt, clips)
	if err != nil {
		return modelEdit{}, err
	}
	output, err := s.requestJSON(ctx, instructions, editFormat, input, client)
	if err != nil {
		return modelEdit{}, err
	}
	var draft modelEdit
	if err := json.Unmarshal([]byte(output), &draft); err != nil {
		return modelEdit{}, fmt.Errorf("%s 返回的内容不是有效的剪辑 JSON", s.Backend)
	}
	return draft, nil
}

func (s aiSettings) requestJSON(ctx context.Context, system, schema string, input []byte, client *http.Client) (string, error) {
	if err := s.validate(); err != nil {
		return "", err
	}
	if s.Backend == "ollama" {
		return askOllama(ctx, ollamaChatURL, s.OllamaModel, system, schema, input)
	}
	system += " Return only JSON matching this schema: " + schema
	var err error
	var output string
	var key string
	if s.Backend == "pi" || s.Backend == "dsh-go" {
		key = s.DeepSeekKey
		if key == "" && s.KeyFile != "" {
			file, err := os.Open(s.KeyFile)
			if err != nil {
				return "", fmt.Errorf("打开 DeepSeek 密钥文件：%w", err)
			}
			defer file.Close()
			data, err := io.ReadAll(io.LimitReader(file, 4097))
			if err != nil {
				return "", fmt.Errorf("读取 DeepSeek 密钥文件：%w", err)
			}
			if len(data) > 4096 {
				return "", errors.New("密钥文件过大，请选择仅含 API Key 的文本文件")
			}
			key = strings.TrimSpace(string(data))
			if key == "" {
				return "", errors.New("旧密钥文件为空，请在「设置」的「AI 设置」中填写 API Key")
			}
		}
		if key == "" {
			key = os.Getenv("DEEPSEEK_API_KEY")
		}
	}
	switch s.Backend {
	case "dsh-go":
		if key == "" {
			return "", errors.New("请在设置中填写 DeepSeek API Key，或设置 DEEPSEEK_API_KEY")
		}
		agent, err := dshgo.New(dshgo.Options{DeepSeek: dshgo.DeepSeekOptions{APIKey: key, Client: client}, Model: s.DSHModel, System: system, MaxTokens: 8192})
		if err != nil {
			return "", err
		}
		defer agent.Close()
		result, err := agent.Run(ctx, string(input), nil)
		if err != nil {
			return "", err
		}
		output = result.Text
	case "codex", "claude", "codebuddy", "pi":
		command := s.command()
		args := []string{"-p", "--output-format", "text", "--tools", "", "--strict-mcp-config", "--no-session-persistence", "--system-prompt", system}
		if s.Backend == "codex" {
			args = []string{"exec", "--skip-git-repo-check", "--ephemeral", "--sandbox", "read-only", "-c", "features.shell_tool=false", "-c", "features.apps=false", "-c", "features.hooks=false", "-c", "mcp_servers={}", "--color", "never"}
			input = append([]byte(system+"\nDo not use tools. Input JSON follows:\n"), input...)
		}
		if s.Backend == "pi" {
			args = []string{"-p", "--no-session", "--no-tools", "--no-extensions", "--no-skills", "--no-context-files", "--provider", "deepseek", "--model", s.PiModel, "--system-prompt", system}
		}
		if s.Backend != "pi" {
			args = s.modelArgs(args)
		}
		if s.Backend == "codex" {
			args = append(args, "-")
		}
		output, err = runEditCLI(ctx, command, args, input, key)
		if err != nil {
			return "", err
		}
	}
	output = strings.TrimSpace(output)
	if strings.HasPrefix(output, "```") && strings.HasSuffix(output, "```") {
		_, body, ok := strings.Cut(output, "\n")
		if ok {
			output = strings.TrimSuffix(body, "```")
		}
	}
	return output, nil
}

func (s aiSettings) command() string {
	switch s.Backend {
	case "codex":
		return s.CodexPath
	case "claude":
		return s.ClaudePath
	case "codebuddy":
		return s.CodeBuddyPath
	case "pi":
		return s.PiPath
	}
	return ""
}

func agentDirs() []string {
	home, _ := os.UserHomeDir()
	dirs := filepath.SplitList(os.Getenv("PATH"))
	dirs = append(dirs, filepath.Join(home, ".local", "bin"), "/opt/homebrew/bin", "/usr/local/bin")
	nodes, _ := filepath.Glob(filepath.Join(home, ".nvm", "versions", "node", "*", "bin"))
	slices.Reverse(nodes)
	dirs = append(dirs, nodes...)
	for _, sub := range []string{".npm-global/bin", ".codebuddy/bin", ".local/share/omnimind/codebuddy/node_modules/.bin", ".volta/bin", ".bun/bin", ".local/share/mise/shims", ".asdf/shims"} {
		dirs = append(dirs, filepath.Join(home, sub))
	}
	return append(dirs, "/Applications/ChatGPT.app/Contents/Resources/codex-cli/CodexCLI.app/Contents/MacOS", "/Applications/Codex.app/Contents/Resources", "/Applications/WorkBuddy.app/Contents/Resources/app.asar.unpacked/cli/bin")
}

func agentBinary(command string, dirs []string) (string, error) {
	if filepath.IsAbs(command) {
		return exec.LookPath(command)
	}
	binary := ""
	if strings.Contains(command, "/") {
		return "", errors.New("CLI 请填写命令名或绝对路径")
	}
	for _, dir := range dirs {
		if !filepath.IsAbs(dir) {
			continue
		}
		if p, err := exec.LookPath(filepath.Join(dir, command)); err == nil {
			binary = p
			break
		}
	}
	if binary == "" && command == "codebuddy" {
		if alt, err := agentBinary("codebuddy-code", dirs); err == nil {
			return alt, nil
		}
		if alt, err := agentBinary("cbc", dirs); err == nil {
			if target, err := filepath.EvalSymlinks(alt); err == nil && strings.Contains(strings.ToLower(target), "codebuddy") {
				return alt, nil
			}
		}
	}
	if binary == "" {
		return "", fmt.Errorf("找不到 %s，请在设置中指定 CLI 的绝对路径", command)
	}
	return binary, nil
}

func runEditCLI(ctx context.Context, command string, args []string, input []byte, key string) (string, error) {
	dirs := agentDirs()
	binary, err := agentBinary(command, dirs)
	if err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp("", "omnicut-ai-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH="+strings.Join(append([]string{filepath.Dir(binary)}, dirs...), string(os.PathListSeparator)))
	if key != "" {
		cmd.Env = append(cmd.Env, "DEEPSEEK_API_KEY="+key)
	}
	cmd.Stdin = bytes.NewReader(input)
	cmd.WaitDelay = 2 * time.Second
	var out limitedOutput
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("%s 调用失败，请检查 CLI 登录状态、模型和运行环境：%w", filepath.Base(binary), err)
	}
	return out.buffer.String(), nil
}

type limitedOutput struct{ buffer bytes.Buffer }

func (b *limitedOutput) Write(data []byte) (int, error) {
	if len(data) > 1<<20-b.buffer.Len() {
		return 0, errors.New("CLI 响应过大")
	}
	return b.buffer.Write(data)
}

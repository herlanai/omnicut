package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	ui "github.com/herlanai/omnigo/omniui/baseui"
)

type modelChoice struct {
	Model  string
	Effort string
}

type agentPreferences struct {
	Codex, CodeBuddy, Claude modelChoice
}

func (s aiSettings) choice(id string) modelChoice {
	switch id {
	case "codex":
		return s.Models.Codex
	case "codebuddy":
		return s.Models.CodeBuddy
	case "claude":
		return s.Models.Claude
	case "ollama":
		return modelChoice{Model: s.OllamaModel}
	case "pi":
		return modelChoice{Model: s.PiModel}
	case "dsh-go":
		return modelChoice{Model: s.DSHModel}
	}
	return modelChoice{}
}

func (s *aiSettings) setChoice(id string, v modelChoice) {
	switch id {
	case "codex":
		s.Models.Codex = v
	case "codebuddy":
		s.Models.CodeBuddy = v
	case "claude":
		s.Models.Claude = v
	case "ollama":
		s.OllamaModel = v.Model
	case "pi":
		s.PiModel = v.Model
	case "dsh-go":
		s.DSHModel = v.Model
	}
}

var modelID = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_./:+@-]{0,159}$`)
var levels = []string{"low", "medium", "high"}

func effortLabel(id string) string {
	switch id {
	case "low":
		return "低"
	case "medium":
		return "中"
	case "high":
		return "高"
	}
	return "默认"
}

func (v modelChoice) validate() error {
	if v.Model != "" && !modelID.MatchString(v.Model) {
		return errors.New("请填写有效的模型 ID")
	}
	if v.Effort != "" && !slices.Contains(levels, v.Effort) {
		return errors.New("不支持的推理强度")
	}
	return nil
}

func (s aiSettings) modelArgs(args []string) []string {
	v := s.choice(s.Backend)
	if v.Model != "" {
		args = append(args, "--model", v.Model)
	}
	if v.Effort != "" {
		if s.Backend == "codex" {
			args = append(args, "-c", "model_reasoning_effort="+v.Effort)
		} else {
			args = append(args, "--effort", v.Effort)
		}
	}
	return args
}

type modelEntry struct {
	ID      string
	Efforts []string
}

func codexCatalog(r io.Reader) []modelEntry {
	var cache struct {
		Models []struct {
			Slug       string
			Visibility string
			Levels     []struct{ Effort string } `json:"supported_reasoning_levels"`
		}
	}
	if json.NewDecoder(io.LimitReader(r, 8<<20)).Decode(&cache) != nil {
		return nil
	}
	var entries []modelEntry
	seen := map[string]bool{}
	for _, m := range cache.Models {
		if m.Visibility == "hide" || !modelID.MatchString(m.Slug) || seen[m.Slug] {
			continue
		}
		seen[m.Slug] = true
		entry := modelEntry{ID: m.Slug}
		for _, level := range m.Levels {
			entry.Efforts = append(entry.Efforts, level.Effort)
		}
		entries = append(entries, entry)
	}
	return entries
}

// CodeBuddy lists account-independent model IDs in its local CLI help.
func buddyCatalog(help string) []modelEntry {
	var entries []modelEntry
	seen := map[string]bool{}
	for _, line := range strings.Split(help, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "--model ") {
			continue
		}
		_, rest, ok := strings.Cut(line, "Currently supported: (")
		if !ok {
			continue
		}
		ids, _, _ := strings.Cut(rest, ")")
		for _, id := range strings.Split(ids, ",") {
			id = strings.TrimSpace(id)
			if modelID.MatchString(id) && !seen[id] {
				entries = append(entries, modelEntry{id, levels})
				seen[id] = true
			}
		}
	}
	return entries
}

func modelCatalog(id string) []modelEntry {
	var entries []modelEntry
	switch id {
	case "codex":
		dir := os.Getenv("CODEX_HOME")
		if dir == "" {
			home, _ := os.UserHomeDir()
			dir = filepath.Join(home, ".codex")
		}
		f, err := os.Open(filepath.Join(dir, "models_cache.json"))
		if err == nil {
			defer f.Close()
			entries = codexCatalog(f)
		}
	case "claude":
		entries = []modelEntry{{"sonnet", levels}, {"opus", levels}, {"haiku", nil}}
	case "codebuddy":
		for _, name := range []string{"fast-model", "balanced-model", "primary-model", "deep-model"} {
			entries = append(entries, modelEntry{name, levels})
		}
	}
	return entries
}

type modelPicker struct {
	backend string
	choice  modelChoice
	entries []modelEntry
	search  *ui.TextBuffer
	scroll  ui.ScrollState
	message string
}

func (e *editor) openModels() {
	id := e.chat.provider
	v := e.config.choice(id)
	entries := modelCatalog(id)
	if v.Model != "" && !slices.ContainsFunc(entries, func(m modelEntry) bool { return m.ID == v.Model }) {
		entries = append(entries, modelEntry{v.Model, levels})
	}
	p := &modelPicker{backend: id, choice: v, entries: entries, search: ui.NewTextBuffer("")}
	p.selectModel(v.Model)
	e.chat.picker = p
	if id == "codebuddy" && e.env.RunTask != nil {
		command, parent := e.config.CodeBuddyPath, e.ctx
		e.env.RunTask(func() func() {
			ctx, cancel := context.WithTimeout(parent, 4*time.Second)
			defer cancel()
			help, err := runEditCLI(ctx, command, []string{"--help"}, nil, "")
			if err != nil {
				return nil
			}
			found := buddyCatalog(help)
			return func() {
				if e.chat.picker != p {
					return
				}
				for _, m := range found {
					if !slices.ContainsFunc(p.entries, func(entry modelEntry) bool { return entry.ID == m.ID }) {
						p.entries = append(p.entries, m)
					}
				}
			}
		})
	}
}

func (p *modelPicker) supportsEffort() bool {
	return p.backend == "codex" || p.backend == "claude" || p.backend == "codebuddy"
}

func (p *modelPicker) supports(level string) bool {
	if level == "" {
		return true
	}
	if !p.supportsEffort() {
		return false
	}
	for _, m := range p.entries {
		if m.ID == p.choice.Model {
			return slices.Contains(m.Efforts, level)
		}
	}
	return slices.Contains(levels, level)
}

func (p *modelPicker) selectModel(id string) {
	p.choice.Model = id
	if !p.supports(p.choice.Effort) {
		p.choice.Effort = ""
	}
	p.message = ""
}

func (e *editor) modelPopup() *ui.Element {
	p := e.chat.picker
	close := func() { e.chat.picker = nil }
	if p == nil {
		return ui.Popover("model-popup", "chat-model", false, nil)
	}
	query := strings.TrimSpace(p.search.String())
	rows := []*ui.Element{}
	add := func(id, label string) {
		if id == p.choice.Model {
			label = "✓  " + label
		}
		b := action("model-option-"+id, label, 0, false, func() { p.selectModel(id); p.search.Set(""); p.scroll.Y = 0 }).Height(28).Variant(ui.Ghost).FontSize(12)
		if id == p.choice.Model {
			b.Variant(ui.Secondary)
		}
		rows = append(rows, b)
	}
	if p.supportsEffort() && query == "" {
		add("", "跟随助手默认模型")
	}
	exact := false
	for _, m := range p.entries {
		if strings.Contains(strings.ToLower(m.ID), strings.ToLower(query)) {
			add(m.ID, shortName(m.ID, 31))
		}
		exact = exact || m.ID == query
	}
	if !exact && modelID.MatchString(query) {
		add(query, "使用 "+shortName(query, 26))
	}
	if len(rows) == 0 {
		rows = append(rows, label("model-none", "请输入有效的模型 ID"))
	}
	name := p.backend
	for _, opt := range backendOptions {
		if opt.ID == p.backend {
			name = opt.Label
			break
		}
	}
	content := []*ui.Element{
		title("model-heading", "选择模型 · "+name),
		ui.Input("model-search", "搜索或输入模型 ID", p.search).Placeholder("搜索或输入模型 ID"),
		ui.ScrollArea("model-list", &p.scroll, rows...).Gap(2).Height(124),
	}
	if p.supportsEffort() {
		var buttons []*ui.Element
		for _, level := range []string{"", "low", "medium", "high"} {
			b := action("effort-"+level, effortLabel(level), 0, !p.supports(level), func() { p.choice.Effort = level }).Grow(1).Height(28)
			if p.choice.Effort != level {
				b.Variant(ui.Secondary)
			}
			buttons = append(buttons, b)
		}
		content = append(content, label("effort-heading", "推理强度"), ui.Row("effort-levels", buttons...).Height(28).Gap(4))
	}
	if p.message != "" {
		content = append(content, label("model-error", p.message).Wrap(true))
	}
	apply := func() {
		s := e.config
		s.setChoice(p.backend, p.choice)
		active := s
		active.Backend = p.backend
		err := active.validate()
		if err == nil {
			var path string
			path, err = settingsPath()
			if err == nil {
				err = s.save(path)
			}
		}
		if err != nil {
			p.message = err.Error()
			return
		}
		e.config = s
		e.chat.notice = ""
		close()
	}
	content = append(content, ui.Row("model-actions", label("model-current", shortName(p.choice.Model, 18)).Grow(1).Height(32), action("model-cancel", "取消", 54, false, close).Variant(ui.Ghost), action("model-apply", "应用", 58, query != "", apply)).Gap(4))
	return ui.Popover("model-popup", "chat-model", true, close, content...).Width(300).Placement(ui.Above).AutoFocus("model-search")
}

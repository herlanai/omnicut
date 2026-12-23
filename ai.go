package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	defaultAIModel = "qwen3.5:0.8b"
	ollamaChatURL  = "http://127.0.0.1:11434/api/chat"
	maxAIClips     = 40
)

type cutRange struct {
	StartMS int64 `json:"start_ms"`
	EndMS   int64 `json:"end_ms"`
}

type clipAnalysis struct {
	Clip        int        `json:"clip"`
	DurationMS  int64      `json:"duration_ms"`
	Kind        string     `json:"kind"`
	HasAudio    bool       `json:"has_audio"`
	Silences    []cutRange `json:"silences,omitempty"`
	SceneCutsMS []int64    `json:"scene_cuts_ms,omitempty"`
}

type plannedCut struct {
	Clip int `json:"clip"`
	cutRange
}

type modelEdit struct {
	Summary string       `json:"summary"`
	Cuts    []plannedCut `json:"cuts"`
}

type editPlan struct {
	Summary string
	Clips   []clip
}

func (p editPlan) duration() time.Duration {
	return (project{Clips: p.Clips}).duration()
}

var signal = regexp.MustCompile(`silence_(start|end):\s*(-?\d+(?:\.\d+)?)|\bpts_time:\s*(-?\d+(?:\.\d+)?)`)

func analyzeClip(ctx context.Context, ffmpeg string, m media, c clip, index int) (clipAnalysis, error) {
	return analyzeSignals(ctx, ffmpeg, m, c, index, false)
}

// Rough cuts sample five frames per second. Timeline splits need original frame timestamps.
func analyzeSignals(ctx context.Context, ffmpeg string, m media, c clip, index int, scenesOnly bool) (clipAnalysis, error) {
	result := clipAnalysis{Clip: index, DurationMS: c.length().Milliseconds(), Kind: "image", HasAudio: m.Audio}
	if m.Still {
		return result, nil
	}
	args := []string{"-nostdin", "-hide_banner", "-nostats", "-ss", seconds(c.In), "-t", seconds(c.length()), "-i", m.Path}
	result.Kind = "audio"
	if !m.AudioOnly {
		result.Kind = "video"
		filter := "scale=320:-2,"
		if !scenesOnly {
			filter += "fps=5,"
		}
		args = append(args, "-map", "0:V:0", "-vf", filter+"select='gt(scene,0.35)',showinfo")
	}
	if m.Audio && !scenesOnly {
		args = append(args, "-map", "0:a:0", "-af", "silencedetect=noise=-35dB:d=0.35")
	}
	args = append(args, "-f", "null", "-")
	output, err := exec.CommandContext(ctx, ffmpeg, args...).CombinedOutput()
	if err != nil {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		diagnostic := strings.TrimSpace(string(output))
		if diagnostic != "" {
			lines := strings.Split(diagnostic, "\n")
			diagnostic = strings.Join(lines[max(0, len(lines)-3):], " · ")
			return result, fmt.Errorf("无法分析片段 %d（%s）：%s：%w", index, m.name(), shortName(diagnostic, 240), err)
		}
		return result, fmt.Errorf("无法分析片段 %d（%s）：%w", index, m.name(), err)
	}
	result.Silences, result.SceneCutsMS = parseSignals(string(output), result.DurationMS)
	return result, nil
}

func parseSignals(output string, durationMS int64) ([]cutRange, []int64) {
	var silence []cutRange
	var scenes []int64
	var silenceStart int64 = -1
	ms := func(value string) int64 {
		s, _ := strconv.ParseFloat(value, 64)
		return min(durationMS, max(0, int64(s*1000+.5)))
	}
	for _, match := range signal.FindAllStringSubmatch(output, -1) {
		switch match[1] {
		case "start":
			silenceStart = ms(match[2])
		case "end":
			end := ms(match[2])
			if silenceStart >= 0 && end > silenceStart {
				silence = append(silence, cutRange{silenceStart, end})
			}
			silenceStart = -1
		default:
			cut := ms(match[3])
			if cut > 0 && cut < durationMS {
				scenes = append(scenes, cut)
			}
		}
	}
	if silenceStart >= 0 && silenceStart < durationMS {
		silence = append(silence, cutRange{silenceStart, durationMS})
	}
	return silence, scenes
}

func makeEditPlan(ctx context.Context, ffmpeg string, config aiSettings, prompt string, p project, progress func(string, *clip) error) (editPlan, error) {
	sources, inputs, err := analyzeTimeline(ctx, ffmpeg, p, progress)
	if err != nil {
		return editPlan{}, err
	}
	if progress != nil {
		if err := progress(fmt.Sprintf("%s 正在编排 %d 个片段", config.Backend, len(inputs)), nil); err != nil {
			return editPlan{}, err
		}
	}
	draft, err := config.requestEdit(ctx, prompt, inputs, nil)
	if err != nil {
		return editPlan{}, err
	}
	return resolveEdit(sources, draft)
}

func analyzeTimeline(ctx context.Context, ffmpeg string, p project, progress func(string, *clip) error) ([]clip, []clipAnalysis, error) {
	sources := p.Clips
	if len(sources) == 0 {
		sources = make([]clip, 0, len(p.Media))
		for i, m := range p.Media {
			if m.AudioOnly {
				continue
			}
			sources = append(sources, clip{Source: i, Out: m.Duration})
		}
	}
	if err := p.validateTimeline(sources); err != nil {
		return nil, nil, err
	}
	if len(sources) == 0 {
		return nil, nil, errors.New("没有可剪辑的素材")
	}
	if len(sources) > maxAIClips || (project{Clips: sources}).duration() > 20*time.Minute {
		return nil, nil, errors.New("AI 粗剪每次支持 40 个以内的片段，合计最多 20 分钟")
	}
	var inputs []clipAnalysis
	signals := 0
	for i, c := range sources {
		if progress != nil {
			if err := progress(fmt.Sprintf("分析素材 %d/%d · %s", i+1, len(sources), p.Media[c.Source].name()), &c); err != nil {
				return nil, nil, err
			}
		}
		analysis, err := analyzeClip(ctx, ffmpeg, p.Media[c.Source], c, i+1)
		if err != nil {
			return nil, nil, err
		}
		signals += len(analysis.Silences) + len(analysis.SceneCutsMS)
		if signals > 300 {
			return nil, nil, errors.New("检测到的剪辑点过多，请缩短待粗剪的时间线")
		}
		inputs = append(inputs, analysis)
	}
	return sources, inputs, nil
}

const editFormat = `{
	"type":"object","required":["summary","cuts"],"additionalProperties":false,
	"properties":{
		"summary":{"type":"string"},
		"cuts":{"type":"array","minItems":1,"maxItems":120,"items":{
			"type":"object","required":["clip","start_ms","end_ms"],"additionalProperties":false,
			"properties":{"clip":{"type":"integer","minimum":1},"start_ms":{"type":"integer","minimum":0},"end_ms":{"type":"integer","minimum":40}}
		}}
	}
}`

const instructions = `You create rough video edits from measured clip metadata. Respond in the requested JSON schema. Explain the edit briefly in Chinese. cuts is the playback order, and includes only the ranges to keep. The clip field is the 1-based ID given in the input. All start_ms and end_ms values are integers relative to the start of that input clip, with 0 <= start_ms < end_ms <= duration_ms and at least 40 ms per range. Keep the existing order unless the user asks to reorder. When removing pauses, use the reported silence ranges and keep short margins to avoid abrupt cuts. When choosing shots, use scene cuts as candidate boundaries. Respect any requested total length. You did not see the images or hear what was said and may not claim to identify visual subjects or speech topics. Retain one valid range when the available evidence cannot support a requested edit.`

func askOllama(ctx context.Context, endpoint, model, system, schema string, input []byte) (string, error) {
	request, err := json.Marshal(map[string]any{
		"model": model, "stream": false, "think": false, "format": json.RawMessage(schema),
		"options": map[string]any{"temperature": 0, "num_ctx": 8192},
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": string(input)},
		},
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(request))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	// Keep the clip metadata on the local service even if it returns a redirect.
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", errors.New("无法连接本机 Ollama，请先启动 Ollama")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", fmt.Errorf("Ollama 找不到模型 %s，请先安装该模型", model)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("本机 Ollama 请求失败（HTTP %d）", resp.StatusCode)
	}
	var result struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil {
		return "", fmt.Errorf("无法读取 AI 响应：%w", err)
	}
	return result.Message.Content, nil
}

func resolveEdit(sources []clip, draft modelEdit) (editPlan, error) {
	if len(draft.Cuts) == 0 || len(draft.Cuts) > 120 {
		return editPlan{}, errors.New("AI 返回的片段数量无效，原时间线已保留")
	}
	plan := editPlan{Summary: shortName(strings.TrimSpace(draft.Summary), 200)}
	for _, c := range draft.Cuts {
		if c.Clip < 1 || c.Clip > len(sources) {
			return editPlan{}, errors.New("AI 返回了不存在的片段，原时间线已保留")
		}
		source := sources[c.Clip-1]
		if c.StartMS < 0 || c.EndMS > source.length().Milliseconds() || c.EndMS < 40 || c.StartMS > c.EndMS-40 {
			return editPlan{}, errors.New("AI 返回了越界或过短的剪辑点，原时间线已保留")
		}
		plan.Clips = append(plan.Clips, clip{
			Source: source.Source,
			In:     source.In + time.Duration(c.StartMS)*time.Millisecond,
			Out:    source.In + time.Duration(c.EndMS)*time.Millisecond,
		})
	}
	if plan.duration() > 20*time.Minute {
		return editPlan{}, errors.New("AI 方案超过 20 分钟，原时间线已保留")
	}
	return plan, nil
}

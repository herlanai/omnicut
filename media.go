package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/image/draw"
)

var (
	durationPattern   = regexp.MustCompile(`Duration: (\d+):(\d+):(\d+(?:\.\d+)?)`)
	dimensionsPattern = regexp.MustCompile(`Video:[^\r\n]*?\b(\d{2,5})x(\d{2,5})\b`)
)

// Resolve CLI symlinks before looking up signed helpers inside the app bundle.
func appExecutable() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}

func findFFmpeg() string {
	paths := []string{os.Getenv("OMNICUT_FFMPEG")}
	if executable, err := appExecutable(); err == nil {
		dir := filepath.Dir(executable)
		if filepath.Base(dir) == "MacOS" && filepath.Base(filepath.Dir(dir)) == "Contents" {
			paths = append(paths, filepath.Join(dir, "..", "Helpers", "ffmpeg"))
		}
	}
	for _, path := range append(paths, "/opt/homebrew/bin/ffmpeg", "/usr/local/bin/ffmpeg", "ffmpeg") {
		if binary, err := exec.LookPath(path); err == nil {
			return binary
		}
	}
	return ""
}

func inspect(ctx context.Context, ffmpeg, path string) (media, error) {
	m := media{Path: path}
	if !filepath.IsAbs(path) {
		return m, errors.New("素材路径必须是本地绝对路径")
	}
	info, err := os.Stat(path)
	if err != nil {
		return m, err
	}
	if !info.Mode().IsRegular() {
		return m, errors.New("素材必须是常规文件")
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg":
		file, err := os.Open(path)
		if err != nil {
			return m, err
		}
		defer file.Close()
		config, _, err := image.DecodeConfig(file)
		if err != nil {
			return m, err
		}
		if int64(config.Width)*int64(config.Height) > 60_000_000 {
			return m, errors.New("图片超过 6000 万像素")
		}
		if _, err := file.Seek(0, 0); err != nil {
			return m, err
		}
		source, _, err := image.Decode(file)
		if err != nil {
			return m, err
		}
		m.Still, m.Duration = true, 3*time.Second
		m.Width, m.Height = config.Width, config.Height
		factor := min(1, 640/float64(max(m.Width, m.Height)))
		poster := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(m.Width)*factor)), max(1, int(float64(m.Height)*factor))))
		draw.ApproxBiLinear.Scale(poster, poster.Bounds(), source, source.Bounds(), draw.Src, nil)
		m.Poster = poster
		return m, nil
	}
	if ffmpeg == "" {
		return m, errors.New("未找到 FFmpeg，请使用内置 FFmpeg 的安装包，或设置 OMNICUT_FFMPEG")
	}
	// Read input metadata and decode the poster in one process.
	cmd := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-hide_banner", "-nostats", "-i", path,
		"-map", "0:V:0", "-an", "-sn", "-vf", "scale=640:360:force_original_aspect_ratio=decrease",
		"-frames:v", "1", "-f", "image2pipe", "-c:v", "mjpeg", "pipe:1")
	m.AudioOnly = slices.Contains(musicExtensions, strings.ToLower(strings.TrimPrefix(filepath.Ext(path), ".")))
	if m.AudioOnly {
		cmd = exec.CommandContext(ctx, ffmpeg, "-nostdin", "-hide_banner", "-nostats", "-i", path, "-map", "0:a:0", "-frames:a", "1", "-f", "null", "-")
	}
	var diagnostics bytes.Buffer
	cmd.Stderr = &diagnostics
	data, err := cmd.Output()
	if ctx.Err() != nil {
		return m, ctx.Err()
	}
	if err != nil {
		if m.AudioOnly {
			return m, fmt.Errorf("无法解码音乐：%w", err)
		}
		if strings.Contains(diagnostics.String(), "matches no streams") {
			return m, errors.New("文件中没有视频轨道")
		}
		return m, fmt.Errorf("无法解码视频首帧，请检查文件是否完整：%w", err)
	}
	input, _, _ := strings.Cut(diagnostics.String(), "Stream mapping:")
	duration := durationPattern.FindStringSubmatch(input)
	size := dimensionsPattern.FindStringSubmatch(input)
	if duration == nil || (!m.AudioOnly && size == nil) {
		return m, errors.New("无法读取素材时长或画面尺寸")
	}
	hours, _ := strconv.Atoi(duration[1])
	minutes, _ := strconv.Atoi(duration[2])
	seconds, _ := strconv.ParseFloat(duration[3], 64)
	m.Duration = time.Duration(hours)*time.Hour + time.Duration(minutes)*time.Minute + time.Duration(seconds*float64(time.Second))
	if m.Duration <= 0 {
		return m, errors.New("素材时长必须大于零")
	}
	if m.AudioOnly {
		m.Audio = true
		return m, nil
	}
	m.Width, _ = strconv.Atoi(size[1])
	m.Height, _ = strconv.Atoi(size[2])
	m.Audio = strings.Contains(input, "Audio:")
	poster, _, err := image.Decode(bytes.NewReader(data))
	m.Poster = poster
	if err != nil {
		return m, fmt.Errorf("无法读取视频缩略图：%w", err)
	}
	return m, nil
}

func seconds(value time.Duration) string { return strconv.FormatFloat(value.Seconds(), 'f', 6, 64) }

func videoFrame(ctx context.Context, ffmpeg, path string, at time.Duration) (image.Image, error) {
	return scaledVideoFrame(ctx, ffmpeg, path, at, "640:360")
}

func scaledVideoFrame(ctx context.Context, ffmpeg, path string, at time.Duration, size string) (image.Image, error) {
	cmd := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-v", "error", "-ss", seconds(at),
		"-i", path, "-map", "0:V:0", "-an", "-sn", "-vf", "scale="+size+":force_original_aspect_ratio=decrease",
		"-frames:v", "1", "-f", "image2pipe", "-c:v", "mjpeg", "pipe:1")
	data, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	frame, _, err := image.Decode(bytes.NewReader(data))
	return frame, err
}

type exportPreset struct {
	name, extension string
	width, height   int
}

var (
	exportMP3      = exportPreset{name: "MP3 音频", extension: "mp3"}
	export4K       = exportPreset{"MP4 4K", "mp4", 3840, 2160}
	exportPortrait = exportPreset{"MP4 竖屏", "mp4", 1080, 1920}
	exportSquare   = exportPreset{"MP4 方形", "mp4", 1080, 1080}
	export1080p    = exportPreset{"MP4 1080p", "mp4", 1920, 1080}
	export720p     = exportPreset{"MP4 720p", "mp4", 1280, 720}
)

// Resolution presets specify the short edge, including for portrait canvases.
func (p exportPreset) forCanvas(r aspectRatio) exportPreset {
	short := min(p.width, p.height)
	unit := short / min(r.width, r.height)
	p.width, p.height = unit*r.width, unit*r.height
	return p
}

func (p exportPreset) videoFilter(fps int) string {
	return fmt.Sprintf("fps=%d,scale=%d:%d:force_original_aspect_ratio=decrease:force_divisible_by=2,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,setsar=1",
		fps, p.width, p.height, p.width, p.height)
}

func encode(ctx context.Context, ffmpeg, destination string, p project, preset exportPreset) error {
	return (delivery{end: p.duration()}).encode(ctx, ffmpeg, destination, p, preset)
}

func (d delivery) encode(ctx context.Context, ffmpeg, destination string, p project, preset exportPreset) error {
	if err := p.validateTimeline(p.Clips); err != nil {
		return err
	}
	if err := p.validateOverlays(); err != nil {
		return err
	}
	if p.duration() == 0 {
		return errors.New("时间线为空")
	}
	if target, err := os.Stat(destination); err == nil {
		for _, m := range p.Media {
			if source, err := os.Stat(m.Path); err == nil && os.SameFile(target, source) {
				return errors.New("导出路径与源素材相同")
			}
		}
	}
	if d.start < 0 || d.end <= d.start || d.end > p.duration() {
		return errors.New("导出区间无效")
	}
	if preset.extension == "srt" || preset.extension == "vtt" {
		lines := d.captions(p)
		if len(lines) == 0 {
			return errors.New("区间内没有字幕")
		}
		return writeProject(destination, subtitleData(p.Captions, lines, preset.extension == "vtt"))
	}
	dir, err := os.MkdirTemp(filepath.Dir(destination), ".omnicut-export-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	var files strings.Builder
	for i, span := range p.renderIntervals() {
		span.start = max(span.start, d.start)
		span.end = min(span.end, d.end)
		if span.end <= span.start {
			continue
		}
		extension := "mp4"
		if preset.extension == "mp3" {
			extension = "wav"
		}
		args := p.segmentArgs(preset, span)
		name := fmt.Sprintf("segment-%06d.%s", i, extension)
		args = append(args, name)
		if err := runFFmpeg(ctx, ffmpeg, dir, args...); err != nil {
			return fmt.Errorf("片段 %d：%w", i+1, err)
		}
		fmt.Fprintf(&files, "file '%s'\n", name)
	}
	if err := os.WriteFile(filepath.Join(dir, "segments.txt"), []byte(files.String()), 0600); err != nil {
		return err
	}
	output := "output." + preset.extension
	args, err := p.exportStreams(ctx, ffmpeg, dir, preset, d)
	if err != nil {
		return err
	}
	if err := runFFmpeg(ctx, ffmpeg, dir, append(args, output)...); err != nil {
		return err
	}
	return os.Rename(filepath.Join(dir, output), destination)
}

// Join lossless segments before MP3 encoding to avoid encoder padding at cuts.
func audioSegment(m media, c clip) []string {
	args := []string{"-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo"}
	if m.Audio {
		args = []string{"-ss", seconds(c.In), "-i", m.Path}
	}
	return append(args, "-map", "0:a:0", "-vn", "-af", "apad", "-t", seconds(c.length()), "-ar", "48000", "-ac", "2", "-c:a", "pcm_s16le")
}

func (preset exportPreset) videoSegment(m media, c clip, fps int) []string {
	args := []string{"-ss", seconds(c.In), "-i", m.Path}
	if m.Still {
		args = []string{"-loop", "1", "-framerate", strconv.Itoa(fps), "-i", m.Path}
	}
	audio := "0:a:0"
	if !m.Audio {
		args = append(args, "-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo")
		audio = "1:a:0"
	}
	args = append(args, "-map", "0:V:0", "-map", audio, "-t", seconds(c.length()),
		"-vf", preset.videoFilter(fps),
		"-af", "apad", "-ar", "48000", "-ac", "2", "-c:a", "aac",
		"-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p")
	return args
}

func runFFmpeg(ctx context.Context, ffmpeg, dir string, args ...string) error {
	cmd := exec.CommandContext(ctx, ffmpeg, append([]string{"-nostdin", "-v", "error"}, args...)...)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil && len(output) > 0 {
		return errors.New(strings.TrimSpace(string(output)))
	}
	return err
}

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
	"strconv"
	"strings"
	"time"

	"golang.org/x/image/draw"
)

var (
	durationPattern   = regexp.MustCompile(`Duration: (\d+):(\d+):(\d+(?:\.\d+)?)`)
	dimensionsPattern = regexp.MustCompile(`Video:[^\r\n]*?\b(\d{2,5})x(\d{2,5})\b`)
)

func findFFmpeg() string {
	for _, path := range []string{os.Getenv("OMNICUT_FFMPEG"), "/opt/homebrew/bin/ffmpeg", "/usr/local/bin/ffmpeg", "ffmpeg"} {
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
		return m, errors.New("视频导入需要 FFmpeg")
	}
	// FFmpeg reports stream metadata when invoked without an output.
	cmd := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-hide_banner", "-i", path)
	cmd.Env = append(os.Environ(), "AV_LOG_FORCE_NOCOLOR=1")
	output, _ := cmd.CombinedOutput()
	duration := durationPattern.FindStringSubmatch(string(output))
	size := dimensionsPattern.FindStringSubmatch(string(output))
	if duration == nil || size == nil {
		return m, errors.New("无法读取视频时长或画面尺寸")
	}
	hours, _ := strconv.Atoi(duration[1])
	minutes, _ := strconv.Atoi(duration[2])
	seconds, _ := strconv.ParseFloat(duration[3], 64)
	m.Duration = time.Duration(hours)*time.Hour + time.Duration(minutes)*time.Minute + time.Duration(seconds*float64(time.Second))
	if m.Duration <= 0 {
		return m, errors.New("视频时长必须大于零")
	}
	m.Width, _ = strconv.Atoi(size[1])
	m.Height, _ = strconv.Atoi(size[2])
	m.Audio = bytes.Contains(output, []byte("Audio:"))
	poster, err := videoFrame(ctx, ffmpeg, path, 0)
	m.Poster = poster
	return m, err
}

func seconds(value time.Duration) string { return strconv.FormatFloat(value.Seconds(), 'f', 6, 64) }

func videoFrame(ctx context.Context, ffmpeg, path string, at time.Duration) (image.Image, error) {
	cmd := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-v", "error", "-ss", seconds(at),
		"-i", path, "-an", "-sn", "-vf", "scale=640:360:force_original_aspect_ratio=decrease",
		"-frames:v", "1", "-f", "image2pipe", "-c:v", "mjpeg", "pipe:1")
	data, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	frame, _, err := image.Decode(bytes.NewReader(data))
	return frame, err
}

type exportPreset struct {
	name          string
	width, height int
}

var (
	export1080p = exportPreset{"1080p", 1920, 1080}
	export720p  = exportPreset{"720p", 1280, 720}
)

func (p exportPreset) videoFilter() string {
	return fmt.Sprintf("fps=30,scale=%d:%d:force_original_aspect_ratio=decrease:force_divisible_by=2,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,setsar=1",
		p.width, p.height, p.width, p.height)
}

func encode(ctx context.Context, ffmpeg, destination string, p project, preset exportPreset) error {
	if target, err := os.Stat(destination); err == nil {
		for _, m := range p.Media {
			if source, err := os.Stat(m.Path); err == nil && os.SameFile(target, source) {
				return errors.New("导出路径与源素材相同")
			}
		}
	}
	dir, err := os.MkdirTemp(filepath.Dir(destination), ".omnicut-export-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	var files strings.Builder
	for i, c := range p.Clips {
		m := p.Media[c.Source]
		name := fmt.Sprintf("segment-%06d.mp4", i)
		args := []string{"-ss", seconds(c.In), "-i", m.Path}
		if m.Still {
			args = []string{"-loop", "1", "-framerate", "30", "-i", m.Path}
		}
		audio := "0:a:0"
		if !m.Audio {
			args = append(args, "-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo")
			audio = "1:a:0"
		}
		args = append(args, "-map", "0:v:0", "-map", audio, "-t", seconds(c.length()),
			"-vf", preset.videoFilter(),
			"-af", "apad", "-ar", "48000", "-ac", "2", "-c:a", "aac",
			"-c:v", "libx264", "-preset", "veryfast", "-pix_fmt", "yuv420p", name)
		if err := runFFmpeg(ctx, ffmpeg, dir, args...); err != nil {
			return fmt.Errorf("片段 %d：%w", i+1, err)
		}
		fmt.Fprintf(&files, "file '%s'\n", name)
	}
	if err := os.WriteFile(filepath.Join(dir, "segments.txt"), []byte(files.String()), 0600); err != nil {
		return err
	}
	if err := runFFmpeg(ctx, ffmpeg, dir, "-f", "concat", "-i", "segments.txt", "-c", "copy", "-movflags", "+faststart", "output.mp4"); err != nil {
		return err
	}
	return os.Rename(filepath.Join(dir, "output.mp4"), destination)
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

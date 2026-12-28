package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const voicePackage = "kokoro-int8-multi-lang-v1_1"
const modelBytes = 147052523
const modelDigest = "259c9c8bc906d6078e4e0570421885dabb68b539c2f970fcbb890a58eeaf3e9c"

func voiceModelDir() (string, error) {
	if path := os.Getenv("OMNICUT_KOKORO"); path != "" {
		return filepath.Abs(path)
	}
	path, err := settingsPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(path), "models", voicePackage), nil
}

func voiceInstalled(dir string) bool {
	if dir == "" {
		return false
	}
	for _, file := range []string{"model.int8.onnx", "tokens.txt", "voices.bin", "lexicon-zh.txt", "lexicon-us-en.txt", "number-zh.fst", "date-zh.fst", "phone-zh.fst"} {
		info, err := os.Stat(filepath.Join(dir, file))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return false
		}
	}
	return true
}

func installVoice(ctx context.Context, dir string, progress func(int)) error {
	if voiceInstalled(dir) {
		return nil
	}
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	work, err := os.MkdirTemp(parent, ".voice-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	path := filepath.Join(work, "model.tar.bz2")
	ctx, cancel := context.WithTimeout(ctx, 45*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", "https://api.github.com/repos/k2-fsa/sherpa-onnx/releases/assets/677614055", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/octet-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("模型下载失败，请检查网络并重试：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("模型下载失败：%s", resp.Status)
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	sum := sha256.New()
	writer := io.MultiWriter(file, sum)
	for offset := int64(0); offset < modelBytes; {
		count, err := io.CopyN(writer, resp.Body, min(1<<20, modelBytes-offset))
		if err != nil {
			file.Close()
			return fmt.Errorf("下载中断，请重试：%w", err)
		}
		offset += count
		progress(int(offset * 100 / modelBytes))
	}
	if err = file.Close(); err != nil {
		return err
	}
	if fmt.Sprintf("%x", sum.Sum(nil)) != modelDigest {
		return errors.New("模型校验失败，请重新下载")
	}
	if err = exec.CommandContext(ctx, "/usr/bin/tar", "-xjf", path, "-C", work).Run(); err != nil {
		return fmt.Errorf("模型解压失败：%w", err)
	}
	staged := filepath.Join(work, voicePackage)
	if !voiceInstalled(staged) {
		return errors.New("模型包缺少必要文件")
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = os.Rename(staged, dir); err != nil && !voiceInstalled(dir) {
		return err
	}
	return nil
}

# omnicut

omnicut 是面向 macOS Apple Silicon 的原生视频剪辑应用。窗口由 OmniGo 托管，媒体库、预览、属性和时间线使用 OmniGo 的 `baseui` Go 控件绘制。

## 运行

需要 Go 1.26.6 或更新版本。源码固定到 OmniGo 的 `238a80546291` 提交。使用相邻的 OmniGo 源码副本时，可在 omnicut 根目录建立本地工作区：

```sh
go work init .
go work edit -replace=github.com/herlanai/omnigo=../omnigo
CGO_ENABLED=0 go run .
```

图像导入使用 Go 解码。视频导入、抽帧预览和 MP4 导出需要带 H.264 编码器（`libx264`）的 FFmpeg。程序会检查 Homebrew 常用路径和 `PATH`，也可以通过 `OMNICUT_FFMPEG` 指定可执行文件。

## 剪辑

1. 导入视频或图片，选中素材并点击「添加到时间线」。图片默认占三秒。
2. 拖动播放位置滑块定位，以播放位置分割片段。工具栏可切换片段、前后移动、删除、撤销或重做。
3. 保存为 `.omnicut` 工程。工程记录本地素材文件的路径和剪辑点，重新打开工程时需要保留源文件。
4. 点击「导出 MP4」，选择 1080p（1920 × 1080）或 720p（1280 × 720）。两个规格均为 30 fps，保留视频源的第一条音轨。工作台预览使用静音抽帧。

## AI 粗剪

启动本机 Ollama，安装 `qwen3.5:0.8b`（`ollama pull qwen3.5:0.8b`），也可在粗剪窗口填写已安装的其他本地模型名。导入素材后，点击时间线上的「AI 粗剪」，输入要求，例如「剪掉长停顿，保留原顺序」或「保留每段开头两秒」。有时间线时分析当前片段，空时间线时分析媒体库。生成方案后，点击「应用到时间线」，即可预览、继续手动修改或撤销。

FFmpeg 在本地提取时长、静音区间和镜头切点，Ollama 根据这些信息与剪辑指令生成剪辑点。此版本适合按时长、停顿和镜头切点做粗剪。每次最多分析 40 个片段、合计 20 分钟。

## 打包

```sh
sh scripts/package-macos.sh
```

产物位于 `build/`，包含本地临时签名的 `omnicut.app` 和带 Applications 快捷方式的 Apple Silicon DMG。

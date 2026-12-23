# OmniCut 功能研究 · 100 个开源项目

## 优先解决的工作

一段四十分钟的访谈，剪辑师常常只需要其中两句。先按字幕找句子，点时间码复听，选择这一句的范围，再单独导出视频、音频或字幕，就可以省去手动抄时间码和复制工程。录屏教程则常需要替换旁白、补配乐、切除口误。把生成结果放在独立图层上，原始录制始终可重新使用。

本次单独参考了 [Editroom](https://github.com/robbietilton/Editroom#features) 的区间编辑、标记、台词搜索和响度控制。以下另列 100 个项目。检索 GitHub 的 video-editor、video-editing、subtitles、screen-recorder、ffmpeg、audio-processing、speech-recognition、video-generation 主题及 video editor 描述，按 stars 排序取各查询前 100 条，合计 900 条，按仓库 ID 去重后 762 个。筛选具名许可证、可读取 README 和明确制作环节的仓库。包括剪辑器和支撑录制、字幕、配乐、生成及交付的工具。许可标识取自 GitHub 元数据。

这是公开文档调研，未逐款安装或跑性能对比。表中“已”描述本版 OmniCut 的实现，其余是产品建议。链接指向各项目说明。生成能力使用已有的 OmniGo v0.1.18，未引入清单中的模型权重或服务。

## 本版操作路径

| 工作 | 入口 | 如何验收 |
| --- | --- | --- |
| 找出一句台词 | 自动字幕 → 识别或导入 → 工具 → 台词剪辑 | 搜索原文或译文，点击时间码定位。同一素材使用两次时，只剪去选中的一次 |
| 让助手理解台词 | AI 剪辑中输入 `@字幕` 加要求 | 仅在该次附带相交句子的显示文本及片段内时间，选区限制上下文，操作仍按用户要求执行 |
| 提取片段 | 工具 → 设入点、设出点 → 导出 | 区间内字幕从零计时，勾选项可切回全片 |
| 自动分镜 | 工具 → 按镜头切分主轨 | 分割后总时长相同，能一次撤销 |
| 制作讲解 | 工具 → 生成配乐、旁白或视频 | 生成文件在媒体库可复用，时间线上可独立移动和静音 |
| 多渠道交付 | 导出 → 选择响度与格式 | 默认保留原响度，可选 −14、−16 或 −23 LUFS 目标，提供独立 SRT、WebVTT |

## 后续优先级

1. 长工程优先做按需代理和缓存。以 4K 长素材连续拖动时的首帧延迟、内存峰值和原片导出一致性为验收项。参考 [Kdenlive](https://github.com/KDE/kdenlive) 和 [Shotcut](https://github.com/mltframework/shotcut)。
2. 对话剪辑增加逐词定位、说话人和可对比的变更预览。以删掉同一句的第二次出现、保留前后呼吸、撤销恢复为验收场景。参考 [WhisperX](https://github.com/m-bain/whisperX) 和 [WeftCut](https://github.com/WeftCut/WeftCut)。
3. 录屏保存光标路径、摄像头和缩放参数。以录后重新构图、只导出清洁画面、修改一次点击的缓动为验收场景。参考 [OpenScreen](https://github.com/siddharthvaddem/openscreen)。
4. 交付增加双遍响度测量、峰值复核与多尺寸队列。以同一段访谈的横屏、竖屏、音频和字幕四份输出能复用同一时间范围为验收场景。参考 [Editroom](https://github.com/robbietilton/Editroom#features) 和 [Shutter Encoder](https://github.com/paulpacifico/shutter-encoder)。


## 非线性剪辑与自动化

| 序号 | 项目与来源 | 许可 | 可借鉴的能力 | 在 OmniCut 中的用法 |
| --- | --- | --- | --- | --- |
| 1 | [mltframework/shotcut](https://github.com/mltframework/shotcut#readme) | GPL-3.0 | 多格式原生剪辑与滤镜链 | 把滤镜参数随工程保存，并对比预览和导出帧 |
| 2 | [KDE/kdenlive](https://github.com/KDE/kdenlive#readme) | GPL-3.0 | 多轨编辑、代理媒体与渲染管理 | 优先为高分辨率长素材建立可丢弃的预览代理 |
| 3 | [jliljebl/flowblade](https://github.com/jliljebl/flowblade#readme) | GPL-3.0 | 多种修剪模式与合成工具 | 把覆盖、插入、波纹操作的影响范围画在时间线上 |
| 4 | [olive-editor/olive](https://github.com/olive-editor/olive#readme) | GPL-3.0 | 非线性时间线和节点式合成 | 参数编辑使用同一份可回放的渲染描述 |
| 5 | [Augani/openreel-video](https://github.com/Augani/openreel-video#readme) | MIT | 关键帧、调色与音频效果在同一工作区 | 选中片段后直接显示可动画参数 |
| 6 | [palmier-io/palmier-pro](https://github.com/palmier-io/palmier-pro#readme) | GPL-3.0 | 原生 Mac 剪辑与生成素材集成 | 已接入本地生成，成品进入媒体库和独立图层 |
| 7 | [openfilm/openfilm](https://github.com/openfilm/openfilm#readme) | MIT | 可以指向时间、字幕或片段给代理下要求 | 已把选区、打点和可选字幕交给剪辑助手 |
| 8 | [walterlow/freecut](https://github.com/walterlow/freecut#readme) | MIT | 浏览器本地多轨编辑和预览 | 缩略图解码按可视范围分配预算 |
| 9 | [Hao0321/Editkin](https://github.com/Hao0321/Editkin#readme) | GPL-3.0 | 手工与自动操作共享结构化编辑图 | 将助手操作记录升级为可逐项审查的变更 |
| 10 | [ronak-create/FableCut](https://github.com/ronak-create/FableCut#readme) | MIT | JSON 时间线可由外部代理编辑 | 提供受限操作白名单和只读工程摘要 |
| 11 | [WeftCut/WeftCut](https://github.com/WeftCut/WeftCut#readme) | MIT | AI 修改前后可以比较时间线差别 | 在应用计划前标出删减时长和受影响轨道 |
| 12 | [devhyper/open-video-editor](https://github.com/devhyper/open-video-editor#readme) | GPL-3.0 | 移动端集中提供裁切、旋转与缩放 | 为竖屏素材增加单击旋转和适配 |
| 13 | [owickstrom/komposition](https://github.com/owickstrom/komposition#readme) | MPL-2.0 | 以录屏讲解为中心的编辑流程 | 按重录、停顿和演示步骤组织片段 |
| 14 | [mifi/lossless-cut](https://github.com/mifi/lossless-cut#readme) | GPL-2.0 | 标记区间并按片段无损提取 | 已加入入出点和范围导出，关键帧直拷贝可另做 |
| 15 | [jub0t/Concat](https://github.com/jub0t/Concat#readme) | AGPL-3.0 | 多平台剪辑和 MCP 自动化 | 将手动操作与 AI 指令映射到相同撤销单元 |
| 16 | [mifi/editly](https://github.com/mifi/editly#readme) | MIT | 声明式描述片段、转场与音轨 | 把常用片头和片尾存成参数模板 |
| 17 | [tnfe/FFCreator](https://github.com/tnfe/FFCreator#readme) | MIT | 通过场景和元素批量合成短视频 | 将素材占位、时长和标题做成可复用配置 |
| 18 | [ozmartian/vidcutter](https://github.com/ozmartian/vidcutter#readme) | GPL-3.0 | 快速选择片段并拼接 | 增加多个选区排队输出和统一命名 |
| 19 | [b-editor/beutl](https://github.com/b-editor/beutl#readme) | MIT | 节点、关键帧和缓动曲线 | 先以透明度和位置为可复用关键帧通道 |
| 20 | [dfaker/WebmGenerator](https://github.com/dfaker/WebmGenerator#readme) | MPL-2.0 | 选择多个子片段并组合滤镜 | 提供多区间候选列表与批量预览 |
| 21 | [AngryCarrot789/FramePFX](https://github.com/AngryCarrot789/FramePFX#readme) | GPL-3.0 | 可自动化的属性及动画系统 | 按时间采样属性，避免拖动和导出两套逻辑 |
| 22 | [John201-del/phrasesplice](https://github.com/John201-del/phrasesplice#readme) | GPL-3.0 | 自然语言操作后仍保留可修改工程 | 已支持按台词给助手提供剪辑上下文 |

## 剪辑引擎与素材处理

| 序号 | 项目与来源 | 许可 | 可借鉴的能力 | 在 OmniCut 中的用法 |
| --- | --- | --- | --- | --- |
| 23 | [Zulko/moviepy](https://github.com/Zulko/moviepy#readme) | MIT | 用代码组合视频、音频和图像 | 把导出分段逻辑作为组合测试入口 |
| 24 | [nadermx/backgroundremover](https://github.com/nadermx/backgroundremover#readme) | MIT | 图片与视频背景分离 | 将抠像遮罩作为可重用素材保存 |
| 25 | [modelscope/FunClip](https://github.com/modelscope/FunClip#readme) | MIT | 根据转写内容定位并截取视频 | 已支持按台词跳转、取段和剪除 |
| 26 | [WyattBlue/auto-editor](https://github.com/WyattBlue/auto-editor#readme) | Unlicense | 按声音或动作分析自动保留区间 | 现有静音剪辑可扩展为先预览再批量应用 |
| 27 | [GuanYixuan/pyJianYingDraft](https://github.com/GuanYixuan/pyJianYingDraft#readme) | Apache-2.0 | 程序化生成可继续编辑的剪辑草稿 | 工程交换保留素材 ID、源入点与层级 |
| 28 | [AcademySoftwareFoundation/OpenTimelineIO](https://github.com/AcademySoftwareFoundation/OpenTimelineIO#readme) | Apache-2.0 | 标准时间线交换及适配器 | 导入前列出无法转换的效果和媒体引用 |
| 29 | [WebAV-Tech/WebAV](https://github.com/WebAV-Tech/WebAV#readme) | MIT | WebCodecs 分离解码、合成和导出 | 把帧请求取消与解码资源回收绑定 |
| 30 | [bugbakery/audapolis](https://github.com/bugbakery/audapolis#readme) | AGPL-3.0 | 像改稿一样编辑口语音频 | 已按台词删除当前位置的画面与声音 |
| 31 | [OpenShot/libopenshot](https://github.com/OpenShot/libopenshot#readme) | LGPL-3.0 | 多层合成、动画曲线与硬件加速 | 用统一采样时间驱动预览与成片 |
| 32 | [lettier/gifcurry](https://github.com/lettier/gifcurry#readme) | BSD-3-Clause | GIF 截取和文字叠加 | 利用现有区间输出小尺寸循环演示 |
| 33 | [GDQuest/blender-power-sequencer](https://github.com/GDQuest/blender-power-sequencer#readme) | GPL-3.0 | Blender 剪辑快捷操作集合 | 把常用修剪、闭合间隙做成可绑定命令 |
| 34 | [lixiaowen-xw/DiffuEraser](https://github.com/lixiaowen-xw/DiffuEraser#readme) | Apache-2.0 | 跨帧视频修复 | 为遮挡移除加入前后帧一致性检查 |
| 35 | [artbyjazi/autoclip](https://github.com/artbyjazi/autoclip#readme) | MIT | 从长视频抽取带字幕的短片 | 已能以单句作为区间导出竖屏短片 |

## 字幕、同步与本地化

| 序号 | 项目与来源 | 许可 | 可借鉴的能力 | 在 OmniCut 中的用法 |
| --- | --- | --- | --- | --- |
| 36 | [YaoFANGUK/video-subtitle-extractor](https://github.com/YaoFANGUK/video-subtitle-extractor#readme) | Apache-2.0 | 对硬字幕区域做 OCR 并生成时间码 | 为无语音和不可提取字幕的片源增加识别路径 |
| 37 | [smacke/ffsubsync](https://github.com/smacke/ffsubsync#readme) | MIT | 依据语音活动对齐外部字幕 | 导入后估算整体偏移并先展示对齐差 |
| 38 | [tmoroney/auto-subs](https://github.com/tmoroney/auto-subs#readme) | MIT | 本机识别后回写剪辑时间线 | 已补齐识别后搜索、定位及剪除台词 |
| 39 | [m1guelpf/auto-subtitle](https://github.com/m1guelpf/auto-subtitle#readme) | MIT | 自动转写与字幕叠印 | 将可关闭的字幕轨和永久压制做成独立选项 |
| 40 | [ThioJoe/Auto-Synced-Translated-Dubs](https://github.com/ThioJoe/Auto-Synced-Translated-Dubs#readme) | AGPL-3.0 | 译文朗读与原句时长同步 | 标记语速过快的译句供人工缩写 |
| 41 | [absadiki/subsai](https://github.com/absadiki/subsai#readme) | GPL-3.0 | 多模型字幕生成和批处理入口 | 给批量识别提供统一的语言与模型选项 |
| 42 | [zackees/transcribe-anything](https://github.com/zackees/transcribe-anything#readme) | MIT | 多种 Whisper 后端和 Apple 芯片优化 | 在识别前显示模型体积和设备兼容性 |
| 43 | [sc0ty/subsync](https://github.com/sc0ty/subsync#readme) | GPL-3.0 | 对白与字幕时间同步 | 提供片头和片尾两个校准点处理漂移 |
| 44 | [libass/libass](https://github.com/libass/libass#readme) | ISC | ASS/SSA 字体、描边和排版渲染 | 将字幕样式预览与压制统一为同一渲染器 |
| 45 | [CCExtractor/ccextractor](https://github.com/CCExtractor/ccextractor#readme) | GPL-2.0 | 提取视频容器中的隐藏字幕 | 导入时优先列出已有文字流，减少重复识别 |
| 46 | [cdown/srt](https://github.com/cdown/srt#readme) | MIT | SRT 解析、组合和时间修正 | 已支持 SRT 双向交换并按区间归零 |
| 47 | [baxtree/subaligner](https://github.com/baxtree/subaligner#readme) | MIT | 多格式字幕对齐与翻译 | 翻译后检测行长和超时 |
| 48 | [URUWorks/TeroSubtitler](https://github.com/URUWorks/TeroSubtitler#readme) | MPL-2.0 | 字幕校对联动播放器与波形 | 已能由台词跳转并编辑对应字幕 |
| 49 | [tkarabela/pysubs2](https://github.com/tkarabela/pysubs2#readme) | MIT | 程序化字幕编辑和格式转换 | 已支持 WebVTT 与 SRT 间的文本时间码交换 |

## 录屏与演示

| 序号 | 项目与来源 | 许可 | 可借鉴的能力 | 在 OmniCut 中的用法 |
| --- | --- | --- | --- | --- |
| 50 | [ShareX/ShareX](https://github.com/ShareX/ShareX#readme) | GPL-3.0 | 截图录屏后自动串联处理任务 | 录制完成后可选自动转写和导出预设 |
| 51 | [siddharthvaddem/openscreen](https://github.com/siddharthvaddem/openscreen#readme) | MIT | 可调整的自动缩放及光标路径平滑 | 把录制事件存成可重新编辑的缩放关键帧 |
| 52 | [webadderallorg/Recordly](https://github.com/webadderallorg/Recordly#readme) | AGPL-3.0 | 录完即可调整演示镜头 | 将点击动画和画面裁切延后到剪辑阶段 |
| 53 | [wulkano/Kap](https://github.com/wulkano/Kap#readme) | MIT | 通过插件扩展录屏导出 | 把导出预设和后处理任务分离 |
| 54 | [alyssaxuu/screenity](https://github.com/alyssaxuu/screenity#readme) | GPL-3.0 | 本地录屏与实时标注 | 增加快捷聚光、箭头和隐私遮罩 |
| 55 | [MathewSachin/Captura](https://github.com/MathewSachin/Captura#readme) | MIT | 同时采集鼠标、按键和声音 | 把快捷键提示做成可关闭的文字轨 |
| 56 | [SeaDve/Kooha](https://github.com/SeaDve/Kooha#readme) | GPL-3.0 | 简洁的录制源与音频开关 | 让上次录制配置可以一键复用 |
| 57 | [jsattler/BetterCapture](https://github.com/jsattler/BetterCapture#readme) | MIT | macOS 内容过滤与本机录制 | 按应用排除通知和敏感窗口 |
| 58 | [tamnguyenvan/screenarc](https://github.com/tamnguyenvan/screenarc#readme) | GPL-3.0 | 演示视频的自动平移和缩放 | 密集点击时合并镜头移动，减少晃动 |
| 59 | [obsproject/obs-studio](https://github.com/obsproject/obs-studio#readme) | GPL-2.0 | 场景、采集源和混音器 | 录屏布局保存为可切换的场景 |

## 转码、压缩与交付

| 序号 | 项目与来源 | 许可 | 可借鉴的能力 | 在 OmniCut 中的用法 |
| --- | --- | --- | --- | --- |
| 60 | [Lake1059/FFmpegFreeUI](https://github.com/Lake1059/FFmpegFreeUI#readme) | MIT | 将 FFmpeg 参数整理为可视选项 | 已提供按用途选择的响度目标 |
| 61 | [vvo/gifify](https://github.com/vvo/gifify#readme) | ISC | 将指定视频区间转成优化 GIF | 根据时长和宽度预估动图大小 |
| 62 | [liuzhao1225/YouDub-Desktop](https://github.com/liuzhao1225/YouDub-Desktop#readme) | Apache-2.0 | 翻译、配音与本地化处理 | 将多语言输出保留为可独立检查的版本 |
| 63 | [codeforreal1/compressO](https://github.com/codeforreal1/compressO#readme) | AGPL-3.0 | 以压缩为核心的多媒体转换 | 导出前预估文件大小和清晰度 |
| 64 | [abhiTronix/vidgear](https://github.com/abhiTronix/vidgear#readme) | Apache-2.0 | 通过分工的处理管线减少帧等待 | 限制解码队列并丢弃过期拖动请求 |
| 65 | [PyAV-Org/PyAV](https://github.com/PyAV-Org/PyAV#readme) | BSD-3-Clause | 暴露流、包、帧及各自时间基 | 可变帧率素材按显示时间戳定位 |
| 66 | [staxrip/staxrip](https://github.com/staxrip/staxrip#readme) | MIT | 将编码器和滤镜组合成可保存任务 | 自定义编码方案和任务队列 |
| 67 | [paulpacifico/shutter-encoder](https://github.com/paulpacifico/shutter-encoder#readme) | GPL-3.0 | 多种转码、重封装与无损处理模式 | 导出前判断是否可以省略重编码 |
| 68 | [readbeyond/aeneas](https://github.com/readbeyond/aeneas#readme) | AGPL-3.0 | 文本与已有语音强制对齐 | 旁白文稿可生成可校对的句级时间点 |

## 声音与音乐处理

| 序号 | 项目与来源 | 许可 | 可借鉴的能力 | 在 OmniCut 中的用法 |
| --- | --- | --- | --- | --- |
| 69 | [deezer/spleeter](https://github.com/deezer/spleeter#readme) | MIT | 将歌声和伴奏分离 | 保留人声、伴奏为独立可静音层 |
| 70 | [Neywa-Labs/mlx-audio](https://github.com/Neywa-Labs/mlx-audio#readme) | MIT | Apple 芯片上的语音合成和识别 | 已提供系统本地旁白入口，可扩展声音提供方 |
| 71 | [bitgapp/eqMac](https://github.com/bitgapp/eqMac#readme) | Apache-2.0 | 全局均衡器与音量混合 | 增加可试听的对白和音乐均衡预设 |
| 72 | [spotify/pedalboard](https://github.com/spotify/pedalboard#readme) | GPL-3.0 | 音频效果链与音频文件处理 | 处理链按降噪、均衡、压缩、限幅排序 |
| 73 | [libAudioFlux/audioFlux](https://github.com/libAudioFlux/audioFlux#readme) | MIT | 频率分析和音乐特征提取 | 已用 Omni Motion 频谱驱动视频画面 |
| 74 | [mltframework/mlt](https://github.com/mltframework/mlt#readme) | LGPL-2.1 | 可组合的媒体源、滤镜与转场 | 时间片内明确有效轨道并统一求值 |
| 75 | [R3gm/SoniTranslate](https://github.com/R3gm/SoniTranslate#readme) | Apache-2.0 | 翻译、语音生成和时间同步 | 为双语版本分开管理语言与音色 |
| 76 | [breizhn/DTLN](https://github.com/breizhn/DTLN#readme) | MIT | 实时语音降噪 | 录制时保留原声，后期可关闭降噪 |
| 77 | [WofWca/jumpcutter](https://github.com/WofWca/jumpcutter#readme) | AGPL-3.0 | 压缩讲话间的长停顿 | 给移除静音增加只加速停顿的选项 |

## 识别与对齐

| 序号 | 项目与来源 | 许可 | 可借鉴的能力 | 在 OmniCut 中的用法 |
| --- | --- | --- | --- | --- |
| 78 | [ggml-org/whisper.cpp](https://github.com/ggml-org/whisper.cpp#readme) | MIT | 本地轻量 Whisper 推理 | 已实测从本机识别到字幕和配音导出 |
| 79 | [SYSTRAN/faster-whisper](https://github.com/SYSTRAN/faster-whisper#readme) | MIT | 批量转写与低精度推理 | 长素材按段缓存并允许中途恢复 |
| 80 | [m-bain/whisperX](https://github.com/m-bain/whisperX#readme) | BSD-2-Clause | 词级对齐和说话人区分 | 台词剪辑可进一步缩小到逐词选择 |
| 81 | [modelscope/FunASR](https://github.com/modelscope/FunASR#readme) | MIT | 识别、断句与语音活动检测 | 中文标点和断句质量独立评估 |
| 82 | [alphacep/vosk-api](https://github.com/alphacep/vosk-api#readme) | Apache-2.0 | 离线流式语音识别 | 录制时给出低延迟字幕草稿 |
| 83 | [QuentinFuxa/WhisperLiveKit](https://github.com/QuentinFuxa/WhisperLiveKit#readme) | Apache-2.0 | 实时转写和说话人分离 | 访谈场景允许按人筛选台词 |
| 84 | [QwenAudio/SenseVoice](https://github.com/QwenAudio/SenseVoice#readme) | MIT | 多语种识别及声音事件标注 | 用掌声、笑声等事件生成候选标记 |
| 85 | [argmaxinc/argmax-oss-swift](https://github.com/argmaxinc/argmax-oss-swift#readme) | MIT | Apple 平台本地语音处理 | 按设备选择推理后端，保留现有 CPU 路径 |
| 86 | [MahmoudAshraf97/whisper-diarization](https://github.com/MahmoudAshraf97/whisper-diarization#readme) | BSD-2-Clause | 为转录结果添加说话人标签 | 按人物生成采访章节，并允许合并错误标签 |
| 87 | [linto-ai/whisper-timestamped](https://github.com/linto-ai/whisper-timestamped#readme) | AGPL-3.0 | 词时间戳及置信度 | 优先展示低置信度词汇供复核 |

## 生成与分镜

| 序号 | 项目与来源 | 许可 | 可借鉴的能力 | 在 OmniCut 中的用法 |
| --- | --- | --- | --- | --- |
| 88 | [heygen-com/hyperframes](https://github.com/heygen-com/hyperframes#readme) | Apache-2.0 | 代码驱动的动态视频合成 | 已用确定性程序渲染带声音的频谱短片 |
| 89 | [OpenMontageInc/OpenMontage](https://github.com/OpenMontageInc/OpenMontage#readme) | AGPL-3.0 | 从脚本、素材到分镜的代理工作流 | 把粗剪计划转为逐镜头可审阅清单 |
| 90 | [ATH-MaaS/Pixelle-Video](https://github.com/ATH-MaaS/Pixelle-Video#readme) | Apache-2.0 | 将文案、配音、字幕与素材串成短片 | 已提供可独立移动的文稿旁白层 |
| 91 | [Vincentwei1021/video-shotcraft](https://github.com/Vincentwei1021/video-shotcraft#readme) | Apache-2.0 | 用镜头配方和故事板组织成片 | 建立按产品展示、教程、访谈分类的镜头模板 |
| 92 | [HBAI-Ltd/Toonflow-app](https://github.com/HBAI-Ltd/Toonflow-app#readme) | MIT | 剧本拆分与角色、场景资产管理 | 同一系列工程共享可替换角色和场景 |
| 93 | [nexu-io/openmotion](https://github.com/nexu-io/openmotion#readme) | Apache-2.0 | 按参考视频制作可编辑的动效 | 从参考片抽取节奏和颜色建议 |
| 94 | [Wan-Video/Wan2.2](https://github.com/Wan-Video/Wan2.2#readme) | Apache-2.0 | 多种视频生成任务和模型规格 | 模型生成作为可选后台任务，交付普通视频素材 |
| 95 | [zai-org/CogVideo](https://github.com/zai-org/CogVideo#readme) | Apache-2.0 | 文字与图片驱动视频合成 | 记录输入图片、提示和版本以便复现 |
| 96 | [ArcReel/ArcReel](https://github.com/ArcReel/ArcReel#readme) | AGPL-3.0 | 分镜、角色和场景跨镜头复用 | 将草稿镜头和最终素材分开管理 |
| 97 | [antgroup/echomimic_v2](https://github.com/antgroup/echomimic_v2#readme) | Apache-2.0 | 音频驱动人物动作生成 | 单独管理驱动音频与授权人物素材 |
| 98 | [ali-vilab/VACE](https://github.com/ali-vilab/VACE#readme) | Apache-2.0 | 统一视频生成、编辑与条件控制 | 让遮罩、参考帧和提示可独立替换 |
| 99 | [Doubiiu/DynamiCrafter](https://github.com/Doubiiu/DynamiCrafter#readme) | Apache-2.0 | 将静态图转为动态镜头 | 在照片上保留可恢复的原始帧与时长 |
| 100 | [showlab/Code2Video](https://github.com/showlab/Code2Video#readme) | MIT | 代码生成教学视频 | 将图表或示意动画渲染为可重用素材 |

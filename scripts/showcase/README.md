# qing 视觉展示素材与演示视频生成套件

本目录包含一套可复现、完全隔离的自动化脚本，用于生成 GitHub `README.md` 与独立官网 `site/` 共用的精装示例图片、100% 真实鼠标交互循环动图，以及面向 AI 原声视频生成模型的素材包。

## 安全与隔离说明

- 脚本仅编译并启动临时无壳内核 `dist/showcase/_tmp/qingcore.exe`（携带 `-tags http2legacy`），使用独立沙箱目录 `dist/showcase/_tmp/sandbox/`。
- **不会**触碰正在运行的 `本体/qing.exe`，**不会**修改 `%APPDATA%/qing/config.json` 或系统代理/系统 hosts。
- 全部展示流量由本地 `mock_upstream.py` 脱敏生成，零外网依赖、零隐私数据。

## 一键命令

```bash
python scripts/showcase/capture_engine.py     # 1. 隔离内核 + 真实鼠标轨迹/悬停/点击逐帧采集
python scripts/showcase/compose_assets.py     # 2. 合成精装 PNG 与 15fps 高保真 GIF 至 assets/showcase/
python scripts/showcase/build_ai_video_kit.py # 3. 生成 AI 原声视频 10 张 16:9 关键帧与分镜提示词包
python scripts/showcase/stitch_ai_clips.py    # 4. 将 AI 生成的 clip_*.mp4 保留原声无缝拼接
```

## AI 原声视频工作流

1. 打开 `dist/showcase/ai-video-kit/PROMPTS.md`；
2. 将 `dist/showcase/ai-video-kit/frames/` 中对应首/尾帧图片与中/英文 Prompt 投入支持原生音频的视频生成模型（Veo 3 / 可灵 / 即梦 / Runway 等）；
3. 将生成的 6 段视频按 `clip_01.mp4` ~ `clip_06.mp4` 放入 `dist/showcase/ai-video-kit/generated/`；
4. 运行 `python scripts/showcase/stitch_ai_clips.py` 即可自动保留原声音轨、交叉淡化并输出 `dist/showcase/qing-showcase-ai-final.mp4`。

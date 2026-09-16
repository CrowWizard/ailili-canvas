---
title: TODO
description: 当前项目后续值得处理的事项
---

# TODO

本文档用来记录当前项目后续比较值得处理的事项。

- 新增 Wan3 原生视频请求结构：与 Grok、MiniMax-H3 并列走 `/v1/videos` JSON，不走 APIMart wan2.x 转译。
- 按 `wan3.0-video` 组装 `model`、`prompt`、`seconds` 和 `metadata.input.media` / `metadata.parameters`。
- 画布和工作台为 Wan3 启用首尾帧，分辨率和比例写入 `metadata.parameters`。

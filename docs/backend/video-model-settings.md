---
title: 视频模型配置手册
description: Wan 3、王牌 AI、Seedance 2.0／2.5 metadata 与 tun 的渠道及能力配置
---

# 视频模型配置手册

本文提供 Wan 3、王牌 AI、Seedance 2.0／2.5 metadata 和 tun 的可复制配置。王牌参考音视频采用 Wan 3 上限，再按当前 Key 的模型目录收紧；真实渠道仍需验收。

## 填写位置

1. 管理后台渠道管理：选择协议、填写供应商 Base URL、Key 和真实上游模型 ID，必要时配置模型名称映射。
2. 模型管理：编辑对应视频模型，将下文 JSON 填入 `Capabilities JSON`。已有其他顶层字段时，只替换 `video`，保留其他字段。
3. 保存后刷新用户页面重取模型目录。工作台和画布联动需要部署包含本轮修改的前端；当前没有能力修改实时推送。

这些 JSON 是局部覆盖，保存时服务端展开完整 v1 规则；未填写的字段继承模板。只能收紧模板，不能扩大能力，`maxCount: 0` 禁用对应素材角色。大小单位为字节，本文 1 MB 按 1000000 字节计算。

平台模型可以使用别名，但关联渠道必须映射到模板对应的真实上游型号。价格规则独立配置，不随能力 JSON 自动调整。

| 对象 | 渠道协议 | 能力模板 |
| --- | --- | --- |
| Wan 3 | `openai-wan` | `wan3.0-openai` |
| 王牌 AI | `wangpai` | `wangpai-wan3`，再与模型目录取交集 |
| Seedance 2.0 metadata | `openai-seedance` | `seedance-2.0-metadata` |
| Seedance 2.5 metadata | `openai-seedance` | `seedance-2.5-metadata` |
| Seedance 2.0 tun | `openai-seedance-tun` | `seedance-2.0-openai` |
| Seedance 2.5 tun | `openai-seedance-tun` | `seedance-2.5-openai` |

## Wan 3

渠道协议选 `openai-wan`，Base URL 使用实际供应商的接口基础地址，上游映射到对应 Wan 3 模型。

```json
{
  "video": {
    "template": "wan3.0-openai",
    "output": {
      "minSeconds": 2,
      "maxSeconds": 30,
      "smartDuration": true,
      "generateAudio": true,
      "resolutions": ["720p", "1080p", "480p"],
      "ratios": ["adaptive", "16:9", "9:16", "1:1", "4:3", "3:4", "21:9"]
    },
    "inputs": {
      "first_frame": { "maxCount": 1, "maxBytes": 20000000 },
      "last_frame": { "maxCount": 1, "maxBytes": 20000000 },
      "reference_image": { "maxCount": 10, "maxBytes": 20000000 },
      "reference_video": {
        "maxCount": 5, "maxBytes": 100000000,
        "minSeconds": 1, "maxSeconds": 15, "maxTotalSeconds": 15
      },
      "reference_audio": {
        "maxCount": 5, "maxBytes": 15000000,
        "minSeconds": 1, "maxSeconds": 15, "maxTotalSeconds": 15
      }
    },
    "combinations": {
      "maxReferenceCount": 20,
      "maxInputVideoAndOutputSeconds": 30,
      "allowAudioOnlyReference": true,
      "framesExclusiveWithReferences": true,
      "lastFrameRequiresFirst": true
    }
  }
}
```

生成 2–30 秒，支持智能时长（请求值 `-1`）。参考视频每条 1–15 秒、累计最多 15 秒；参考音频独立累计最多 15 秒。手动生成时长与参考视频累计时长之和不能超过 30 秒，例如参考视频累计 12 秒，手动生成最多 18 秒。智能时长的最终输出由上游决定，不能据此承诺某个手动时长预算。

允许仅使用参考音频；首尾帧不能与普通参考图片／视频／音频混用，尾帧需要首帧。前端会按 `generateAudio` 显示声音开关并向站内发送 `generate_audio`，实际 Wan 渠道是否支持该开关仍需验收。

## 王牌 AI：按 Wan 3 设置项整理

渠道协议选 `wangpai`，Base URL 可填 `https://wangpaiai.com/api/v1`，也接受站点根地址或 `/api`。Key 填在密钥栏，点击“读取模型”获取该 Key 的真实 ID，支持 `video-1` 等稳定短 ID 及 `wp_...` ID。平台别名映射到目录 ID，不能按前缀猜型号。

模型能力可填写以下配置。未配置 `video` 的王牌普通生成模型也会自动使用同一默认模板并按目录收紧；其他协议仍保持原行为。

```json
{
  "video": {
    "template": "wangpai-wan3",
    "output": {
      "minSeconds": 2, "maxSeconds": 30,
      "resolutions": ["720p", "1080p", "480p"],
      "ratios": ["adaptive", "16:9", "9:16", "1:1", "4:3", "3:4", "21:9"]
    },
    "inputs": {
      "first_frame": { "maxCount": 0 },
      "last_frame": { "maxCount": 0 },
      "reference_video": {
        "maxCount": 5, "maxBytes": 52428800,
        "minSeconds": 1, "maxSeconds": 15, "maxTotalSeconds": 15
      },
      "reference_audio": {
        "maxCount": 5, "maxBytes": 15000000,
        "minSeconds": 1, "maxSeconds": 15, "maxTotalSeconds": 15
      }
    },
    "combinations": {
      "maxReferenceCount": 20, "maxInputVideoAndOutputSeconds": 30,
      "allowAudioOnlyReference": true
    }
  }
}
```

以上是平台上限。实际选项来自 `GET /api/v1/models` 的 `inputs[]`，不会把模板上限当作供应商承诺。

| 设置项 | 平台上限 | 目录联动与请求行为 |
| --- | --- | --- |
| 提示词 | 目录 text.max | 按对应字段 ID 发送，按 UTF-16 长度校验 |
| 生成时长 | 2–30 秒 | 与目录 enum 档位或 number 范围取交集；必须显式指定，不使用 duration 默认值 |
| 智能时长 | `-1` | 仅目录时长枚举声明 `-1` 时可用；带参考视频仍须指定正时长以核对预算 |
| 比例／清晰度 | Wan 3 选项 | 与目录取交集；出站使用目录真实键名和枚举大小写，如 `quality: "720P"` |
| 参考图片 | 最多 10 张、单张 20 MB | 按 imageUrl 字段在目录中的顺序填槽，数量按目录收紧 |
| 参考视频 | 最多 5 条、单条 1–15 秒、累计 15 秒、单文件 50 MiB | 按 videoUrl 字段逐槽填充，不覆盖；目录只有两槽时最多两条 |
| 参考音频 | 最多 5 条、单条 1–15 秒、累计 15 秒、单文件 15 MB | 按 audioUrl 字段逐槽填充，不覆盖 |
| 生成声音 | 目录声明的布尔开关 | 有开关才显示，发送显式 true／false；没有开关时由供应商默认决定，不能保证无声 |
| 首尾帧 | 当前禁用 | 不把普通 imageUrl 槽位当作独立首尾帧角色 |
| 输入＋输出预算 | 最多 30 秒 | 参考视频累计时长与输出时长之和受后端预检约束 |

公共 `/api/models` 返回目录收紧后的能力，工作台与画布共用控件和请求入口。目录只提供 5／15 秒时，滑块和数字输入只能选这两个档位；未声明比例／清晰度时隐藏对应控件且不发送字段。多个启用王牌渠道共用一个平台模型时，显示共同选项。目录暂不可用、规则不匹配或无共同能力时，该王牌模型暂不展示，其他模型仍正常返回。

目录按地址及 Key 隔离缓存在内存，首次使用读取，成功后 24 小时过期并在下次使用刷新，失败短暂缓存 30 秒；后台“读取模型”强制刷新。不把 Key 或完整供应商 schema 发给前端，不同步价格。能力快照保留受理时规则；出站仍核对当前目录，目录变更导致不匹配时明确拒绝。

出站只发送目录声明字段；未知必填参数没有默认值时，本地报错要求核对目录配置。超出素材槽位直接拒绝，不静默丢弃。超分／视频转白膜等 `perSecondBilling: true` 源视频加工模型暂不接入普通生成入口，避免套用输出时长和现有计价；模型定价、飞行币成本持久化、任务级幂等恢复和 Webhook 仍独立待办。

素材格式、图片两边大于 300px 等供应商规则以[王牌完整规格](../wangpai-api.md)为准，继续由供应商验证；本轮本地预检重点是数量、文件大小、单条／累计时长和输入输出预算。未执行真实收费生成或后台保存验收。

## Seedance 2.0 metadata

渠道协议选 `openai-seedance`，Base URL 使用支持该 metadata 协议的供应商地址，上游映射到实际 Seedance 2.0 型号。

```json
{
  "video": {
    "template": "seedance-2.0-metadata",
    "output": {
      "minSeconds": 4, "maxSeconds": 15,
      "smartDuration": false, "generateAudio": true,
      "resolutions": ["720p", "1080p", "480p"],
      "ratios": ["adaptive", "16:9", "9:16", "1:1", "4:3", "3:4", "21:9"]
    },
    "inputs": {
      "first_frame": { "maxCount": 1, "maxBytes": 20000000 },
      "last_frame": { "maxCount": 1, "maxBytes": 20000000 },
      "reference_image": { "maxCount": 9, "maxBytes": 20000000 },
      "reference_video": {
        "maxCount": 3, "maxBytes": 100000000,
        "minSeconds": 2, "maxSeconds": 15, "maxTotalSeconds": 15
      },
      "reference_audio": { "maxCount": 40, "maxBytes": 100000000 }
    },
    "combinations": {
      "maxReferenceCount": 12,
      "allowAudioOnlyReference": false,
      "framesExclusiveWithReferences": true,
      "lastFrameRequiresFirst": true
    }
  }
}
```

生成 4–15 秒；参考视频每条 2–15 秒、累计最多 15 秒。参考音频需要搭配参考图片或视频，不能单独使用；素材合计最多 12 项。首尾帧与普通参考素材互斥，尾帧需要首帧。

metadata 音频的 40 项／单文件 100 MB 是项目适配器硬帽，同时受素材合计项数限制，不是已验证的供应商上限。模板不推定音频单条和累计时长限制；实际渠道有明确规则时，可增加 `minSeconds`、`maxSeconds`、`maxTotalSeconds` 收紧。

## Seedance 2.5 metadata

渠道协议同样选 `openai-seedance`，上游映射到实际 Seedance 2.5 型号。

```json
{
  "video": {
    "template": "seedance-2.5-metadata",
    "output": {
      "minSeconds": 4, "maxSeconds": 30,
      "smartDuration": false, "generateAudio": true,
      "resolutions": ["720p", "1080p", "480p"],
      "ratios": ["adaptive", "16:9", "9:16", "1:1", "4:3", "3:4", "21:9"]
    },
    "inputs": {
      "first_frame": { "maxCount": 1, "maxBytes": 20000000 },
      "last_frame": { "maxCount": 1, "maxBytes": 20000000 },
      "reference_image": { "maxCount": 30, "maxBytes": 20000000 },
      "reference_video": {
        "maxCount": 10, "maxBytes": 100000000,
        "minSeconds": 4, "maxSeconds": 30, "maxTotalSeconds": 30
      },
      "reference_audio": { "maxCount": 40, "maxBytes": 100000000 }
    },
    "combinations": {
      "maxReferenceCount": 40,
      "allowAudioOnlyReference": false,
      "framesExclusiveWithReferences": true,
      "lastFrameRequiresFirst": true
    }
  }
}
```

生成 4–30 秒；参考视频每条 4–30 秒、累计最多 30 秒；素材合计最多 40 项。音频硬帽和组合规则与上节含义相同。480p 来自项目模板，2.5 metadata 尚未完成真实渠道验收；若供应商仅支持 720p／1080p，应删除 480p。

### metadata 的声音设置

上述两份 metadata 配置的 `output.generateAudio: true` 表示允许用户选择声音，不是默认打开。当前前端默认 `videoGenerateAudio: "false"`，已保存的个人开关配置会保留。

部署本轮前端后，工作台和画布的视频设置可选择“是否生成与视频同步的 AI 音频”。打开后出站为 `metadata.generate_audio: true`，关闭为 `false`。若后台能力将 `generateAudio` 改为 `false`，则隐藏开关并关闭生成音频。参考音频是输入素材，与输出声音开关是两件事。

metadata 出站顶层为 `model`、`prompt`、`seconds`、`metadata`；比例使用 `metadata.ratio`，清晰度使用 `metadata.resolution`，参考素材使用 `metadata.content`。该结构由适配器转换，不要将其当作后台 Capabilities JSON。

## Seedance 2.0 tun

渠道协议选 `openai-seedance-tun`，模板使用 `seedance-2.0-openai`。tun 平铺适配器只支持普通参考图片／视频，示例显式禁用首尾帧角色和参考音频，禁止按这些角色提交。

```json
{
  "video": {
    "template": "seedance-2.0-openai",
    "output": {
      "minSeconds": 4, "maxSeconds": 15,
      "smartDuration": false,
      "resolutions": ["720p", "1080p", "480p"],
      "ratios": ["adaptive", "16:9", "9:16", "1:1", "4:3", "3:4", "21:9"]
    },
    "inputs": {
      "first_frame": { "maxCount": 0 },
      "last_frame": { "maxCount": 0 },
      "reference_image": { "maxCount": 9, "maxBytes": 20000000 },
      "reference_video": {
        "maxCount": 3, "maxBytes": 100000000,
        "minSeconds": 2, "maxSeconds": 15, "maxTotalSeconds": 15
      },
      "reference_audio": { "maxCount": 0 }
    },
    "combinations": { "maxReferenceCount": 12 }
  }
}
```

生成 4–15 秒，视频参考每条 2–15 秒、累计最多 15 秒。该 2.0 tun 配置依据项目模板，尚未完成真实供应商验收；480p 及其他比例按实际供应商收紧。

## Seedance 2.5 tun

渠道协议选 `openai-seedance-tun`，模板使用 `seedance-2.5-openai`。此前该平铺供应商拒绝 480p，并提示只接受 720p／1080p，因此示例已删除 480p。

```json
{
  "video": {
    "template": "seedance-2.5-openai",
    "output": {
      "minSeconds": 4, "maxSeconds": 30,
      "smartDuration": false,
      "resolutions": ["720p", "1080p"],
      "ratios": ["adaptive", "16:9", "9:16", "1:1", "4:3", "3:4", "21:9"]
    },
    "inputs": {
      "first_frame": { "maxCount": 0 },
      "last_frame": { "maxCount": 0 },
      "reference_image": { "maxCount": 30, "maxBytes": 20000000 },
      "reference_video": {
        "maxCount": 10, "maxBytes": 100000000,
        "minSeconds": 4, "maxSeconds": 30, "maxTotalSeconds": 30
      },
      "reference_audio": { "maxCount": 0 }
    },
    "combinations": { "maxReferenceCount": 40 }
  }
}
```

生成 4–30 秒，参考视频每条 4–30 秒、累计最多 30 秒，素材合计最多 40 项。这是模板边界；已有 720p、5 秒、图片＋视频成功案例，不代表 30 秒、1080p、所有比例和最大素材数量都已实测。

### tun 的声音与请求字段

tun 出站白名单只有 `model`、`prompt`、`seconds`、`resolution`、`aspect_ratio`、`images`、`videos`。不传 `metadata`、`generate_audio`、参考音频、首尾帧角色或水印参数。

本轮前端对明确使用 tun 协议的渠道隐藏生成音频开关，声音由上游决定；隐藏不等于强制无声。上述 JSON 没有填写 `output.generateAudio`，继承模板值也不代表 tun 适配器会发送该参数。此前 2.5 tun 成品含音轨，无法据此证明可以控制声音开关。

## 如何收紧与验收

| 需求 | 修改位置 |
| --- | --- |
| 减少生成时长范围 | 提高 `video.output.minSeconds` 或降低 `maxSeconds` |
| 只显示横竖屏 | `video.output.ratios` 改为 `["16:9", "9:16"]` |
| 只显示 720p | `video.output.resolutions` 改为 `["720p"]` |
| 限制参考视频单条／累计时长 | `video.inputs.reference_video` 的 `minSeconds`／`maxSeconds`／`maxTotalSeconds` |
| 禁用某类参考素材 | 对应角色的 `maxCount` 改为 `0` |
| 禁用 metadata 输出声音 | `video.output.generateAudio` 改为 `false` |

列表首项是切换模型后旧值失效时的回退选项，不是强制覆盖用户已有有效选择。本文将 720p 放在首位；`adaptive` 表示自适应比例。未取得素材时长时仍交给服务端最终校验，不能将未知值当成已通过完整时长检查。参考格式、尺寸和 FPS 由供应商判断，本文不新增这些前置拦截。

保存后应检查：工作台和画布的选项及实际请求一致；metadata 开关能发送显式 true／false；tun 没有首尾帧与音频参考；王牌使用真实模型 schema 和独立协议。模板收紧、目录联动及请求构造已有本地定向回归，本文新增 JSON 尚未通过后台实际保存或真实供应商提交，不代表部署完成。

## 源码与已有说明

- [模板默认值及保存／渠道校验](../../service/video_capability.go)
- [metadata 请求转换](../../service/seedance_metadata_body.go)
- [tun 请求字段与素材角色转换](../../service/seedance_tun_body.go)
- [王牌请求转换](../../service/wangpai_request.go)、[能力投影](../../service/wangpai_capability.go)与[目录缓存](../../service/wangpai_models.go)
- [前端能力解析与参数校正](../../web/src/lib/video-capability.ts)
- [接口响应及视频能力规则](api-response.md#视频能力限制一期已实施待验收)
- [本地验证与未验收范围](../progress/pending-test.md)

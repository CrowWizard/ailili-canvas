---
title: 系统配置数据结构
description: settings 表中 public 和 private 配置结构说明
---

# 系统配置数据结构

系统配置保存在 `settings` 表中，目前只使用两行：

| key | 说明 |
| --- | --- |
| `public` | 公开配置，前端可以读取 |
| `private` | 私有配置，只给后端和管理员使用 |

## public.value

```json
{
  "modelChannel": {
    "availableModels": ["gpt-5.5", "gpt-image-2"],
    "modelCosts": [
      { "model": "gpt-5.5", "credits": 1 },
      { "model": "gpt-image-2", "credits": 10 }
    ],
    "defaultModel": "gpt-image-2",
    "defaultImageModel": "gpt-image-2",
    "defaultTextModel": "gpt-5.5",
    "systemPrompt": "",
    "allowCustomChannel": true
  },
  "auth": {
    "allowRegister": true
  }
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `modelChannel` | object | 模型渠道公开配置组 |
| `auth` | object | 认证相关公开配置 |

`modelChannel` 字段：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `availableModels` | string[] | 公开渠道模型列表；保存设置时会自动合并所有已启用私有渠道的模型，不替代 `ai_models` 的全局启用校验 |
| `modelCosts` | object[] | 模型算力点配置，后端模型接口调用前按模型预扣，上游失败时返还；未配置默认不扣除 |
| `defaultModel` | string | 默认模型，从 `availableModels` 中选择；为空或失效时优先选择文本模型 |
| `defaultImageModel` | string | 默认图片模型，从 `availableModels` 中选择；为空或失效时优先选择 `seedream`、`image`、`gpt-image` 模型 |
| `defaultVideoModel` | string | 默认视频模型，从 `availableModels` 中选择；为空或失效时优先选择 `seedance`、`video` 模型 |
| `defaultTextModel` | string | 默认文本模型，从 `availableModels` 中选择；为空或失效时优先选择非图片/视频模型 |
| `systemPrompt` | string | 系统提示词 |
| `allowCustomChannel` | boolean | 保留的本地渠道偏好开关；不能绕过登录账号的全局模型启用校验和后台私有渠道 |

`modelCosts` 每项字段：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `model` | string | 模型名称 |
| `credits` | number | 每次后端模型接口调用前预扣的算力点 |

用户侧请求模式：

| 模式 | 说明 |
| --- | --- |
| 后台私有渠道 | 所有已登录账号统一使用后端 `/api/v1/*` 代理接口；校验模型全局启用状态后，按模型 ID 匹配 `private.value.channels` 中的可用渠道，不进行逐用户模型授权 |
| 访客 Agent BYOK | 浏览器 localforage 保存访客自备渠道配置，每轮提交服务端 Harbor 执行；不写入会话、事件或执行存储，不属于账号私有渠道配置 |

登录账号的可用模型由后台 `/admin/models` 维护的全局启用状态统一决定，对新注册用户、现有用户和管理员一致生效。新用户无需预先创建 `user_ai_models` 记录即可查询和使用模型；用户管理不提供逐用户模型授权入口。账号登录和禁用、计费及限流规则不变。

个人设置仍可选择文本、图片、视频、音频四类默认模型，`user_ai_models` 仅保存这些默认偏好，不保存 `is_enabled` 或权限。保存时仅允许全局启用且类型匹配的模型，无需预先授权；默认偏好不会改变模型可用范围或后台私有渠道选路。

配置弹窗以 `/api/models` 返回的全局已启用目录为可选项和校验依据，目录加载完成后再允许提交。显示和保存使用同一份生效配置：失效的旧默认值不再提交，无可用音频模型时音频默认值为空，不要求管理员额外添加音频模型才能保存其他偏好。用户配置不保存或恢复全局派生模型列表和公开渠道目录；旧目录缓存不能覆盖当前后台目录，后端模型有效性校验保持不变。

`auth` 字段：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `allowRegister` | boolean | 是否允许用户注册，默认允许；关闭后注册入口隐藏，注册接口拒绝新用户创建 |

账号使用本地用户名和密码登录；当前不提供 Linux.do 登录、用户级 NewAPI 登录、Token 管理或同步接口。


## private.value

```json
{
  "channels": [
    {
      "protocol": "openai",
      "name": "默认渠道",
      "baseUrl": "https://api.example.com",
      "apiKey": "sk-xxx",
      "models": ["gpt-5.5", "gpt-image-2"],
      "weight": 1,
      "enabled": true,
      "remark": ""
    }
  ],
  "promptSync": {
    "enabled": true,
    "cron": "0 0 * * *"
  }
}
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `channels` | object[] | 模型渠道列表 |
| `promptSync` | object | GitHub 远程提示词定时同步配置 |

`channels` 每项字段：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `protocol` | string | 协议，支持 OpenAI、Gemini、H32API、APIMart、MiMo |
| `name` | string | 渠道名称 |
| `baseUrl` | string | 渠道接口地址 |
| `apiKey` | string | 渠道密钥 |
| `models` | string[] | 该渠道可用模型 |
| `weight` | number | 渠道权重；同一模型有多个可用渠道时按权重随机 |
| `enabled` | boolean | 是否启用 |
| `remark` | string | 备注 |

后端调用模型时，会从已启用、已配置 `baseUrl` 和 `apiKey`、且 `models` 包含目标模型的渠道中选择一个。

登录账号的渠道选择由服务端统一处理，渠道密钥不返回普通用户浏览器。共享 AI 请求使用 Redis 用户频率限制及按文本、图片、视频、音频划分的每实例并发池；具体合入验收项见待测试文档。

对象存储统一读取 `STORAGE_*` 环境变量，不从管理页面或个人设置接受 S3/WebDAV 凭据。数据库保留的存储配置结构不代表当前开放个人存储入口。

`promptSync` 字段：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `enabled` | boolean | 是否开启定时同步，默认开启 |
| `cron` | string | Cron 表达式，默认每天 0 点 |

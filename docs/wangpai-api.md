# 王牌AI 开放接口 · 完整规格(单文件 / 机器可读)

> 这份文档是给 **AI 编程助手 / 自动化对接** 用的完整规格,一次抓取即可拿到全部上下文。
> 人类可读的网页版在 `https://wangpaiai.com/api/v1/docs`,两份内容等价。
>
> **带上你的 Key 抓这份文档**,文末会自动附上「你这把 Key 当前可用的模型清单 + 每个参数的
> 键名 / 可选值 / 默认值 / 报价」,不需要再猜:
>
> ```bash
> curl -sS https://wangpaiai.com/api/v1/docs.md -H "Authorization: Bearer wp_live_你的key"
> ```

---

## 0. 读这份文档的 AI 必须先记住的五条

1. **从当前目录读取 `modelId` 和参数表。** 优先返回已配置的固定短 ID(如 `video-1`),
   未配置时使用持久化的 `wp_` + 12 位十六进制别名。已分配的模型 ID 长期不变,
   切换内部供货渠道沿用同一 ID,客户无需更换 `modelId`;价格页可复制 Partner 模型 ID。
   与网页共用公开可售范围;Key 权限只能缩小范围。**程序启动时(或每天)调一次 `GET /api/v1/models`**,
   同时确认模型仍公开可用及其当前 `inputs[]`。
2. **不要把 `inputs` 的键名和可选值写死。** 每个模型有**自己的**参数表 —— 画质字段在 A 模型
   叫 `quality`、在 B 模型可能叫 `resolution`;参考图在 A 模型是 `image_url`、在 B 模型是
   `image1`…`image9`。**一切以 `GET /api/v1/models` 返回的该模型 `inputs[]` 为准**,照抄
   `options` 里的值。枚举值**大小写不敏感**——写错大小写服务端会自动按声明值归一,
   但值本身必须在 `options` 里。
3. **本文档所有示例里的 `wp_xxxxxxxxxxxx` 都是占位符**,不是真实 id。真实 id 只有两个来源:
   `GET /api/v1/models`,或本文档带 Key 抓取时文末附的实时清单。参数名我方会尽量保持,但
   参数表(键名、`options`、参考素材槽位数)始终以当时目录里该模型的 `inputs[]` 为准,键名有
   变动时我方会另行通知。参考素材键超出该模型声明的槽位(如 9 槽模型传 `image_url_10`)
   返回 `400 invalid_request`,不会静默丢弃。
4. **接口契约本身是稳定的**:Base URL、鉴权方式、`POST /api/v1/generations` 的请求体结构
   (`modelId` + `inputs`)、响应字段名、模型 id,都不会在没有通知的情况下变更。会变的只有各模型的参数表和清单里有哪些模型。
5. **只有三类错误可以重试,且方式不同。** `503` 可原样重试(响应带 `Retry-After` 时至少等这么多秒,再按指数退避);`429 rate_limited`
   按响应头 `Retry-After` 的秒数退避后重试(⚠️ `429 daily_cap_exceeded` **不带这个头**,
   不要按秒退避 —— 当日额度按「进行中 + 已完成」计数,通常要等北京时间次日 0 点重置,
   期间若有任务转为失败也可能提前释放出少量额度);只有 `409 conflict` 是并发冲突,稍后重试即可。
   `409 idempotency_conflict` 不可原样重试:等待不会消除冲突,先查询 `generationId`、核对原请求。
   历史指纹缺失时联系我方,不要盲目换键重投。
   **其余 `4xx` 一律是请求本身的问题,改请求再发** —— 原样重试只会反复失败(并可能反复扣费退费)。

---

## 1. 接入方式

| 项 | 值 |
|---|---|
| Base URL | `https://wangpaiai.com/api/v1` |
| 协议 | HTTPS REST,UTF-8。**除两个例外,请求与响应都是 JSON**:`POST /api/v1/uploads` 的请求是 `multipart/form-data`(响应仍是 JSON);`/api/v1/docs` 与 `/api/v1/docs.md` 返回 HTML / Markdown |
| 鉴权 | Header `Authorization: Bearer <你的key>`,key 形如 `wp_live_…`,由我方发放 |
| CORS | 允许任意 Origin(标准 key 鉴权 API 惯例);生产集成建议服务器对服务器调用 |
| 限频 | 提交默认 100 次/分钟(可按双方约定对单个 key 调更高)、查询默认 120 次/分钟(key 的提交速率调得高于此值时,查单个任务进度按该值单独计)、上传默认 100 次/分钟(随 key 的提交速率覆盖一并生效);另有每日生成条数上限(双方约定) |
| 计费 | 提交时同步扣费;**失败不计费,已扣金额自动全额退回;异常可能待补退,到账以余额或账本为准**。对账以 `GET /api/v1/usage` 为准 |

Key 泄露请立即联系我方作废换新。

---

## 2. 端点总览

| 方法 | 路径 | 用途 |
|---|---|---|
| GET | `/api/v1/models` | **必调**。列出这把 Key 当前可用的模型 + 参数 schema + 报价 |
| POST | `/api/v1/uploads` | 上传参考图 / 参考视频 / 参考音频,换取站内 URL |
| POST | `/api/v1/generations` | 提交生成任务 |
| GET | `/api/v1/generations/{id}` | 查询任务状态 / 结果 |
| GET | `/api/v1/generations` | 分页列出历史任务(对账 / 补单) |
| GET | `/api/v1/account` | 自查余额 / 当日额度 / 回调验签密钥 |
| GET·POST | `/api/v1/credits` | 额度同步(**需单独授权**,默认 403) |
| GET | `/api/v1/usage?month=YYYY-MM` | 用量对账(结算基准) |
| GET | `/api/v1/docs` | 网页版文档(公开,无需鉴权) |
| GET | `/api/v1/docs.md` | 本文档(公开;带 Key 时附实时模型清单) |

---

## 3. 最短可用路径(三步)

```bash
KEY="wp_live_你的key"
BASE="https://wangpaiai.com/api/v1"

# 第 1 步:拿到当前可用模型和它的参数表 —— 不要跳过这一步
curl -sS "$BASE/models" -H "Authorization: Bearer $KEY"

# 第 2 步:提交(modelId 和 inputs 的键都来自第 1 步的返回)
curl -sS -X POST "$BASE/generations" \
  -H "Authorization: Bearer $KEY" \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: $(uuidgen)" \
  -d '{"modelId":"wp_xxxxxxxxxxxx","inputs":{"prompt":"日落海面,电影感","duration":"5","quality":"720p","aspect_ratio":"16:9"}}'

# 第 3 步:轮询(每 5–10 秒一次),直到 status 离开 processing
curl -sS "$BASE/generations/cmb…" -H "Authorization: Bearer $KEY"
```

---

## 4. `GET /api/v1/models` — 模型目录(唯一权威)

只列出**这把 Key 当前可用**的模型。返回结构:

```json
{
  "models": [
    {
      "id": "wp_xxxxxxxxxxxx",
      "name": "模型显示名 (wp_xxxxxxxxxxxx)",
      "outputTypes": ["videoUrl"],
      "capabilities": ["mixed-to-video"],
      "priceCredits": 25,
      "priceByTier": { "5/720p": 25, "15/720p": 75 },
      "proratesByDuration": false,
      "priceTiers": [
        { "inputs": { "duration": "5", "quality": "720p" }, "priceCredits": 25 },
        { "inputs": { "duration": "15", "quality": "720p" }, "priceCredits": 75 }
      ],
      "inputs": [
        { "id": "prompt", "type": "text", "label": "提示词", "required": false, "max": 5000 },
        { "id": "image1", "type": "imageUrl", "label": "参考图片 1", "required": false },
        { "id": "quality", "type": "enum", "label": "画质", "required": true,
          "options": ["720p"], "default": "720p" },
        { "id": "duration", "type": "enum", "label": "时长(秒)", "required": true,
          "options": ["5", "15"], "default": "5" }
      ]
    }
  ]
}
```

字段语义:

- **`id`** —— 提交时 `modelId` 传的就是它。`name` 末尾括号里重复了同一个 id,方便人工核对。
- **`inputs[]`** —— **这就是该模型的完整参数表**,提交时 `inputs` 对象的键 = 这里每项的 `id`。
  - `type`: `text` / `enum` / `number` / `boolean` / `imageUrl` / `videoUrl` / `audioUrl`
  - `required: true` 的必须传;`enum` 的值必须在 `options` 里(大小写不敏感,
    写错大小写会自动按声明值归一)
  - `default`:声明了 `default` 的枚举输入不传时,服务端会按声明值补齐(`duration` 除外)
  - `min` / `max`:`number` 的取值范围,或 `text` 的最大长度
- **`priceTiers`** —— **参数组合基础报价表**。每项的 `inputs` 可合并进提交请求,按全部参数匹配取
  `priceCredits`,不要用最低档替代无匹配组合。`perSecondBilling` 为 `false` 时不要自行按秒推算。部分支持参考视频的模型还会按
  服务端实测素材时长加费,该附加费不在目录档位价中;整单金额以提交响应的 `generation.cost` 为准。
- **`refVideoPriceMultiplier`** —— 参考视频计价倍数（`1` 或 `2`）。为 `2` 时，只要填写目录声明的任一 `videoUrl` 参考槽，所选 `priceTiers` 基础报价 ×2；多个视频不叠倍，不按参考秒数再加费。不带视频参考（纯文字、图片或音频）不加价。API 跟随价和手动价都按各自基础报价应用，目录价本身不预先翻倍。
- **`perSecondBilling`** —— 为 `true` 时(视频超分、视频转白膜),`priceTiers[].priceCredits` 是
  **飞行币/源视频秒**;整单按每秒价 × `ceil(源视频秒数)` 收费。只传该模型声明的参数,
  **不用传 `duration`**;服务端核对源视频后自动填计费秒数。视频转白膜只需一个 `video_url`,
  支持 1–30 秒 MP4,无需提示词、画质或比例。源视频解码校验失败时不扣费、不派单。
- **`priceCredits` / `priceByTier` / `proratesByDuration`** —— 兼容旧客户端保留的基础计价信息,
  新接入一律以 `priceTiers` 为准。其中 `priceCredits` 取 `priceTiers` 最低档;
  `proratesByDuration` 是保留字段,恒为 `false`。

> **实现建议**:把这个响应缓存到内存,启动时拉一次、每天刷新一次;不要每次生成都拉,
> 也不要把结果落成代码常量。

---

## 5. 参考素材(图 / 视频 / 音频)怎么给

三种方式任选,都走同一套校验(格式按真实字节识别、单个 ≤ 50 MiB、参考视频按模型校验时长):

- **A. 直接把公网直链填进 `inputs`(最省事,推荐)**:`image_url` / `video_url` / `audio_url`
  (键名以该模型 `inputs[].id` 为准)可以直接填 `http(s)` 公网 URL,我方在提交时抓取并转存,
  **不需要先调 `/uploads`**。要求:不带鉴权就能 GET、30 秒内能下完;内网 / 本机 / 私有地址
  一律拒绝。抓取失败 → `400 invalid_request`(消息里写明是哪个字段、什么原因),超过 50 MiB →
  413;**都发生在扣费之前,不计费**。
- **B. `POST /api/v1/uploads` 发 JSON `{"url":"https://…","model":"<可选>"}`**:我方抓一次,
  返回站内 URL,同一素材多次提交时复用它更快。
- **C. `POST /api/v1/uploads` 发 `multipart/form-data`(字段 `file`)**:自己传文件,返回站内 URL。
- **用自己的生成结果接着做**:本账号生成结果里的 `resultUrl`(`/media-cache/…` 地址)可以直接填进下一次
  提交的参考字段,我方在提交时复制成站内素材,不用先下载再上传。只限这把 Key 所属账号自己的、仍在保存期内的
  作品;别人的作品或已过期 / 已删除的作品 → `400 invalid_request`,**不计费**。

```
POST /api/v1/uploads
Content-Type: multipart/form-data        # 方式 C:file=<文件> [model=<模型 id>]
Content-Type: application/json           # 方式 B:{"url":"https://…","model":"<可选>"}
```

- 必填字段 **`file`**。上传参考视频时建议同时传 **`model`**:接受当前可解析的公开 ID(稳定短 ID 或 `wp_` 别名),建议从 `GET /models` 清单中选择。它只用于参考视频规则校验,不代表该 Key 拥有模型生成权限;提交生成时仍会校验权限。
- 支持类型:图片 `image/png` `image/jpeg` `image/webp`;视频**仅** `video/mp4` / `video/quicktime`;
  音频 `audio/mpeg` `audio/wav` `audio/ogg`。**不支持 SVG / GIF / BMP / HEIC / AVIF / TIFF。**
- **格式以文件真实字节为准**,`Content-Type` 只作参考:声明与实际不符时按真实内容识别并据此
  决定落盘后缀,不会因此拒绝;字节不匹配任何受支持格式才返回 415。
- 少数同容器族冷门变体我方不猜(未注册 brand 的 MP4、极老的 moov-first MOV、带 ID3 的 MP3),
  这类文件不带 `Content-Type` 会 415,显式声明正确类型即可。
- ⚠️ 参考**视频**另有独立文件名规则:`filename` 后缀不是 `.mp4` / `.mov`(如 `.bin`)或与声明
  MIME 冲突时仍返回 415 `VIDEO_REFERENCE_FORMAT_UNSUPPORTED`;无后缀的文件名不受影响。
- 参考**图片**的**宽和高都必须严格大于 300px**:301×301 可以,300×300、230×410、200×500 都不可以,不再按总像素计算;不满足返回 422 `IMAGE_REFERENCE_TOO_SMALL`
  (错误信息带实际尺寸),上传、作品复用、`POST /generations` 里的外链图片及规则更新前上传的站内图在提交时都按同一规则校验。代理图片按真实字节读取尺寸,云端作品先恢复再校验;读不到尺寸时返回 422 `IMAGE_REFERENCE_METADATA_UNREADABLE`,在建单和扣费前拒绝。请重新上传或更换图片,**勿原样重试**。图片超分类模型不受此限制。
- 参考视频按模型校验时长:一般为**单个 2–15 秒**;支持 30 秒长视频的模型放宽到**单个/合计 30 秒**。同一次提交中站内可读取的参考视频**总时长不超过该模型的上限**。
  平台不会自动裁剪;清除隐私元数据时优先换壳，失败或成品检查不通过才重新编码。
- 需网关读取或内联参考图的模型，单张最多 50 MiB，整批参考图合计最多 60 MiB；模型自身更小的规格限制仍生效，仅透传 URL 的模型不使用这项额外批量限制。
- 单文件上限 **50 MiB**;每个账号共用 **512 MiB/小时** 上传字节预算，覆盖所有 Key、网页上传及生成请求中的参考素材入库；更换 Key 不会重置额度(超出 429 + `Retry-After`)。
- 全站上传存储达上限时返回 507 `storage_capacity_exceeded` —— 这不是上游故障,请联系我方,
  不要高频重试。

响应:

```json
{ "url": "https://wangpaiai.com/uploads/0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef.mp4" }
```

把这个 `url` 原样填进 `inputs` 里对应的参考字段(**键名以该模型 `inputs[].id` 为准**)。

素材默认私有,下载需本账号登录态或该账号的任一 API Key（Bearer,需有效且未撤销）。
同账号网页与各 Key 上传的私有素材均可互相读取和引用;匿名访问或跨账号私有引用会被拒绝。模型权限和计费按提交时使用的 Key 校验。
上游地址在提交/重试时重新鉴权并签名(24 小时),不要归档签名 URL。
旧 12 位链接继续公开只读;新 64 位私有素材的上游临时签名为 `/uploads/s/<expires>/<sig>/<id>.<ext>`,不含查询参数,不记录到公开日志。
私有素材读取禁止共享缓存;图片 EXIF/GPS/PNG 文本及音视频隐私标签会清除。格式/解码失败返回 422,
CPU 或内存名额满时等待，不以排队容量拒绝,处理超时、资源繁忙、处理器或存储不可用返回 503;失败不公开原件。

**人脸打码 `faceModeEnabled`(布尔,只有目录里列出它的模型才有,不传时按该条目录的 `default`)**:
开着时,参考图里的人脸先打码再交给模型;传 `false` 关闭。多数模型由我方打码(遮住五官,并在图片
左侧附五官特写),只处理参考图、不处理首帧 / 尾帧,这时打码的参考图必须是 JPG / PNG / WebP,
来源可以是公网直链(方式 A / B)、站内上传(方式 C)或本账号之前生成结果的 URL,其他格式在扣费前
拒绝、不计费;少数模型同时列出 `facePreset`(过脸方式),那是模型自带的人脸处理,按它的可选值
传。没列出 `faceModeEnabled` 的模型不要传 `true`(会 `400`),传 `false` 或不传都可以。

```bash
# 方式 A(一步):参考图直接给公网直链
curl -sS -X POST "$BASE/generations" -H "Authorization: Bearer $KEY" \
  -H "Content-Type: application/json" -H "Idempotency-Key: $(uuidgen)" \
  -d '{"modelId":"wp_xxxxxxxxxxxx","inputs":{"prompt":"…","image_url":"https://your-cdn.example.com/ref.jpg","duration":"5"}}'

# 方式 C(两步):先上传拿站内 URL,再提交
REF=$(curl -sS -X POST "$BASE/uploads" -H "Authorization: Bearer $KEY" \
  -F "file=@./ref.jpg;type=image/jpeg" | jq -r .url)

curl -sS -X POST "$BASE/generations" -H "Authorization: Bearer $KEY" \
  -H "Content-Type: application/json" -H "Idempotency-Key: $(uuidgen)" \
  -d "{\"modelId\":\"wp_xxxxxxxxxxxx\",\"inputs\":{\"prompt\":\"…\",\"image_url\":\"$REF\",\"duration\":\"5\"}}"
```

---

## 6. `POST /api/v1/generations` — 提交生成任务

请求体只有两个顶层字段(外加一个可选的 `callbackUrl`):

```json
{
  "modelId": "wp_xxxxxxxxxxxx",
  "inputs": {
    "prompt": "一只猫在雨中奔跑,电影感镜头",
    "duration": "5",
    "quality": "720p",
    "aspect_ratio": "16:9"
  },
  "callbackUrl": "https://你的接收地址"
}
```

- **`modelId`(必填)** —— 只接受 `GET /api/v1/models` 返回的 `id`。传真实内部模型 id 一律
  `400 model_unavailable`,不会兼容透传。
- **`inputs`(必填)** —— 键 = 该模型 `inputs[].id`;枚举值必须在 `options` 内
  (画幅传 `16:9`,不能传 `1920:1080` / `16x9`;大小写不敏感,写错大小写会自动归一),
  否则 `400 invalid_request`。
- **`callbackUrl`(可选)** —— `https://` 地址,≤2000 字符。这一单进终态时我方主动 POST 通知,
  免轮询,**无需任何开通流程**;非 https / 指向内网 → `400 invalid_request`(不计费)。
- 同一 Idempotency-Key 只重放相同的规范化请求。模型、inputs、outputType、promptMentions 或 callbackUrl 改变时返回 409 idempotency_conflict；历史任务缺少请求指纹时也返回此码及 generationId，请查询该任务，不要盲目换键重投。
- **强烈建议带 `Idempotency-Key` 请求头**(1–128 字符,如 UUID):网络超时后**用同一个 key
  重发**会返回**原任务**、**不会重复扣费**。新的生成意图用新 key。不带此头时每次 POST 都视为
  新任务并计费。
  - ⚠️ 重放返回的是原任务的**当前状态**,不是第一次那一刻的快照。
  - ⚠️⚠️ **不要用 HTTP 状态码判断任务结果 —— 只看 body 里的 `generation.status`。**
    `200` **不等于**成功、也**不保证**带 `resultUrl`:
    - `status:"done"` → 成功,取 `resultUrl`。
    - `status:"failed"` → **终态,停止轮询**,读 `error` 原因码;退款到账另核对余额或账本。
      ⚠️ 它同样返回 HTTP `200`,再怎么轮询也不会变成 `done`。
    - `status:"processing"` → 继续轮询。注意任务已出片但成品尚未完成我方入库时,
      也是 `200` + `status:"processing"` + `progress:99` + `resultUrl:null`(见第 7 节),
      这属于正常中间态,继续轮询即可。
- 提交在**建档之后**被当场拒绝时(400 / 503),错误响应顶层会带 `generationId`
  —— 该失败任务已在我方建档(失败不计费,已扣金额自动退回;异常可能待补退,到账另核对余额或账本),需要协查时把它一并发给我方。
  ⚠️ 建档前的校验类拒绝(参数 / 参考素材外链 / `callbackUrl` 等 400 `invalid_request`、`model_unavailable`)**不带** `generationId`。

**提示词长度上限默认 5000 字符**(按 UTF-16 计,表情符号算 2),后台可按模型调高或调低。
该上限作用于**每个 `text` 类型输入**,不止 `prompt`。

⚠️ 以 `GET /api/v1/models` 里该模型 `inputs[]` 中各 `text` 项的 `max` 为准:它已经取好
该模型的生效值,所以**照它填就一定不会因为长度被拒**。超出会在提交时返回
`400 invalid_request`(消息形如「提示词最多 N 个字符」),**不计费**。同一个模型的这个值
可能被调整,所以别把它写死在代码里,按目录读。

### 提示词里引用参考素材:`@1` / `@2`

带多个参考素材时,想在提示词里指明用第几个,写 `@1`、`@2`…——`@N` 是按
**图 → 视频 → 音频** 顺序对**已填充参考槽位**的稠密编号(上限 = 该模型的参考槽位总数,以 `GET /api/v1/models` 返回的 `inputs` 为准):纯参考图场景下
`@N` 就是第 N 张图;同时带参考视频/音频时编号继续往后数(图片占满后第一个视频是
`@N+1`,再往后是音频)。例:`"@1在@2里跳舞"`。

多张参考图也可以不数槽位键名,直接给 **`images` 数组**:`"images": ["url1","url2",…]`
按顺序填进该模型的参考图槽位(`images[0]` 即 `@1`、`images[1]` 即 `@2`)。与逐槽键名
混用时,同槽的显式字段(如 `image_url_2`)优先。以下情况都 → `400 invalid_request`:
数组长度超过该模型的参考图槽位数;`images` 不是数组或是空数组;元素不是非空字符串;
该模型没有参考图槽位。每个 URL 都可以是符合要求的公网 `http(s)` 直链或 `/uploads` 返回的站内地址；公网素材在扣费前抓取、校验并转存，失败不计费。

> ⚠️ 推荐 **`@` 紧跟数字**(`@1`)——参考类通道会在提交前把它归一到上游要求的格式。`@图1` / `[@图1]` / `@视频1`
> 这类带类型字的写法也会被识别并归一(按该类型内第 N 个计)。直接写 `图1` / `图2`
> 通常也能被上游理解,但不保证生效,正式集成请用 `@N`。

### 响应

异步任务返回 **202**(少数同步模型直接 200 + `status:"done"` + `resultUrl`):

```json
{
  "generation": { "id": "cmb…", "status": "processing", "progress": 0, "cost": 25, "outputType": "videoUrl" },
  "account": { "credits": 1234 }
}
```

- `generation.cost` = 本次扣的飞行币;`account.credits` = **扣费后**余额。
  扣费在提交时同步完成,所以同一个响应里就能拿到「扣了多少 + 还剩多少」,**无需**再调 `/account`。

---

## 7. `GET /api/v1/generations/{id}` — 查询状态 / 结果

建议**每 5–10 秒轮询一次**,直到 `status` 离开 `processing`。

```json
{
  "generation": {
    "id": "cmb…",
    "status": "done",
    "progress": 100,
    "model": "wp_xxxxxxxxxxxx",
    "prompt": "一只猫在雨中奔跑,电影感",
    "duration": "5",
    "ratio": "16:9",
    "quality": "720p",
    "outputType": "videoUrl",
    "cost": 25,
    "createdAt": "2026-08-17T08:00:00.000Z",
    "resultUrl": "https://wangpaiai.com/media-cache/ab12….mp4",
    "thumbUrl": "https://wangpaiai.com/media-cache/ab12….jpg",
    "mediaExpiresAt": "2026-08-24T08:00:00.000Z",
    "bucketKey": null
  }
}
```

- **`status`**:`processing` / `done` / `failed`(failed 不计费,已扣金额自动退回;异常可能待补退,到账以余额或账本为准)。
- **`failed` 时带中性原因码 `error` + 中文文案 `errorMessage`**(可直接展示给终端用户;程序判断分支在 `error` 码上,
  **不要**对 `errorMessage` 做字符串匹配 —— `reference_constraint` / `invalid_params` 能识别出具体原因时会带上实测数字,
  如「参考图宽度只有 203px,该模型要求至少 300px…」):
  | `error` | 含义 | 该怎么办 |
  |---|---|---|
  | `real_person_rejected` | 参考素材包含真实人物,该模型不支持真人素材 | 换成非真人素材,**不要原样重试** |
  | `copyright_rejected` | 提示词或参考素材涉及版权限制 | 改提示词/换素材,**不要原样重试** |
  | `generation_rejected` | 上游拒单但未返回具体原因(通常与内容或素材有关) | 可先**原样重试一次**(实测约一半能过),连续失败再调整提示词/素材 |
  | `reference_constraint` | 参考素材不符合模型要求(图片或视频的尺寸/分辨率/帧率/格式不符、文件过大、音频时长超限、音频需搭配图/视频) | 调整素材后重试,**不要原样重试** |
  | `reference_sync_pending` | 参考素材在上游尚未就绪(同步延迟),素材本身没问题 | **直接重试即可,无需修改素材** |
  | `content_moderated` | 内容被审核拦截 | 改提示词 / 换参考素材,**不要原样重试** |
  | `invalid_reference` | 参考素材地址或内容不可用 | 检查素材地址是否仍有效,必要时重新上传;公网直链本身受支持 |
  | `invalid_input` | 请求内容未过上游校验(参数非法、提示词引用了不存在的场景/节点) | 改请求,**不要原样重试** |
  | `invalid_params` | 请求参数不符合模型要求(比例/时长/画质不在支持范围、参考素材超总数上限、提示词缺失等) | 改参数组合,**不要原样重试** |
  | `generation_timeout` | 超时 | 可重试 |
  | `canceled` | 由系统或上游中止 | 可重试 |
  | `upstream_error` | 其它上游错误 | 可重试(建议指数退避) |
  > 当前异步失败响应中,`invalid_reference` 的固定 `errorMessage` 仍使用“请先通过 POST /api/v1/uploads 上传,再把返回的站内地址填进 inputs”的旧文案。这不表示禁止所有公网直链;请按 `error` 码检查地址和素材,符合要求的公网直链仍受支持。

- **`rejectedReferences`**(可选,字符串数组):上游**点名**了是哪几个参考素材被拒时才出现(目前见于
  `real_person_rejected`),值是你 `inputs` 里的键,如 `["image_url_2","image_url_5"]` —— 只换这几个素材即可;
  此时 `errorMessage` 也会说出是第几个。上游没点名时该字段**不存在**(不是空数组)。首次 `POST` 直接 400 时同样带。
- **`duration` / `ratio` / `quality`** 回显你提交时实际生效的档位,可二次核对。服务端不会偷改
  这些参数 —— 传入值若不在模型 `options` 内会在扣费前直接 400。`quality` 对应你传的 `quality`
  或 `resolution`(取决于该模型用哪个键),原样回显;无画质维度的模型为 `hd`;无画幅参数的模型
  `ratio` 回显 `16:9`。
- ⚠️ **`resultUrl` 有效期约 5 天**(以 `mediaExpiresAt` 为准),到期后文件清除、字段变 `null`
  —— **请在完成后及时下载转存到你方存储**。
- **`bucketKey`** —— 开通「加速通道」后,成品在你方存储桶里的对象名;未开通或未传完时为 `null`。
- **超时保护(按输出类型分档,不是统一 2 小时)**:「无进展」按**本次 attempt 的年龄**判定
  (透明重提的替换 attempt 重新计龄)——视频任务约 **90 分钟**无进展判失败并退款(部分模型放宽到 **2~4 小时**),
  另有 **6 小时**的绝对上限兜底(视频的真实长尾能到 30–90 分钟,所以这个窗口是故意留宽的);
  非视频任务分别是 **25 分钟 / 2 小时**;个别模型(如 m2v enhancor)有更短的 **25 分钟**放弃线。
  此外,任务已完成但成品持续无法入库的,完成 **2 小时**后同样判失败退款。失败不计费,已扣金额自动全额退回;异常可能待补退,到账以余额或账本为准。

---

## 8. 其余读接口

```
GET /api/v1/generations?status=done&limit=20&cursor=<上一页 nextCursor>
```
`status` 可选 `pending`/`processing`/`done`/`failed`;`limit` 默认 20、最大 100;`nextCursor`
为 `null` 表示到底。`cursor` 无效、不属于你这把 Key、或与 `status` 过滤不匹配 →
`400 invalid_request`。只返回你这把 Key 提交的任务。此接口不触发收尾;主动轮询 `GET /generations/{id}` 是最快的收尾方式,后台也有定时任务兜底,
所以即使你完全不轮询,任务最终也会进终态。

`status` 筛选使用数据库状态,返回的 `generation.status` 按媒体交付情况转换。
上游生成完成但媒体未入库时,`?status=done` 可返回
`{"status":"processing","progress":99,"resultUrl":null}`;`?status=processing` 不包含这些数据库已为 `done` 的任务。
要找全待交付任务,可不传 `status` 分页列出后逐条检查并查询单任务;下载需同时确认 `status:"done"` 和有效 `resultUrl`。

```
GET /api/v1/account
```
```json
{ "account": { "credits": 1234, "dailyCap": 100, "usedToday": 12, "remainingToday": 88, "webhookSecret": "whsec_…" } }
```

```
GET /api/v1/usage?month=2026-08
```
返回该月(北京时间日界)逐日用量。`done`、`byDuration`(按时长)与 `byTier`(按 `秒数/画质`,如
`"5/720p"`;无画质维度记为 `"5/hd"`)**按数据库 `done` 统计生成完成条数**,作为用量对账基数;
媒体未入库的任务也可能已计入,对外查询仍为 `processing / progress:99 / resultUrl:null`,不代表成品已交付。
`processing` 汇总数据库中尚未进入 `done/failed` 的任务(含 `pending`)。
`creditsSpent` 是所有非失败任务的已扣飞行币,**包含进行中的任务,不是仅已交付成品金额**。
这些数值是查询时的快照,会随收尾和失败变化;失败条数不证明退款已到账,退款需核对余额或账本。

```
GET  /api/v1/credits      # 读余额
POST /api/v1/credits      # 改余额
```
⚠️ **默认关闭,一律 `403 forbidden`**,需我方在后台单独授予「额度管理权限」。作用域只有这把
Key 绑定的账号;请求里的 `userId` / `email` 是**校验字段而非选择器**,填了就必须一致。
`POST` 的 `idempotencyKey` **必填**(1–128 字符);`delta`(有符号增减)与 `targetCredits`
(同步到该值)**二选一**;金额单位飞行币(最小 0.1,单笔绝对值上限 1,000,000);不会把余额
扣成负数(→ `402`)。`targetCredits` 差额为 0 的首次调用也会写一条 0 金额流水(返回
`applied: true`、`delta: 0`、`creditLogId` 非 null);`applied: false` 只表示
`idempotencyKey` 幂等重放、未再写入。GET 与 POST 共用同一个 30 次/分钟限流桶。

---

## 9. 错误码(程序只依赖 `code`,不要依赖 `error` 文案)

**所有 JSON 端点**的非 2xx 响应形如 `{ "error": "human readable message", "code": "stable_machine_code" }`。
(例外只有两个文档端点 `/api/v1/docs` 与 `/api/v1/docs.md` —— 它们返回 HTML / Markdown,不参与这个约定。)

| HTTP | code | 含义 | 处理 |
|---|---|---|---|
| 401 | `unauthorized` | key 缺失 / 无效 / 已作废 / 已停用 | 检查 `Authorization` 头 |
| 403 | `forbidden` | key 有效但没有该接口需要的能力,或试图操作别人的账号 | **不要换 key** —— 是权限没开 |
| 400 | `invalid_request` | 参数缺失或不合法(枚举越界、缺必填、素材抓取或校验失败、month 格式错) | 按提示改请求,**勿原样重试** |
| 400 | `model_unavailable` | 模型不存在 / 不在你 key 的可用范围 / 未定价 / 拼写错 | 用 `GET /models` 核对 `modelId` |
| 400 | `org_restricted` | 绑定账号所属团队的模型清单不允许该模型 | 联系团队管理员核对模型授权,不要原样重试 |
| 402 | `insufficient_credits` | 余额不足 | 联系我方充值 |
| 404 | `not_found` | 任务不存在或不属于你的 key | — |
| 409 | `conflict` | 并发冲突 | 稍后重试 |
| 409 | `idempotency_conflict` | 同一键的请求已变化或历史指纹不可核实 | 等待不会消除冲突;先查询 `generationId`、核对原请求;历史指纹缺失时联系我方,不要盲目换键重投 |
| 413 | `invalid_request` | 上传文件超过 50 MiB | 压缩或裁剪后重传 |
| 415 | `invalid_request` | 上传文件真实内容不是支持的格式 | 转换格式后重传 |
| 415 | `VIDEO_REFERENCE_FORMAT_UNSUPPORTED` | 参考视频不是 MP4/MOV | 转换后重传,**勿原样重试** |
| 422 | `VIDEO_REFERENCE_TOO_SHORT` | 参考视频短于该模型下限 | 换文件 |
| 422 | `VIDEO_REFERENCE_TOO_LONG` | 参考视频超过该模型上限 | 自行裁剪 |
| 422 | `VIDEO_REFERENCE_TOO_LARGE` | 已上传视频超过当前模型文件大小上限（普通参考视频仍为 50 MiB） | 压缩后重试 |
| 422 | `VIDEO_REFERENCE_TOTAL_TOO_LONG` | 单次提交参考视频总时长超该模型上限（默认 15 秒，支持 30 秒长视频的模型为 30 秒） | 减少或裁剪 |
| 422 | `VIDEO_REFERENCE_METADATA_UNREADABLE` | 无法读取参考视频格式或时长 | 换文件 |
| 422 | `IMAGE_REFERENCE_TOO_SMALL` | 参考图宽或高不大于 300px(图片超分豁免) | 换更清晰的图,两边都必须严格大于 300px |
| 422 | `IMAGE_REFERENCE_METADATA_UNREADABLE` | 无法读取图片尺寸,包括代理读取或云端恢复失败;提交前拒绝、不扣费 | 重新上传或更换图片 |
| 429 | `rate_limited` | 触发限频 | 按 `Retry-After`(秒)退避 |
| 429 | `daily_cap_exceeded` | 当日条数上限用完 | 次日(北京时间 0 点)恢复 |
| 507 | `storage_capacity_exceeded` | 本站上传存储达全局上限 | 联系我方,**不要高频重试** |
| 503 | `provider_unavailable` | 上游生成服务真的暂不可用(若本次已扣费会自动退回,异常可能待补退,到账以余额或账本为准;发生在扣费前的 503 本就没有扣费) | 按 `Retry-After` 或指数退避重试;429/409 另按各自规则处理 |
| 500 | `server_error` | 我方内部错误 | 联系我方 |

**按错误码处理**:`400` 修正请求,`402` 补足余额;`503` 退避重试,`429 rate_limited` 按 `Retry-After` 等待,`409 conflict` 稍后重试。`409 idempotency_conflict` 先查询原任务并核对请求,不可原样重试。`429 daily_cap_exceeded` 需等待日额度恢复。传输失败、尚不确定是否建单时复用原 `Idempotency-Key`;已确认失败后重新发起生成使用新 key。

### 常见报错速查

| 现象 | 多半原因 | 怎么改 |
|---|---|---|
| `400 invalid_request`,指出某参考字段抓取或校验失败 | 地址不可公开访问、下载超时、站内素材已失效或内容不符合要求 | 修复直链或更换素材;也可先上传文件拿站内地址 |
| `400 invalid_request`,含某字段「选项无效」 | 枚举值不在该模型 `options` 内(大小写写错不算,会自动归一) | 用 `GET /models` 对照该模型的 `options` |
| `400 invalid_request`,含「缺少必填参数 …」 | 漏传 `required:true` 的输入 | 按该模型 schema 补齐 |
| `400 model_unavailable` | id 写死了 / 拼错 / 该模型已下架 | 重新拉 `GET /models` |
| 参考图没生效 | 提示词引用写法不对(如 `@ 1` 中间有空格) | 推荐 `@1` / `@2`; `[@图1]` 等带 `@` 的类型写法可归一,裸 `图1` 不保证转换 |
| 失败任务 `error=invalid_input` | 提示词引用了不存在的场景/节点 | 去掉具名引用,改文字描述 |
| 失败任务 `error=invalid_params` | 参数组合不合法(比例/时长/画质不支持、参考素材超总数上限、缺提示词) | 按提示改参数组合,不要原样重试 |

---

## 10. Webhook 回调(可选,免轮询)

两种接入方式可混用,单次提交指定的地址优先;同一任务同一事件只入队一次,网络重试可能重复投递,接收方须去重(极少数先判失败、后又翻成成功的任务会先后收到
`generation.failed` 和 `generation.done` 两个事件):

- **方式一(自助,推荐)**:提交时在 body 里带 `"callbackUrl": "https://你的接收地址"`,
  该单进终态后回调该地址,**无需开通**。首次使用时系统自动为你的 key 生成验签密钥,
  调 `GET /api/v1/account` 读 `webhookSecret`(之后固定不变)。
- **方式二(key 级全局)**:把回调地址告诉我方,我方在后台为你这把 key 配置全局回调。
  提交时带了 `callbackUrl` 的单子以单子里的地址优先。

回调请求:

```
POST <你的回调地址>
Content-Type: application/json
X-Wangpai-Event: generation.done          # 或 generation.failed
X-Wangpai-Delivery: <本次投递 id>
X-Wangpai-Signature: sha256=<HMAC-SHA256(原始 body, 你的签名密钥)>

{ "event": "generation.done", "generation": { /* 与查询单任务同字段 */ } }
```

**务必校验签名**:用密钥对**原始请求体字节**做 HMAC-SHA256,与 `X-Wangpai-Signature` 常量时间比较。

```js
// Node
import crypto from "node:crypto";
function verify(rawBody, header, secret) {
  const expected = Buffer.from("sha256=" + crypto.createHmac("sha256", secret).update(rawBody).digest("hex"));
  const got = Buffer.from(String(header ?? ""));
  return expected.length === got.length && crypto.timingSafeEqual(expected, got);
}
```

```python
# Python
import hmac, hashlib
def verify(raw_body: bytes, header: str, secret: str) -> bool:
    expected = "sha256=" + hmac.new(secret.encode(), raw_body, hashlib.sha256).hexdigest()
    return hmac.compare_digest(expected, header)
```

- **重试**:非 2xx / 超时(10s)会指数退避重试(2/4/8… 分钟,封顶 6 小时,最多 8 次)。
- **SSRF 拦截判死**:投递时若你的回调地址被 SSRF 防护拦截(如 DNS 解析到内网地址),
  该次投递**直接判死、不再重试** —— 请改用公网可达的地址。
- **首次投递时延**:包含上游生成、发现完成并收尾、媒体下载入库和投递等待。当前仓库的兜底
  收尾每 5 分钟、投递每 2 分钟调度;收尾和主动查询会立即安排入库,不必固定再等一轮定时入库。
  执行预算、下载速度、积压和重试都可能延长等待,不保证固定送达时间。主动每 5–10 秒查询通常
  能更早发现完成。成功媒体必须先入库;失败事件不等媒体入库。
- **幂等**:同一任务同一事件只入队一次,但网络重试可能让你收到重复投递 ——
  请按 `generation.id` + `X-Wangpai-Event` 去重。
- Webhook 是**尽力推送**,不是对账依据;对账始终以 `GET /usage` 为准。

---

## 11. 加速通道交付(可选,成品直传你方存储桶)

从 `resultUrl` 拉取速度不理想时可开通:任务完成后由我方主动把成品上传进你方对象存储
(Cloudflare R2 或任何 S3 兼容存储),你从自己的桶/CDN 就近读取。

开通需提供:S3 兼容端点 / bucket 名 / 一对只需 `PutObject` 权限的 Access Key / (可选)路径前缀。

- 对象名固定为 `前缀 + 任务id + 扩展名`,任务 id 就是提交返回的 `generation.id`。
- 上传完成后轮询/回调载荷的 **`bucketKey`** 给出该对象名;回调会**等上传完成后再发**。
- 加速通道是**尽力交付**:上传持续失败时回调仍会发出、`bucketKey` 为 `null`,
  此时回退用 `resultUrl` 下载 —— **`resultUrl` 在 5 天窗口内始终有效,是兜底通道。**
- 只推开通之后完成的新任务,历史任务不补传。

---

## 12. 即用代码(submit → poll → download)

**Node(无依赖)**

```js
const BASE = "https://wangpaiai.com/api/v1";
const KEY = process.env.WANGPAI_KEY;
const H = { Authorization: `Bearer ${KEY}`, "content-type": "application/json" };

// 启动时拉一次目录,不要把 id / 参数写死
async function loadModels() {
  const r = await fetch(`${BASE}/models`, { headers: H }).then((x) => x.json());
  return r.models;
}

async function generate(modelId, inputs) {
  const idem = crypto.randomUUID();
  let r = await fetch(`${BASE}/generations`, {
    method: "POST",
    headers: { ...H, "Idempotency-Key": idem },
    body: JSON.stringify({ modelId, inputs }),
  }).then((x) => x.json());
  if (!r.generation) throw new Error(`${r.code}: ${r.error}`);
  const id = r.generation.id;
  while (r.generation.status === "processing") {
    await new Promise((s) => setTimeout(s, 5000));
    r = await fetch(`${BASE}/generations/${id}`, { headers: H }).then((x) => x.json());
  }
  if (r.generation.status !== "done") throw new Error(r.generation.error || "failed");
  return r.generation.resultUrl; // 5 天内下载转存
}
```

**Python(requests)**

```python
import os, time, uuid, requests
BASE, KEY = "https://wangpaiai.com/api/v1", os.environ["WANGPAI_KEY"]
H = {"Authorization": f"Bearer {KEY}"}

def load_models():
    return requests.get(f"{BASE}/models", headers=H).json()["models"]

def generate(model_id, inputs):
    r = requests.post(f"{BASE}/generations", headers={**H, "Idempotency-Key": str(uuid.uuid4())},
                      json={"modelId": model_id, "inputs": inputs}).json()
    if "generation" not in r:
        raise RuntimeError(f'{r.get("code")}: {r.get("error")}')
    gid = r["generation"]["id"]
    while r["generation"]["status"] == "processing":
        time.sleep(5)
        r = requests.get(f"{BASE}/generations/{gid}", headers=H).json()
    if r["generation"]["status"] != "done":
        raise RuntimeError(r["generation"].get("error", "failed"))
    return r["generation"]["resultUrl"]
```

可视化测试台(单文件 HTML,双击即用,可跑通整条流程):
`https://wangpaiai.com/api/v1/docs/playground`

---

## 附录 · 你这把 Key 当前可用的模型

本次请求**没有携带有效的 API Key**,所以无法附上实时模型清单。带上 Key 重新抓取本文档即可:

```bash
curl -sS https://wangpaiai.com/api/v1/docs.md -H "Authorization: Bearer wp_live_你的key"
```

或直接调用 `GET /api/v1/models`(同样的数据,JSON 格式)。

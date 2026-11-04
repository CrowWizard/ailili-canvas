const DEFAULT_FALLBACK = "操作失败，请稍后重试";
const HAN = /[\u3400-\u9fff]/;
const TECHNICAL_TEXT = /https?:\/\/|\b(?:Error|TypeError|SyntaxError|DOMException|AxiosError)\b|\bat\s+\S+\s*\(|[{}]|\[object\s|\b[a-z]+_[a-z_]+\b|(?:^|\n)\s*(?:stack|trace|cause)\s*:/i;
const BUSINESS_TERMS = /\b(?:API|HTTP|HTTPS|JSON|URL|URI|AI|Agent|Skill|Skills|WebDAV|S3|OSS|COS|R2|OBS|MinIO|OpenAI|Gemini|Google|Claude|GPT|Responses|Chat|Completions|Base64|MIME|PNG|JPEG|JPG|GIF|WebP|AVIF|MP4|WebM|MP3|WAV|AAC|FLAC|OGG|KB|MB|GB|TB|tokens?|access|key|Ctrl|Cmd|V)\b/gi;

function record(value: unknown): Record<string, unknown> | undefined {
    return value !== null && typeof value === "object" ? value as Record<string, unknown> : undefined;
}

function messageOf(value: unknown, depth = 0): string {
    if (depth > 3) return "";
    if (typeof value === "string") {
        const text = value.trim();
        if (text.startsWith("{")) {
            try { return messageOf(JSON.parse(text), depth + 1) || text; } catch { return text; }
        }
        return text;
    }
    const item = record(value);
    if (!item) return "";
    const response = record(item.response);
    const payload = record(response?.data);
    // Prefer the actual business response over an HTTP client's generic message.
    return messageOf(payload?.msg, depth + 1) || messageOf(payload?.error, depth + 1) || messageOf(payload?.message, depth + 1)
        || messageOf(item.message, depth + 1) || messageOf(item.msg, depth + 1) || messageOf(item.error, depth + 1);
}

function isBusinessChinese(message: string) {
    if (!HAN.test(message) || TECHNICAL_TEXT.test(message)) return false;
    if (/(?:失败|异常)[：:\s（(]*[45]\d\d[）)]?$/.test(message)) return false;
    const words = message.replace(BUSINESS_TERMS, "").replace(/\b[a-z][a-z\d.-]*\d[a-z\d.-]*\b/gi, "");
    return !/[a-z]/i.test(words);
}

function commentOf(value: unknown, depth = 0): string {
    if (depth > 6) return "";
    if (typeof value === "string") {
        const text = value.trim();
        if (text.startsWith("{")) {
            try { return commentOf(JSON.parse(text), depth + 1); } catch { return ""; }
        }
        const comment = /^task failed with status:\s*(?:FAIL|FAILED|ERROR),\s*message:\s*[^\r\n]*?,\s*comment:\s*([^\r\n]*)$/i.exec(text)?.[1]?.trim() || "";
        return safeComment(comment);
    }
    const item = record(value);
    if (!item) return "";
    const response = record(item.response);
    return commentOf(response?.data, depth + 1) || safeComment(item.comment)
        || commentOf(item.error, depth + 1) || commentOf(item.data, depth + 1) || commentOf(item.error_detail, depth + 1) || commentOf(item.detail, depth + 1)
        || commentOf(item.message, depth + 1) || commentOf(item.msg, depth + 1);
}

function safeComment(value: unknown): string {
    if (typeof value !== "string") return "";
    const text = value.trim();
    if (/(?:\b(?:api[_ -]?key|access[_ -]?key|secret|token|authorization|password|bearer)\b|密钥|口令|密码)\s*[:=：]|\b(?:sk|rk|pk)-[a-z\d_-]+/i.test(text)) return "";
    return isBusinessChinese(text) ? text : "";
}

/** Translate errors only at presentation boundaries; leave the original error and machine-readable fields intact. */
export function getErrorMessage(error: unknown, fallback = DEFAULT_FALLBACK): string {
    const comment = commentOf(error);
    if (comment) return comment;
    const message = messageOf(error);
    const safeFallback = isBusinessChinese(fallback) ? fallback : DEFAULT_FALLBACK;

    const item = record(error);
    const response = record(item?.response);
    const status = Number(item?.status ?? response?.status);
    const code = typeof item?.code === "string" ? item.code : "";
    const name = typeof item?.name === "string" ? item.name : "";
    const text = `${name} ${code} ${message}`;
    if (/存在待补款账单|awaiting[_ -]?payment|补足余额后由管理员结算/i.test(text)) {
        return "存在待补款账单，当前未提交新任务；补足余额并由管理员结算后，再重新生成";
    }
    if (/可用.*(?:算力点|积分).*不足|无法预授权|先补足余额|余额不足/i.test(text)) return "余额不足，请先充值";
    if (/insufficient[_ -]?(?:quota|balance|credit)|quota.{0,15}(?:exceed|exhaust)|billing.{0,15}(?:limit|quota)|credit.{0,15}(?:insufficient|exhaust)|额度不足/i.test(text)) return "可用额度不足，请检查账户余额或上游服务额度";
    if (/文本模型没有返回结构化内容|没有返回结构化内容|structured content/i.test(text)) return "文本处理失败，请稍后重试";
    if (isBusinessChinese(message) && !(status >= 400 && /(?:失败|异常)$/.test(message))) return message;
    if (/max[_ -]?(?:output|completion)[_ -]?tokens|output token.{0,30}(?:limit|exceed)|输出.{0,10}(?:令牌|token).{0,10}(?:上限|超出)/i.test(text)) return "模型输出长度超过上游限制，请降低输出长度或选择支持更长输出的模型";
    if (/context[_ -]?(?:length|window)|maximum context|too many tokens|token.{0,20}(?:budget|limit|exceed)|prompt.{0,20}(?:too long|exceed)|上下文.{0,20}(?:超|不足)|窗口.{0,10}超/i.test(text)) return "本轮内容超过所选模型的上下文窗口，请减少输入、附件或历史内容，或切换上下文更大的模型";
    if (status === 401 || /\b401\b|unauthori[sz]ed|invalid[_ -]?(?:api[_ -]?)?key|authentication|invalid token|expired token/i.test(text)) return "身份验证失败或登录已过期，请重新登录；使用自带密钥时请检查密钥配置";
    if (status === 403 || /\b403\b|forbidden|permission denied|access denied/i.test(text)) return "没有执行此操作的权限，请检查账户权限或上游服务授权";
    if (/NotAllowedError|SecurityError|permission.{0,12}(?:denied|not granted)/i.test(text)) return "浏览器未授予此操作所需的权限，请检查站点权限设置后重试";
    if (/NotReadableError|QuotaExceededError/i.test(text)) return "浏览器无法读取或保存本地文件，请检查文件权限和本地可用空间";
    if (status === 429 || /\b429\b|rate[_ -]?limit|too many requests|resource[_ -]?exhausted/i.test(text)) return "请求过于频繁或上游服务繁忙，请稍后再试";
    if (/timeout|timed out|deadline[_ ]exceeded|ETIMEDOUT|ECONNABORTED/i.test(text) || status === 408 || status === 504) return "请求超时，服务暂未返回结果，请稍后重试";
    if (/AbortError|CanceledError|cancelled|canceled|aborted|abort_err|用户.{0,5}(?:取消|停止)/i.test(text)) return "操作已停止";
    if (/unexpected EOF|stream.{0,20}(?:closed|ended|interrupt)|connection terminated/i.test(text)) return "响应连接意外中断，任务未能完成，请检查网络后重试";
    if (/finish[_ -]?reason.{0,15}(?:length|max_tokens)|max_tokens|incomplete.{0,20}(?:token|length)/i.test(text)) return "模型因输出长度限制而停止，请缩短任务或调整模型输出设置";
    if (/content[_ -]?filter|safety|blocked|moderation/i.test(text)) return "内容被上游安全策略拦截，请调整输入内容后重试";
    if (/network|failed to fetch|fetch failed|load failed|failed to load|ERR_NETWORK|ECONNRESET|ECONNREFUSED|ENOTFOUND|EAI_AGAIN|socket|disconnected|connection.{0,15}(?:closed|lost|reset)|offline/i.test(text)) return "网络连接失败，请检查网络和服务地址后重试";
    if (status >= 500 || /\b50[0-9]\b|bad gateway|service unavailable|internal server error|upstream.{0,20}(?:error|unavailable)/i.test(text)) return "服务暂时不可用，请稍后重试；如持续失败，请联系管理员查看日志";
    if (status === 404 || /\b404\b|not found/i.test(text)) return "请求的资源或接口不存在，请刷新后重试或检查服务配置";
    if (/unexpected token|invalid json|JSON\.parse|SyntaxError/i.test(text)) return "服务返回的数据格式异常，请稍后重试；详细原因请查看错误详情或日志";
    return message || code || name ? `${safeFallback}；详细原因请查看错误详情或日志` : safeFallback;
}

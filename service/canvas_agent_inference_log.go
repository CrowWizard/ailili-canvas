package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/CrowWizard/canvas/model"
)

const canvasInferenceLogLimit = 64 * 1024

// Complete JSON/SSE records are sanitized before entering the head/tail buffer.
// The pending record uses the existing text-response limit; capture never reads
// ahead or waits for record completion before returning bytes to the consumer.
type canvasAgentInferenceLog struct {
	runID, sessionID, model string
	secrets                 []string
	variants                []string
	replacer                *strings.Replacer
	request                 string
	response                *canvasInferenceCapture
}

type canvasInferenceCapture struct {
	body        canvasInferenceBuffer
	log         *canvasAgentInferenceLog
	pending     []byte
	sniffed     bool
	sse         bool
	lineLength  int
	lineLast    byte
	omitted     bool
	omittedAny  bool
	status      int
	contentType string
	bytesRead   int64
	readError   error
	eof         bool
}

func newCanvasAgentInferenceLog(exec *AgentExecution, ch model.ModelChannel) *canvasAgentInferenceLog {
	log := &canvasAgentInferenceLog{}
	log.addSecret(ch.APIKey)
	log.addSecretURL(ch.BaseURL)
	if exec != nil {
		log.runID, log.sessionID = exec.RunID, exec.SessionID
		log.model = agentString(exec.Config["textModel"])
		if log.model == "" {
			log.model = agentString(exec.Config["model"])
		}
		// Config can contain typed channel slices as well as decoded JSON maps.
		raw, _ := json.Marshal(exec.Config)
		var config any
		if json.Unmarshal(raw, &config) == nil {
			log.collectSecrets(config)
		}
	}
	return log
}

func (log *canvasAgentInferenceLog) Start(req *http.Request) {
	if log == nil {
		return
	}
	log.request, log.response = "", nil
	if req == nil {
		return
	}
	for name, values := range req.Header {
		if !canvasInferenceSensitiveKey(name) {
			continue
		}
		for _, value := range values {
			log.addSecret(value)
			if fields := strings.Fields(value); len(fields) == 2 {
				log.addSecret(fields[1])
			}
			if strings.EqualFold(name, "Cookie") {
				for _, cookie := range strings.Split(value, ";") {
					if _, secret, found := strings.Cut(cookie, "="); found {
						log.addSecret(strings.TrimSpace(secret))
					}
				}
			}
		}
	}
	if req.URL != nil {
		log.addSecretURL(req.URL.String())
	}
	var raw []byte
	var readErr error
	if req.GetBody == nil {
		readErr = fmt.Errorf("request GetBody unavailable; live body was not read")
	} else {
		var copyBody io.ReadCloser
		copyBody, readErr = req.GetBody()
		if readErr == nil && copyBody != nil {
			raw, readErr = io.ReadAll(copyBody)
			_ = copyBody.Close()
		} else if readErr == nil {
			readErr = fmt.Errorf("request GetBody returned no copy; live body was not read")
		}
	}
	var payload map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	_ = decoder.Decode(&payload)
	log.collectSecrets(payload)
	modelName := log.model
	if value, ok := payload["model"].(string); ok {
		modelName = value
	} else if req.URL != nil {
		if _, name, ok := strings.Cut(req.URL.Path, "/models/"); ok {
			modelName, _, _ = strings.Cut(name, ":")
		}
	}
	stream := payload["stream"]
	if req.URL != nil && strings.HasSuffix(req.URL.Path, ":streamGenerateContent") {
		stream = true
	}
	// Keep diagnostic budgets ahead of the potentially large prompt/schema. The
	// entire returned request fits SaveAICallLog's existing request byte limit.
	summary := struct {
		RunID               string `json:"runId"`
		SessionID           string `json:"sessionId"`
		Model               string `json:"model"`
		Stream              any    `json:"stream"`
		MaxTokens           any    `json:"max_tokens"`
		MaxCompletionTokens any    `json:"max_completion_tokens"`
		MaxOutputTokens     any    `json:"max_output_tokens"`
		Reasoning           any    `json:"reasoning"`
		ReasoningEffort     any    `json:"reasoning_effort"`
		GenerationConfig    any    `json:"generationConfig"`
		ResponseFormat      any    `json:"response_format"`
		Text                any    `json:"text"`
		StreamOptions       any    `json:"stream_options"`
	}{log.runID, log.sessionID, modelName, stream, payload["max_tokens"], payload["max_completion_tokens"], payload["max_output_tokens"], payload["reasoning"], payload["reasoning_effort"], payload["generationConfig"], payload["response_format"], payload["text"], payload["stream_options"]}
	parameters, _ := json.Marshal(summary)
	header := "canvas_agent_request parameters: " + log.sanitize(string(parameters))
	header = canvasInferenceBoundedText(header, canvasInferenceLogLimit/4)
	if readErr != nil {
		header += "\nrequestReadError: " + log.sanitize(readErr.Error())
	}
	header = canvasInferenceBoundedText(header, canvasInferenceLogLimit/4)
	body := log.sanitize(string(raw))
	log.request = header + "\nbody:\n" + canvasInferenceBoundedText(body, canvasInferenceLogLimit-len(header)-len("\nbody:\n"))
}

func (log *canvasAgentInferenceLog) Capture(resp *http.Response) {
	if log == nil || resp == nil {
		return
	}
	capture := &canvasInferenceCapture{log: log, status: resp.StatusCode, contentType: resp.Header.Get("Content-Type")}
	log.response = capture
	if resp.Body != nil {
		body := resp.Body
		resp.Body = &canvasInferenceReadCloser{Reader: io.TeeReader(body, capture), Closer: body, capture: capture}
	}
}

func (log *canvasAgentInferenceLog) RequestBody() string {
	if log == nil {
		return ""
	}
	return log.request
}

func (log *canvasAgentInferenceLog) ResponseBody() string {
	if log == nil || log.response == nil && log.request == "" {
		return ""
	}
	capture := log.response
	if capture == nil {
		capture = &canvasInferenceCapture{log: log}
	}
	metadata := struct {
		Status      int    `json:"upstreamStatus"`
		Received    bool   `json:"received"`
		ContentType string `json:"contentType"`
		BytesRead   int64  `json:"bytesRead"`
		Truncated   bool   `json:"truncated"`
		EOF         bool   `json:"eof"`
		ReadError   string `json:"readError,omitempty"`
	}{Status: capture.status, Received: log.response != nil, ContentType: capture.contentType, BytesRead: capture.bytesRead, Truncated: capture.body.truncated() || capture.omittedAny, EOF: capture.eof}
	if capture.readError != nil {
		metadata.ReadError = capture.readError.Error()
	}
	encoded, _ := json.Marshal(metadata)
	header := "canvas_agent_response: " + log.sanitize(string(encoded)) + "\nbody:\n"
	head, tail := capture.body.parts()
	body := head
	if capture.body.truncated() {
		body += "\n... [truncated; middle omitted] ...\n" + tail
	}
	body += capture.pendingLog()
	header = canvasInferenceBoundedText(header, canvasInferenceLogLimit/4)
	if !metadata.Truncated && len(header)+len(body) > canvasInferenceLogLimit {
		metadata.Truncated = true
		encoded, _ = json.Marshal(metadata)
		header = canvasInferenceBoundedText("canvas_agent_response: "+log.sanitize(string(encoded))+"\nbody:\n", canvasInferenceLogLimit/4)
	}
	return header + canvasInferenceBoundedText(body, canvasInferenceLogLimit-len(header))
}

type canvasInferenceReadCloser struct {
	io.Reader
	io.Closer
	capture *canvasInferenceCapture
}

func (body *canvasInferenceReadCloser) Read(p []byte) (int, error) {
	n, err := body.Reader.Read(p)
	if err == io.EOF {
		body.capture.eof = true
	} else if err != nil {
		body.capture.readError = err
	}
	return n, err
}

func (capture *canvasInferenceCapture) Write(p []byte) (int, error) {
	count := len(p)
	capture.bytesRead += int64(len(p))
	for len(p) > 0 {
		n := len(p)
		if newline := bytes.IndexByte(p, '\n'); newline >= 0 {
			n = newline + 1
		}
		part := p[:n]
		p = p[n:]
		newline := part[len(part)-1] == '\n'
		line := part
		if newline {
			line = line[:len(line)-1]
		}
		capture.lineLength += len(line)
		if len(line) > 0 {
			capture.lineLast = line[len(line)-1]
		}
		if !capture.omitted {
			if len(capture.pending)+len(part) > textResponseLimit {
				capture.pending = nil
				capture.omitted, capture.omittedAny = true, true
			} else {
				capture.pending = append(capture.pending, part...)
			}
		}
		if !capture.sniffed {
			first := bytes.TrimSpace(capture.pending)
			if len(first) > 0 && (newline || len(first) >= 6 || first[0] == '{' || first[0] == '[' || first[0] == '"' || first[0] == ':') {
				capture.sniffed = true
				capture.sse = bytes.HasPrefix(first, []byte("data:")) || bytes.HasPrefix(first, []byte("event:")) || bytes.HasPrefix(first, []byte("id:")) || bytes.HasPrefix(first, []byte("retry:")) || first[0] == ':'
			}
		}
		if newline {
			if capture.sse && (capture.lineLength == 0 || capture.lineLength == 1 && capture.lineLast == '\r') {
				capture.body.write([]byte(capture.pendingLog()))
				capture.pending = capture.pending[:0]
				capture.omitted = false
			}
			capture.lineLength, capture.lineLast = 0, 0
		}
	}
	return count, nil
}

func (capture *canvasInferenceCapture) pendingLog() string {
	if capture.omitted {
		return "\n... [omitted record exceeding 16 MiB log buffer] ...\n\n"
	}
	if capture.sse {
		return capture.log.sanitizeSSERecord(string(capture.pending))
	}
	return capture.log.sanitize(string(capture.pending))
}

// Store head + circular tail without shifting the tail on every streamed chunk.
type canvasInferenceBuffer struct {
	head, tail []byte
	position   int
	total      int64
}

func (buffer *canvasInferenceBuffer) write(p []byte) {
	buffer.total += int64(len(p))
	const half = canvasInferenceLogLimit / 2
	if len(buffer.head) < half {
		n := min(half-len(buffer.head), len(p))
		buffer.head = append(buffer.head, p[:n]...)
		p = p[n:]
	}
	if len(p) == 0 {
		return
	}
	if len(buffer.tail) < half {
		n := min(half-len(buffer.tail), len(p))
		buffer.tail = append(buffer.tail, p[:n]...)
		p = p[n:]
	}
	if len(p) >= half {
		copy(buffer.tail, p[len(p)-half:])
		buffer.position = 0
	} else if len(p) > 0 {
		n := copy(buffer.tail[buffer.position:], p)
		copy(buffer.tail, p[n:])
		buffer.position = (buffer.position + len(p)) % half
	}
}

func (buffer *canvasInferenceBuffer) truncated() bool { return buffer.total > canvasInferenceLogLimit }

func (buffer *canvasInferenceBuffer) parts() (string, string) {
	if !buffer.truncated() {
		return string(buffer.head) + string(buffer.tail), ""
	}
	tail := make([]byte, 0, len(buffer.tail))
	tail = append(tail, buffer.tail[buffer.position:]...)
	tail = append(tail, buffer.tail[:buffer.position]...)
	return canvasInferenceUTF8End(string(buffer.head)), canvasInferenceUTF8Start(string(tail))
}

// This is only SSE event framing: data lines are joined exactly as the existing
// readAgentSSE does, then credential/media handling uses the JSON decoder below.
func (log *canvasAgentInferenceLog) sanitizeSSERecord(raw string) string {
	lines := strings.Split(raw, "\n")
	data := make([]string, 0, 1)
	firstData := -1
	for index, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "data:") {
			if firstData < 0 {
				firstData = index
			}
			data = append(data, strings.TrimPrefix(strings.TrimPrefix(trimmed, "data:"), " "))
		}
	}
	var result strings.Builder
	for index, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "data:") {
			if index != firstData {
				continue
			}
			result.WriteString("data: ")
			result.WriteString(log.sanitize(strings.Join(data, "\n")))
		} else {
			result.WriteString(log.sanitize(line))
		}
		if index < len(lines)-1 {
			result.WriteByte('\n')
		}
	}
	return result.String()
}

func canvasInferenceSensitiveKey(key string) bool {
	var normalized [128]byte
	length := 0
	for index := range len(key) {
		char := key[index]
		if char == '_' || char == '-' || char == ' ' {
			continue
		}
		if length == len(normalized) {
			return false
		}
		if char >= 'A' && char <= 'Z' {
			char += 'a' - 'A'
		}
		normalized[length] = char
		length++
	}
	switch string(normalized[:length]) {
	case "apikey", "xapikey", "xgoogapikey", "accesskey", "secretaccesskey", "secretkey", "privatekey", "clientkey", "signingkey", "accesstoken", "refreshtoken", "authtoken", "xauthtoken", "apitoken", "idtoken", "bearertoken", "sessiontoken", "sessionkey", "authorization", "proxyauthorization", "password", "passwd", "clientpassword", "secret", "clientsecret", "credential", "credentials", "token", "proxykey", "cookie", "setcookie":
		return true
	}
	return false
}

// Provider JSON schemas describe fields, not credentials. In particular,
// properties.password.type="string" must not turn "string" into a global key.
func canvasInferenceSchemaField(key string, value any) bool {
	switch key {
	case "schema", "responseSchema", "responseJsonSchema", "parameters":
		definition, ok := value.(map[string]any)
		if !ok {
			return false
		}
		for _, keyword := range []string{"type", "$schema", "properties", "$defs", "definitions", "items", "anyOf", "oneOf", "allOf", "$ref"} {
			if _, found := definition[keyword]; found {
				return true
			}
		}
	}
	return false
}

func (log *canvasAgentInferenceLog) collectSecrets(value any) {
	switch value := value.(type) {
	case map[string]any:
		for key, item := range value {
			if canvasInferenceSchemaField(key, item) {
				continue
			}
			if canvasInferenceSensitiveKey(key) {
				log.collectSecretValues(item)
			} else if strings.EqualFold(key, "baseUrl") {
				if text, ok := item.(string); ok {
					log.addSecretURL(text)
				}
			}
			log.collectSecrets(item)
		}
	case []any:
		for _, item := range value {
			log.collectSecrets(item)
		}
	}
}

func (log *canvasAgentInferenceLog) collectSecretValues(value any) {
	switch value := value.(type) {
	case string:
		log.addSecret(value)
		if scheme, token, found := strings.Cut(value, " "); found && (strings.EqualFold(scheme, "Bearer") || strings.EqualFold(scheme, "Basic")) {
			log.addSecret(strings.TrimSpace(token))
		}
	case float64:
		log.addSecret(fmt.Sprint(value))
	case map[string]any:
		for _, item := range value {
			log.collectSecretValues(item)
		}
	case []any:
		for _, item := range value {
			log.collectSecretValues(item)
		}
	}
}

func (log *canvasAgentInferenceLog) addSecret(secret string) {
	if secret == "" {
		return
	}
	for _, known := range log.secrets {
		if known == secret {
			return
		}
	}
	log.secrets = append(log.secrets, secret)
	log.variants, log.replacer = nil, nil
}

func (log *canvasAgentInferenceLog) addSecretURL(raw string) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return
	}
	unsafe := parsed.User != nil
	if parsed.User != nil {
		log.addSecret(parsed.User.String())
		password, _ := parsed.User.Password()
		log.addSecret(password)
	}
	for key, values := range parsed.Query() {
		if canvasInferenceSensitiveKey(key) || strings.EqualFold(key, "key") {
			unsafe = true
			for _, value := range values {
				log.addSecret(value)
			}
		}
	}
	if unsafe {
		log.addSecret(raw)
	}
}

func (log *canvasAgentInferenceLog) secretVariants() []string {
	if log.variants != nil {
		return log.variants
	}
	seen := make(map[string]bool)
	for _, secret := range log.secrets {
		encoded, _ := json.Marshal(secret)
		for _, value := range []string{secret, string(encoded[1 : len(encoded)-1]), url.QueryEscape(secret), url.PathEscape(secret)} {
			seen[value] = true
		}
	}
	values := make([]string, 0, len(seen))
	for value := range seen {
		values = append(values, value)
	}
	sort.Slice(values, func(i, j int) bool { return len(values[i]) > len(values[j]) })
	log.variants = values
	return values
}

var (
	canvasInferenceBase64Fragment = regexp.MustCompile(`[A-Za-z0-9+/=]{512,}`)
	canvasInferenceJSONKey        = regexp.MustCompile(`("(?:\\.|[^"\\])*")\s*:`)
	canvasInferenceJSONScalar     = regexp.MustCompile(`("(?:\\.|[^"\\])*")\s*:\s*("(?:\\.|[^"\\])*"?|[^\s,}\]\[{"\r\n][^,}\]\r\n]*)`)
)

func (log *canvasAgentInferenceLog) sanitize(raw string) string {
	if raw == "" {
		return ""
	}
	raw = RedactMediaAccessSecrets(raw)
	if log.replacer == nil {
		pairs := make([]string, 0, len(log.secrets)*2)
		for _, secret := range log.secretVariants() {
			pairs = append(pairs, secret, "[redacted]")
		}
		log.replacer = strings.NewReplacer(pairs...)
	}
	raw = log.replacer.Replace(raw)
	var payload any
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	if json.Valid([]byte(raw)) && decoder.Decode(&payload) == nil {
		canvasInferenceRedactJSON(&payload)
		redactLargeLogStrings(&payload)
		if encoded, err := json.Marshal(payload); err == nil {
			return string(encoded)
		}
	}
	// Incomplete/error records still need credential protection. Structured
	// credential values cannot be safely recovered from malformed JSON: omit
	// that record rather than retaining an unidentified password/token fragment.
	for _, match := range canvasInferenceJSONKey.FindAllStringSubmatchIndex(raw, -1) {
		var key string
		_ = json.Unmarshal([]byte(raw[match[2]:match[3]]), &key)
		value := strings.TrimSpace(raw[match[1]:])
		if canvasInferenceSensitiveKey(key) && len(value) > 0 && (value[0] == '{' || value[0] == '[') {
			return "[unparseable JSON credential record redacted]"
		}
	}
	raw = canvasInferenceJSONScalar.ReplaceAllStringFunc(raw, func(field string) string {
		match := canvasInferenceJSONKey.FindStringSubmatch(field)
		var key string
		if len(match) > 1 && json.Unmarshal([]byte(match[1]), &key) == nil && canvasInferenceSensitiveKey(key) {
			return match[1] + `:"[redacted]"`
		}
		return field
	})
	raw = canvasInferenceBase64Fragment.ReplaceAllStringFunc(redactLargePlainLogText(raw), func(fragment string) string {
		if len(fragment) > 4096 {
			return "[redacted large base64/string]"
		}
		return fragment
	})
	return strings.ToValidUTF8(raw, "�")
}

func canvasInferenceRedactJSON(value *any) {
	switch typed := (*value).(type) {
	case map[string]any:
		for key, item := range typed {
			if canvasInferenceSchemaField(key, item) {
				continue
			}
			if canvasInferenceSensitiveKey(key) {
				typed[key] = "[redacted]"
				continue
			}
			canvasInferenceRedactJSON(&item)
			typed[key] = item
		}
	case []any:
		for index := range typed {
			canvasInferenceRedactJSON(&typed[index])
		}
	}
}

func canvasInferenceBoundedText(text string, limit int) string {
	if len(text) <= limit {
		return strings.ToValidUTF8(text, "�")
	}
	const marker = "\n... [truncated; middle omitted] ...\n"
	if limit <= len(marker) {
		return canvasInferenceUTF8End(marker[:max(0, limit)])
	}
	half := (limit - len(marker)) / 2
	return canvasInferenceUTF8End(text[:half]) + marker + canvasInferenceUTF8Start(text[len(text)-(limit-len(marker)-half):])
}

func canvasInferenceUTF8End(text string) string {
	if len(text) == 0 {
		return text
	}
	start := len(text) - 1
	for start > 0 && !utf8.RuneStart(text[start]) {
		start--
	}
	if !utf8.FullRuneInString(text[start:]) {
		text = text[:start]
	}
	return strings.ToValidUTF8(text, "�")
}

func canvasInferenceUTF8Start(text string) string {
	for len(text) > 0 && !utf8.RuneStart(text[0]) {
		text = text[1:]
	}
	return strings.ToValidUTF8(text, "�")
}

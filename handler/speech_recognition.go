package handler

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/service"
	"github.com/gorilla/websocket"
)

var voiceInputUpgrader = websocket.Upgrader{
	ReadBufferSize: 4096, WriteBufferSize: 4096, CheckOrigin: voiceInputOriginAllowed,
}

// VoiceInput uses the existing authenticated cookie context; no provider key reaches the browser.
func VoiceInput(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok || user.ID == "" || user.Role == model.UserRoleGuest {
		FailWithStatus(w, http.StatusUnauthorized, "请先登录")
		return
	}
	if !service.SpeechRecognitionConfigured() {
		FailWithStatus(w, http.StatusServiceUnavailable, "语音识别服务尚未配置，请联系管理员")
		return
	}
	conn, err := voiceInputUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	service.RunSpeechRecognition(r.Context(), conn)
}

func voiceInputOriginAllowed(r *http.Request) bool {
	originHeader := strings.TrimSpace(r.Header.Get("Origin"))
	if originHeader == "" {
		return true
	}
	origin, err := url.Parse(originHeader)
	if err != nil || origin.User != nil || origin.Host == "" || origin.Path != "" || origin.RawQuery != "" || origin.Fragment != "" {
		return false
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") {
		scheme = "https"
	}
	return strings.EqualFold(origin.Scheme, scheme) && strings.EqualFold(origin.Host, r.Host)
}

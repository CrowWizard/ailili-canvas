export function connectVoiceInput() {
    return new WebSocket(`${location.protocol === "https:" ? "wss:" : "ws:"}//${location.host}/api/v1/voice-input`);
}

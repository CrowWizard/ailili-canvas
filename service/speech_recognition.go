package service

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/config"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

const (
	voiceInputMaxDuration = 2 * time.Minute
	voiceInputMaxAudio    = 3_840_000
	voiceInputMaxChunk    = 32 * 1024
	voiceProviderChunk    = 6_400
	voiceProviderURL      = "wss://openspeech.bytedance.com/api/v3/sauc/bigmodel_nostream"
)

type SpeechRecognitionEvent struct {
	Type    string `json:"type"`
	Text    string `json:"text,omitempty"`
	IsFinal bool   `json:"isFinal,omitempty"`
	Message string `json:"message,omitempty"`
}

type voiceInputFrame struct {
	messageType int
	payload     []byte
	err         error
}

type oneShotASRResponse struct {
	Result struct {
		Text string `json:"text"`
	} `json:"result"`
}

func SpeechRecognitionConfigured() bool {
	return strings.TrimSpace(config.Cfg.VolcengineASRAPIKey) != "" &&
		strings.TrimSpace(config.Cfg.VolcengineASRResourceID) != ""
}

// RunSpeechRecognition buffers one PCM16 utterance locally, then performs one final
// request through Volcengine's V3 streaming-input ASR protocol.
func RunSpeechRecognition(parent context.Context, conn *websocket.Conn) {
	ctx, cancel := context.WithTimeout(parent, voiceInputMaxDuration)
	defer cancel()
	conn.SetReadLimit(voiceInputMaxChunk)
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetReadDeadline(deadline.Add(time.Second))
	}
	if writeVoiceInputEvent(conn, SpeechRecognitionEvent{Type: "ready"}) != nil {
		return
	}

	incoming := make(chan voiceInputFrame, 8)
	go func() {
		defer close(incoming)
		for {
			messageType, payload, readErr := conn.ReadMessage()
			select {
			case incoming <- voiceInputFrame{messageType: messageType, payload: payload, err: readErr}:
			case <-ctx.Done():
				return
			}
			if readErr != nil {
				return
			}
		}
	}()

	audio := make([]byte, 0, voiceInputMaxAudio)
	for {
		select {
		case <-ctx.Done():
			writeVoiceInputEvent(conn, SpeechRecognitionEvent{Type: "error", Message: "语音识别超时或已取消，请重试"})
			return
		case frame, open := <-incoming:
			if !open || frame.err != nil {
				return
			}
			if frame.messageType == websocket.TextMessage {
				var command struct {
					Type string `json:"type"`
				}
				if json.Unmarshal(frame.payload, &command) != nil || command.Type != "stop" {
					writeVoiceInputEvent(conn, SpeechRecognitionEvent{Type: "error", Message: "语音输入消息格式无效"})
					return
				}
				if len(audio) == 0 {
					writeVoiceInputEvent(conn, SpeechRecognitionEvent{Type: "error", Message: "没有收到可识别的语音，请重试"})
					return
				}
				text, err := recognizeStreamingInput(ctx, audio)
				if err != nil {
					log.Printf("voice input V3 streaming-input recognition failed: %v", err)
					writeVoiceInputEvent(conn, SpeechRecognitionEvent{Type: "error", Message: "火山语音识别失败，请稍后重试"})
					return
				}
				if text != "" {
					if writeVoiceInputEvent(conn, SpeechRecognitionEvent{Type: "transcript", Text: text, IsFinal: true}) != nil {
						return
					}
				}
				writeVoiceInputEvent(conn, SpeechRecognitionEvent{Type: "done"})
				return
			}
			if frame.messageType != websocket.BinaryMessage || len(frame.payload)%2 != 0 || len(frame.payload) > voiceInputMaxChunk {
				writeVoiceInputEvent(conn, SpeechRecognitionEvent{Type: "error", Message: "语音音频格式无效"})
				return
			}
			if len(audio)+len(frame.payload) > voiceInputMaxAudio {
				writeVoiceInputEvent(conn, SpeechRecognitionEvent{Type: "error", Message: "单次语音输入不能超过两分钟"})
				return
			}
			audio = append(audio, frame.payload...)
		}
	}
}

func recognizeStreamingInput(ctx context.Context, audio []byte) (string, error) {
	requestID := uuid.NewString()
	requestHeader := http.Header{
		"X-Api-Key":         []string{strings.TrimSpace(config.Cfg.VolcengineASRAPIKey)},
		"X-Api-Resource-Id": []string{strings.TrimSpace(config.Cfg.VolcengineASRResourceID)},
		"X-Api-Request-Id":  []string{requestID},
		"X-Api-Connect-Id":  []string{requestID},
		"X-Api-Sequence":    []string{"-1"},
	}
	dialer := websocket.DefaultDialer
	conn, _, err := dialer.DialContext(ctx, voiceProviderURL, requestHeader)
	if err != nil {
		return "", err
	}
	defer conn.Close()

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetReadDeadline(deadline)
	}
	request := map[string]any{
		"user":    map[string]string{"uid": "infinite-canvas"},
		"audio":   map[string]any{"format": "pcm", "rate": 16000, "bits": 16, "channel": 1, "language": "zh-CN", "codec": "raw"},
		"request": map[string]any{"model_name": "bigmodel", "enable_itn": true, "enable_punc": true, "enable_ddc": false, "show_utterances": false, "result_type": "full"},
	}
	payload, err := gzipJSON(request)
	if err != nil {
		return "", err
	}
	if err := conn.WriteMessage(websocket.BinaryMessage, voiceFrame(0x10, 0x11, payload)); err != nil {
		return "", err
	}
	response, err := readOneShotResponse(conn)
	if err != nil {
		return "", err
	}
	for offset := 0; offset < len(audio); offset += voiceProviderChunk {
		end := offset + voiceProviderChunk
		if end > len(audio) {
			end = len(audio)
		}
		flag := byte(0)
		if end == len(audio) {
			flag = 2
		}
		compressed, err := gzipBytes(audio[offset:end])
		if err != nil {
			return "", err
		}
		if err := conn.WriteMessage(websocket.BinaryMessage, voiceFrame(0x20|flag, 0x01, compressed)); err != nil {
			return "", err
		}
		response, err = readOneShotResponse(conn)
		if err != nil {
			return "", err
		}
	}
	return strings.TrimSpace(response.Result.Text), nil
}

func voiceFrame(messageType byte, serializationCompression byte, payload []byte) []byte {
	frame := make([]byte, 8+len(payload))
	frame[0], frame[1], frame[2], frame[3] = 0x11, messageType, serializationCompression, 0
	binary.BigEndian.PutUint32(frame[4:8], uint32(len(payload)))
	copy(frame[8:], payload)
	return frame
}

func gzipJSON(value any) ([]byte, error) {
	payload, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return gzipBytes(payload)
}

func gzipBytes(payload []byte) ([]byte, error) {
	var buffer bytes.Buffer
	writer := gzip.NewWriter(&buffer)
	if _, err := writer.Write(payload); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func readOneShotResponse(conn *websocket.Conn) (oneShotASRResponse, error) {
	_, payload, err := conn.ReadMessage()
	if err != nil {
		return oneShotASRResponse{}, err
	}
	return parseOneShotResponse(payload)
}

func parseOneShotResponse(payload []byte) (oneShotASRResponse, error) {
	if len(payload) < 4 {
		return oneShotASRResponse{}, errors.New("语音服务响应格式无效")
	}
	headerSize := int(payload[0]&0x0f) * 4
	if headerSize < 4 || len(payload) < headerSize {
		return oneShotASRResponse{}, errors.New("语音服务响应头无效")
	}
	body := payload[headerSize:]
	switch payload[1] >> 4 {
	case 0x0f:
		if len(body) < 8 {
			return oneShotASRResponse{}, errors.New("语音服务错误响应无效")
		}
		messageSize := binary.BigEndian.Uint32(body[4:8])
		if uint64(messageSize) > uint64(len(body)-8) {
			return oneShotASRResponse{}, errors.New("语音服务错误响应长度无效")
		}
		return oneShotASRResponse{}, fmt.Errorf("provider code=%d message=%s", binary.BigEndian.Uint32(body[:4]), string(body[8:8+messageSize]))
	case 0x09:
		if len(body) < 8 {
			return oneShotASRResponse{}, errors.New("语音服务响应正文无效")
		}
		payloadSize := binary.BigEndian.Uint32(body[4:8])
		if uint64(payloadSize) > uint64(len(body)-8) {
			return oneShotASRResponse{}, errors.New("语音服务响应长度无效")
		}
		body = body[8 : 8+payloadSize]
		if payload[2]&0x0f == 1 {
			reader, err := gzip.NewReader(bytes.NewReader(body))
			if err != nil {
				return oneShotASRResponse{}, err
			}
			body, err = io.ReadAll(reader)
			_ = reader.Close()
			if err != nil {
				return oneShotASRResponse{}, err
			}
		}
		if payload[2]>>4 != 1 {
			return oneShotASRResponse{}, errors.New("语音服务响应序列化格式无效")
		}
		var response oneShotASRResponse
		if err := json.Unmarshal(body, &response); err != nil {
			return oneShotASRResponse{}, errors.New("语音服务响应正文无效")
		}
		return response, nil
	default:
		return oneShotASRResponse{}, errors.New("语音服务响应类型无效")
	}
}

func writeVoiceInputEvent(conn *websocket.Conn, event SpeechRecognitionEvent) error {
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return conn.WriteJSON(event)
}

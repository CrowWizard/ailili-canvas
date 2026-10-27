package service

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"testing"

	"github.com/CrowWizard/canvas/config"
)

func TestParseOneShotResponse(t *testing.T) {
	var compressed bytes.Buffer
	writer := gzip.NewWriter(&compressed)
	if _, err := writer.Write([]byte(`{"result":{"text":"你好"}}`)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	responsePayload := compressed.Bytes()
	frame := make([]byte, 12+len(responsePayload))
	frame[0], frame[1], frame[2], frame[3] = 0x11, 0x91, 0x11, 0
	binary.BigEndian.PutUint32(frame[4:8], 1)
	binary.BigEndian.PutUint32(frame[8:12], uint32(len(responsePayload)))
	copy(frame[12:], responsePayload)
	response, err := parseOneShotResponse(frame)
	if err != nil {
		t.Fatal(err)
	}
	if response.Result.Text != "你好" {
		t.Fatalf("response=%+v", response)
	}
}

func TestVoiceFrameUsesV3Header(t *testing.T) {
	payload := []byte("audio")
	frame := voiceFrame(0x22, 0x01, payload)
	if frame[0] != 0x11 || frame[1] != 0x22 || frame[2] != 0x01 || frame[3] != 0 {
		t.Fatalf("header=%x", frame[:4])
	}
	if binary.BigEndian.Uint32(frame[4:8]) != uint32(len(payload)) || !bytes.Equal(frame[8:], payload) {
		t.Fatalf("frame payload mismatch")
	}
}

func TestSpeechRecognitionConfiguredRequiresV3Credentials(t *testing.T) {
	original := config.Cfg
	t.Cleanup(func() { config.Cfg = original })
	config.Cfg.VolcengineASRAPIKey = ""
	config.Cfg.VolcengineASRResourceID = "volc.seedasr.sauc.duration"
	if SpeechRecognitionConfigured() {
		t.Fatal("configured with missing api key")
	}
	config.Cfg.VolcengineASRAPIKey = "apikey-test"
	config.Cfg.VolcengineASRResourceID = ""
	if SpeechRecognitionConfigured() {
		t.Fatal("configured with missing resource id")
	}
	config.Cfg.VolcengineASRResourceID = "volc.seedasr.sauc.duration"
	if !SpeechRecognitionConfigured() {
		t.Fatal("v3 credentials were not accepted")
	}
}

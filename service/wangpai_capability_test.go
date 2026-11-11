package service

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestWangpaiWanCapability(t *testing.T) {
	rule, err := parseVideoCapability(`{"video":{"template":"wangpai-wan3"}}`)
	if err != nil || rule == nil {
		t.Fatalf("wangpai capability unavailable: %v", err)
	}
	wan := videoTestRule(t, "wan3.0-openai")
	for _, role := range []string{"reference_video", "reference_audio"} {
		got, want := rule.Inputs[role], wan.Inputs[role]
		if got.MaxCount != want.MaxCount || got.MinSeconds != want.MinSeconds ||
			got.MaxSeconds != want.MaxSeconds || got.MaxTotalSeconds != want.MaxTotalSeconds {
			t.Fatalf("%s limits differ from Wan: %+v / %+v", role, got, want)
		}
	}
	if rule.Inputs["reference_video"].MaxBytes != 50<<20 {
		t.Fatal("wangpai 50 MiB upload limit not applied")
	}
	channel := model.ModelChannel{Protocol: "wangpai", Models: []string{"video-1"},
		ModelAliases: map[string]string{"video-1": "premium"}}
	if err := checkVideoCapabilityChannel(rule, channel, "premium"); err != nil {
		t.Fatal(err)
	}
	if checkVideoCapabilityChannel(rule, model.ModelChannel{Protocol: "openai-wan"}, "wan3") == nil {
		t.Fatal("wangpai template leaked into another protocol")
	}
	raw, _ := json.Marshal(rule)
	snapshot, err := decodeVideoCapabilitySnapshot(string(raw))
	if err != nil || !reflect.DeepEqual(snapshot, rule) {
		t.Fatalf("snapshot mismatch: %v", err)
	}
}

func TestWangpaiConfigurationManualExamples(t *testing.T) {
	data, err := os.ReadFile("../docs/backend/video-model-settings.md")
	if err != nil {
		t.Fatal(err)
	}
	examples := regexp.MustCompile("(?s)```json\\n(.*?)\\n```").FindAllSubmatch(data, -1)
	if len(examples) != 6 {
		t.Fatalf("expected six configuration examples, got %d", len(examples))
	}
	for _, example := range examples {
		if _, err := parseVideoCapability(string(example[1])); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWangpaiWanMediaLimits(t *testing.T) {
	rule := videoTestRule(t, "wangpai-wan3")
	for _, role := range []string{"reference_video", "reference_audio"} {
		limit := rule.Inputs[role]
		for _, seconds := range []float64{1, 15} {
			if err := validateVideoMediaFacts(limit, videoMediaFacts{Seconds: seconds}, limit.MaxBytes); err != nil {
				t.Fatal(err)
			}
		}
		for _, seconds := range []float64{0.999, 15.001, math.NaN()} {
			if validateVideoMediaFacts(limit, videoMediaFacts{Seconds: seconds}, 1) == nil {
				t.Fatalf("accepted %s duration=%v", role, seconds)
			}
		}
		if validateVideoMediaFacts(limit, videoMediaFacts{Seconds: 5}, limit.MaxBytes+1) == nil {
			t.Fatal("size overflow accepted")
		}
	}
}

func TestWangpaiPublicDirectoryCapability(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(wangpaiTestDirectory))
	}))
	defer server.Close()
	ai := model.AIModel{ModelID: "premium", Capabilities: `{"imageOperations":["preserve"]}`}
	channel := model.ModelChannel{Protocol: "wangpai", BaseURL: server.URL, Enabled: true,
		Models: []string{"video-1"}, ModelAliases: map[string]string{"video-1": "premium"}}
	got, err := wangpaiVideoModelsForChannels([]model.AIModel{ai}, []model.ModelChannel{channel})
	if err != nil || len(got) != 1 {
		t.Fatalf("directory %v %v", got, err)
	}
	var root map[string]json.RawMessage
	_ = json.Unmarshal([]byte(got[0].Capabilities), &root)
	var rule model.VideoCapability
	_ = json.Unmarshal(root["video"], &rule)
	if rule.Template != "wangpai-wan3" || !reflect.DeepEqual(rule.Output.SecondsOptions, []float64{5, 15}) ||
		string(root["imageOperations"]) != `["preserve"]` {
		t.Fatalf("unexpected directory %s", got[0].Capabilities)
	}
	if ai.Capabilities != `{"imageOperations":["preserve"]}` {
		t.Fatal("mutated stored model")
	}
	left := rule
	right, _ := wangpaiSchemaCapability(&rule, wangpaiTestSchema(t))
	right.Output.SecondsOptions = []float64{15}
	right.Inputs["reference_video"] = model.VideoInputLimit{MaxCount: 1}
	common, err := intersectWangpaiCapabilities(&left, right)
	if err != nil || !reflect.DeepEqual(common.Output.SecondsOptions, []float64{15}) || common.Inputs["reference_video"].MaxCount != 1 {
		t.Fatalf("intersection %v %v", common, err)
	}
}

func TestWangpaiSchemaCapability(t *testing.T) {
	base := videoTestRule(t, "wangpai-wan3")
	rule, err := wangpaiSchemaCapability(&base, wangpaiTestSchema(t))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rule.Output.SecondsOptions, []float64{5, 15}) || rule.Output.SmartDuration ||
		!reflect.DeepEqual(rule.Output.Resolutions, []string{"720p"}) || rule.Inputs["reference_video"].MaxCount != 2 ||
		rule.Inputs["reference_audio"].MaxCount != 2 || rule.Inputs["first_frame"].MaxCount != 0 {
		t.Fatalf("unexpected rule: %+v", rule)
	}
	if base.Inputs["reference_video"].MaxCount != 5 {
		t.Fatal("schema mutated base")
	}
	for _, seconds := range []string{"5", "15"} {
		body := []byte(`{"seconds":` + seconds + `,"resolution":"720p","generate_audio":false}`)
		if err := validateVideoRequest(rule, body, "application/json"); err != nil {
			t.Fatal(err)
		}
	}
	if validateVideoRequest(rule, []byte(`{"seconds":10,"generate_audio":false}`), "application/json") == nil {
		t.Fatal("non-enum duration allowed")
	}
	if validateVideoRequest(rule, []byte(`{"generate_audio":false}`), "application/json") == nil {
		t.Fatal("missing duration allowed")
	}
}

func TestWangpaiDuplicateDurationAndAbsentControls(t *testing.T) {
	base := videoTestRule(t, "wangpai-wan3")
	schema := wangpaiModel{ID: "video-1", Inputs: []wangpaiModelInput{
		{ID: "duration", Type: "enum", Options: []string{"5", "5", "15"}},
	}}
	rule, err := wangpaiSchemaCapability(&base, schema)
	if err != nil {
		t.Fatal(err)
	}
	if rule.Output.MaxSeconds != 15 || !reflect.DeepEqual(rule.Output.SecondsOptions, []float64{5, 15}) ||
		!rule.Output.OmitResolution || !rule.Output.OmitRatio {
		t.Fatalf("unexpected capability: %+v", rule.Output)
	}
	if err := validateVideoRequest(rule, []byte(`{"seconds":15,"generate_audio":false}`), "application/json"); err != nil {
		t.Fatal(err)
	}
}

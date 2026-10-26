package service

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestAnatomyFunctionRequestsDeclareStrictNativeTools(t *testing.T) {
	messages := []map[string]any{{"role": "system", "content": "system"}, {"role": "user", "content": "make an anatomy"}}
	for _, test := range []struct {
		name     string
		channel  model.ModelChannel
		endpoint string
	}{
		{"chat-completions", model.ModelChannel{Protocol: "openai"}, "/chat/completions"},
		{"responses", model.ModelChannel{Protocol: "responses"}, "/responses"},
		{"gemini", model.ModelChannel{Protocol: "gemini"}, GeminiModelActionPath("test-model", "streamGenerateContent")},
	} {
		t.Run(test.name, func(t *testing.T) {
			body, endpoint, err := anatomyFunctionRequest("test-model", messages, test.channel)
			if err != nil || endpoint != test.endpoint {
				t.Fatalf("request build: endpoint=%q err=%v", endpoint, err)
			}
			var request map[string]any
			if err := json.Unmarshal(body, &request); err != nil {
				t.Fatal(err)
			}
			if test.name == "gemini" {
				toolConfig := request["toolConfig"].(map[string]any)["functionCallingConfig"].(map[string]any)
				if toolConfig["mode"] != "ANY" || len(toolConfig["allowedFunctionNames"].([]any)) != len(anatomyFunctionSpecs()) {
					t.Fatalf("Gemini function calling not required: %#v", toolConfig)
				}
				declarations := request["tools"].([]any)[0].(map[string]any)["functionDeclarations"].([]any)
				if hasAdditionalProperties(declarations) {
					t.Fatal("Gemini schema contains unsupported additionalProperties")
				}
				return
			}
			if request["tool_choice"] != "required" || request["parallel_tool_calls"] != false {
				t.Fatalf("single native function call not required: %#v", request)
			}
			var tools []any
			if test.name == "responses" {
				tools = request["tools"].([]any)
			} else {
				tools = request["tools"].([]any)
			}
			if len(tools) != len(anatomyFunctionSpecs()) {
				t.Fatalf("unexpected tool count %d", len(tools))
			}
			for _, raw := range tools {
				tool := raw.(map[string]any)
				if test.name == "chat-completions" {
					tool = tool["function"].(map[string]any)
				}
				if tool["strict"] != true || tool["parameters"].(map[string]any)["additionalProperties"] != false {
					t.Fatalf("function parameters are not strict JSON Schema: %#v", tool)
				}
			}
		})
	}
}

func hasAdditionalProperties(value any) bool {
	switch current := value.(type) {
	case map[string]any:
		if _, ok := current["additionalProperties"]; ok {
			return true
		}
		for _, child := range current {
			if hasAdditionalProperties(child) {
				return true
			}
		}
	case []any:
		for _, child := range current {
			if hasAdditionalProperties(child) {
				return true
			}
		}
	}
	return false
}

func TestNormalizeAnatomyNativeFunctionCalls(t *testing.T) {
	cases := []struct {
		name     string
		channel  model.ModelChannel
		endpoint string
		body     string
		want     anatomyMakerCall
	}{
		{"chat", model.ModelChannel{Protocol: "openai"}, "/chat/completions", `{"choices":[{"finish_reason":"tool_calls","message":{"tool_calls":[{"type":"function","function":{"name":"read_reference","arguments":"{\"resource\":\"example-dial\"}"}}]}}]}`, anatomyMakerCall{Tool: "read_reference", Resource: "example-dial"}},
		{"responses", model.ModelChannel{Protocol: "responses"}, "/responses", `{"status":"completed","output":[{"type":"function_call","call_id":"c1","name":"finish","arguments":"{\"title\":\"Done\"}"}]}`, anatomyMakerCall{Tool: "finish", Title: "Done"}},
		{"gemini", model.ModelChannel{Protocol: "gemini"}, "/streamGenerateContent", `{"candidates":[{"content":{"parts":[{"functionCall":{"name":"plan_entities","args":{"entities":[{"id":"meter","name":"表","prompt":"精密测量表"}]}}}]}}]}`, anatomyMakerCall{Tool: "plan_entities", Content: `{"entities":[{"id":"meter","name":"表","prompt":"精密测量表"}],"scenes":null}`}},
		{"plan-with-scenes", model.ModelChannel{Protocol: "openai"}, "/chat/completions", `{"choices":[{"finish_reason":"tool_calls","message":{"tool_calls":[{"type":"function","function":{"name":"plan_entities","arguments":"{\"entities\":[{\"id\":\"meter\",\"name\":\"表\",\"prompt\":\"精密测量表\"}],\"scenes\":[{\"id\":\"overview\",\"name\":\"总览\",\"entities\":[\"meter\"]}]}"}}]}}]}`, anatomyMakerCall{Tool: "plan_entities", Content: `{"entities":[{"id":"meter","name":"表","prompt":"精密测量表"}],"scenes":[{"id":"overview","name":"总览","entities":["meter"]}]}`}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			normalized, err := normalizeAnatomyFunctionResponse([]byte(test.body), test.channel, test.endpoint)
			if err != nil {
				t.Fatal(err)
			}
			var got anatomyMakerCall
			if err := json.Unmarshal(normalized, &got); err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Fatalf("got %#v, want %#v", got, test.want)
			}
		})
	}
}

func TestNormalizeAnatomyFunctionCallsRejectsMultipleOrInvalidCalls(t *testing.T) {
	for _, body := range []string{
		`{"choices":[{"finish_reason":"tool_calls","message":{"tool_calls":[{"type":"function","function":{"name":"read_artifact","arguments":"{}"}},{"type":"function","function":{"name":"check_artifact","arguments":"{}"}}]}}]}`,
		`{"choices":[{"finish_reason":"stop","message":{"content":"please read the skill"}}]}`,
		`{"choices":[{"finish_reason":"tool_calls","message":{"tool_calls":[{"type":"function","function":{"name":"read_reference","arguments":"{\\\"path\\\":\\\"SKILL.md\\\",\\\"extra\\\":true}"}}]}}]}`,
	} {
		if _, err := normalizeAnatomyFunctionResponse([]byte(body), model.ModelChannel{Protocol: "openai"}, "/chat/completions"); err == nil {
			t.Fatalf("invalid native function response accepted: %s", body)
		}
	}
	if _, err := normalizeAnatomyFunctionResponse([]byte(`{"candidates":[{"content":{"parts":[{"functionCall":{"name":"read_artifact","args":{}}},{"functionCall":{"name":"check_artifact","args":{}}}]}}]}`), model.ModelChannel{Protocol: "gemini"}, "/streamGenerateContent"); err == nil || !strings.Contains(err.Error(), "multiple") {
		t.Fatalf("Gemini multiple function calls should be rejected: %v", err)
	}
}

func TestAnatomyFunctionCallAcceptsEmptyCheckArtifactArguments(t *testing.T) {
	call, err := anatomyCallFromFunction("check_artifact", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if call.Tool != "check_artifact" || call.Content != "" || call.Resource != "" || call.Title != "" {
		t.Fatalf("unexpected check_artifact call: %+v", call)
	}
}

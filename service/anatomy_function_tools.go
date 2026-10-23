package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/CrowWizard/canvas/model"
)

type anatomyFunctionSpec struct {
	name, description string
	parameters        map[string]any
}

func anatomyFunctionSpecs() []anatomyFunctionSpec {
	stringField := func(description string) map[string]any {
		return map[string]any{"type": "string", "description": description}
	}
	object := func(properties map[string]any, required ...string) map[string]any {
		return map[string]any{"type": "object", "properties": properties, "required": append([]string{}, required...), "additionalProperties": false}
	}
	entity := object(map[string]any{
		"id":     stringField("Stable English identifier, unique within the plan."),
		"name":   stringField("Chinese entity name."),
		"prompt": stringField("Concise image-generation description for this entity."),
	}, "id", "name", "prompt")
	plan := object(map[string]any{"entities": map[string]any{
		"type":  "array",
		"items": entity,
	}}, "entities")
	return []anatomyFunctionSpec{
		{name: "read_reference", description: "Read one allowlisted Anatomy skill, example, or reference file.", parameters: object(map[string]any{"path": stringField("Allowlisted relative resource path.")}, "path")},
		{name: "design", description: "Record the isometric composition, layers, draw order, and interaction design.", parameters: object(map[string]any{"content": stringField("Detailed Chinese design with all four required section headings.")}, "content")},
		{name: "plan_entities", description: "Plan one to eight independently illustrated entities.", parameters: plan},
		{name: "write_artifact", description: "Write the complete self-contained HTML artifact.", parameters: object(map[string]any{"content": stringField("Complete self-contained HTML; reference entity images with anatomy-entity IDs.")}, "content")},
		{name: "read_artifact", description: "Read the current HTML artifact before revising it.", parameters: object(map[string]any{})},
		{name: "check_artifact", description: "Run the required HTML structure and security checks.", parameters: object(map[string]any{})},
		{name: "finish", description: "Finish only after every required check succeeds.", parameters: object(map[string]any{"title": stringField("Chinese artifact title, one to 100 characters.")}, "title")},
	}
}

func anatomyOpenAITools() []any {
	specs := anatomyFunctionSpecs()
	tools := make([]any, 0, len(specs))
	for _, spec := range specs {
		tools = append(tools, map[string]any{"type": "function", "function": map[string]any{
			"name": spec.name, "description": spec.description, "parameters": spec.parameters, "strict": true,
		}})
	}
	return tools
}

func anatomyResponsesTools() []any {
	specs := anatomyFunctionSpecs()
	tools := make([]any, 0, len(specs))
	for _, spec := range specs {
		tools = append(tools, map[string]any{"type": "function", "name": spec.name, "description": spec.description, "parameters": spec.parameters, "strict": true})
	}
	return tools
}

func anatomyGeminiTools() []any {
	specs := anatomyFunctionSpecs()
	declarations := make([]any, 0, len(specs))
	for _, spec := range specs {
		parameters, _ := stripAnatomySchemaExtensions(spec.parameters).(map[string]any)
		declarations = append(declarations, map[string]any{"name": spec.name, "description": spec.description, "parameters": parameters})
	}
	return []any{map[string]any{"functionDeclarations": declarations}}
}

func stripAnatomySchemaExtensions(value any) any {
	switch current := value.(type) {
	case map[string]any:
		result := make(map[string]any, len(current))
		for key, child := range current {
			if key != "additionalProperties" {
				result[key] = stripAnatomySchemaExtensions(child)
			}
		}
		return result
	case []any:
		result := make([]any, len(current))
		for i := range current {
			result[i] = stripAnatomySchemaExtensions(current[i])
		}
		return result
	default:
		return value
	}
}

func anatomyToolNames() []string {
	specs := anatomyFunctionSpecs()
	names := make([]string, 0, len(specs))
	for _, spec := range specs {
		names = append(names, spec.name)
	}
	return names
}

func anatomyFunctionRequest(modelName string, messages []map[string]any, channel model.ModelChannel) ([]byte, string, error) {
	if IsGeminiChannel(channel) {
		body := GeminiMessagesRequestBody(modelName, messages)
		var payload map[string]any
		if err := json.Unmarshal(body, &payload); err != nil {
			return nil, "", err
		}
		delete(payload, "model")
		payload["tools"] = anatomyGeminiTools()
		payload["toolConfig"] = map[string]any{"functionCallingConfig": map[string]any{"mode": "ANY", "allowedFunctionNames": anatomyToolNames()}}
		payload["generationConfig"] = map[string]any{"temperature": 0.2}
		encoded, err := json.Marshal(payload)
		return encoded, GeminiModelActionPath(modelName, "streamGenerateContent"), err
	}
	if channel.Protocol == "responses" || channel.TextAPIMode == "responses" {
		input := make([]any, 0, len(messages)-1)
		instructions := ""
		for _, message := range messages {
			role := agentString(message["role"])
			if role == "system" {
				instructions = agentString(message["content"])
			} else {
				input = append(input, map[string]any{"role": role, "content": message["content"]})
			}
		}
		body, err := json.Marshal(map[string]any{
			"model": modelName, "instructions": instructions, "input": input, "temperature": 0.2,
			"stream": true, "tools": anatomyResponsesTools(), "tool_choice": "required", "parallel_tool_calls": false,
		})
		return body, "/responses", err
	}
	body, err := json.Marshal(map[string]any{
		"model": modelName, "messages": messages, "temperature": 0.2, "tools": anatomyOpenAITools(),
		"tool_choice": "required", "parallel_tool_calls": false,
	})
	return body, "/chat/completions", err
}

func normalizeAnatomyFunctionResponse(body []byte, channel model.ModelChannel, endpoint string) ([]byte, error) {
	protocol := textStreamProtocol(channel, endpoint)
	var name string
	var arguments json.RawMessage
	switch protocol {
	case "gemini":
		var response struct {
			Candidates []struct {
				Content struct {
					Parts []struct {
						FunctionCall *struct {
							Name string          `json:"name"`
							Args json.RawMessage `json:"args"`
						} `json:"functionCall"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
		}
		if err := json.Unmarshal(body, &response); err != nil || len(response.Candidates) != 1 {
			return nil, errors.New("Gemini response must contain exactly one candidate with a function call")
		}
		for _, part := range response.Candidates[0].Content.Parts {
			if part.FunctionCall != nil {
				if name != "" {
					return nil, errors.New("Gemini returned multiple function calls; one call per round is required")
				}
				name, arguments = part.FunctionCall.Name, part.FunctionCall.Args
			}
		}
	case "responses":
		var response struct {
			Output []struct {
				Type string          `json:"type"`
				Name string          `json:"name"`
				Args json.RawMessage `json:"arguments"`
			} `json:"output"`
		}
		if err := json.Unmarshal(body, &response); err != nil {
			return nil, errors.New("Responses returned invalid function output")
		}
		for _, item := range response.Output {
			if item.Type == "function_call" {
				if name != "" {
					return nil, errors.New("Responses returned multiple function calls; one call per round is required")
				}
				name, arguments = item.Name, item.Args
			}
		}
	default:
		var response struct {
			Choices []struct {
				FinishReason string `json:"finish_reason"`
				Message      struct {
					ToolCalls []struct {
						Type     string `json:"type"`
						Function struct {
							Name string          `json:"name"`
							Args json.RawMessage `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"message"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(body, &response); err != nil || len(response.Choices) != 1 {
			return nil, errors.New("Chat Completions must return exactly one choice with a function call")
		}
		choice := response.Choices[0]
		if choice.FinishReason != "tool_calls" || len(choice.Message.ToolCalls) != 1 || choice.Message.ToolCalls[0].Type != "function" {
			return nil, fmt.Errorf("Chat Completions returned %d function calls with finish reason %q; exactly one is required", len(choice.Message.ToolCalls), choice.FinishReason)
		}
		name, arguments = choice.Message.ToolCalls[0].Function.Name, choice.Message.ToolCalls[0].Function.Args
	}
	call, err := anatomyCallFromFunction(name, arguments)
	if err != nil {
		return nil, err
	}
	return json.Marshal(call)
}

func anatomyCallFromFunction(name string, raw json.RawMessage) (anatomyMakerCall, error) {
	decode := func(target any) error {
		argumentJSON := raw
		if len(bytes.TrimSpace(raw)) > 0 && bytes.TrimSpace(raw)[0] == '"' {
			var encoded string
			if err := json.Unmarshal(raw, &encoded); err != nil {
				return err
			}
			argumentJSON = []byte(encoded)
		}
		if len(bytes.TrimSpace(argumentJSON)) == 0 || bytes.TrimSpace(argumentJSON)[0] != '{' {
			return errors.New("function arguments must be a JSON object")
		}
		decoder := json.NewDecoder(bytes.NewReader(argumentJSON))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(target); err != nil {
			return err
		}
		if err := decoder.Decode(new(any)); err != io.EOF {
			return errors.New("trailing function arguments")
		}
		return nil
	}
	switch name {
	case "read_reference":
		var args struct {
			Path string `json:"path"`
		}
		if err := decode(&args); err != nil || args.Path == "" {
			return anatomyMakerCall{}, errors.New("invalid read_reference arguments")
		}
		return anatomyMakerCall{Tool: name, Path: args.Path}, nil
	case "design", "write_artifact":
		var args struct {
			Content string `json:"content"`
		}
		if err := decode(&args); err != nil || args.Content == "" {
			return anatomyMakerCall{}, fmt.Errorf("invalid %s arguments", name)
		}
		return anatomyMakerCall{Tool: name, Content: args.Content}, nil
	case "plan_entities":
		var args struct {
			Entities []anatomyEntity `json:"entities"`
		}
		if err := decode(&args); err != nil {
			return anatomyMakerCall{}, errors.New("invalid plan_entities arguments")
		}
		content, err := json.Marshal(args.Entities)
		if err != nil {
			return anatomyMakerCall{}, err
		}
		return anatomyMakerCall{Tool: name, Content: string(content)}, nil
	case "read_artifact", "check_artifact":
		var args struct{}
		if err := decode(&args); err != nil {
			return anatomyMakerCall{}, fmt.Errorf("invalid %s arguments", name)
		}
		return anatomyMakerCall{Tool: name}, nil
	case "finish":
		var args struct {
			Title string `json:"title"`
		}
		if err := decode(&args); err != nil || args.Title == "" {
			return anatomyMakerCall{}, errors.New("invalid finish arguments")
		}
		return anatomyMakerCall{Tool: name, Title: args.Title}, nil
	default:
		return anatomyMakerCall{}, fmt.Errorf("unknown native function %q", name)
	}
}

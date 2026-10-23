package service

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestAnatomySVGValidation(t *testing.T) {
	valid := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 600 400"><g transform="translate(10 20)"><rect width="100" height="60" fill="currentColor"/><text x="10" y="20">请求 &amp; 响应</text></g></svg>`
	result, err := ValidateAnatomySVG(valid)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = ValidateAnatomySVG(result); err != nil {
		t.Fatalf("normalized SVG must remain valid: %v", err)
	}
	for name, input := range map[string]string{
		"script":         `<svg><script>alert(1)</script></svg>`,
		"event":          `<svg onload="alert(1)"></svg>`,
		"foreign":        `<svg><foreignObject/></svg>`,
		"external":       `<svg><image href="https://example.com/a"/></svg>`,
		"style":          `<svg><path style="fill:red"/></svg>`,
		"url":            `<svg><path fill="url(https://example.com)"/></svg>`,
		"namespace":      `<svg xmlns="http://www.w3.org/1999/xhtml"><text>x</text></svg>`,
		"multipleRoots":  `<svg></svg><svg></svg>`,
		"trailingHTML":   `<svg></svg><img src="x"/>`,
		"directive":      `<!DOCTYPE svg><svg/>`,
		"processing":     `<?xml-stylesheet href="x"?><svg/>`,
		"malformed":      `<svg><g></svg>`,
		"textOutside":    "hello<svg/>",
		"nestedSVG":      `<svg><svg/></svg>`,
		"namespacedAttr": `<svg xmlns:x="urn:x" x:fill="red"/>`,
		"oversized":      `<svg>` + strings.Repeat(" ", 512*1024) + `</svg>`,
		"tooManyNodes":   `<svg>` + strings.Repeat("<g/>", 5001) + `</svg>`,
		"tooDeep":        `<svg>` + strings.Repeat("<g>", 65) + strings.Repeat("</g>", 65) + `</svg>`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ValidateAnatomySVG(input); err == nil {
				t.Fatal("unsafe SVG accepted")
			}
		})
	}
}

func TestAnatomyGenerationHTTPResponseRegression(t *testing.T) {
	svg, err := os.ReadFile("testdata/anatomy-http-request.svg")
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(AnatomyGenerationResult{Title: "浏览器请求流程", SVG: string(svg)})
	if err != nil {
		t.Fatal(err)
	}
	result, err := parseAnatomyGeneration(string(payload))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateAnatomySVG(result.SVG); err != nil {
		t.Fatalf("generated SVG must also pass validation when saving: %v", err)
	}
}

func TestAnatomySVGGradients(t *testing.T) {
	valid := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1200 760" color="#263746" role="img" aria-label="请求流程" version="1.1" preserveAspectRatio="xMidYMid meet"><!-- 背景 --><rect fill="url(#browser)" stroke="url(#server)" width="100" height="60"/><defs><linearGradient id="browser"><stop offset="0" stop-color="currentColor"/></linearGradient><radialGradient id="server" fx="0.5" fy="0.5" fr="0"><stop offset="1" stop-color="#fff"/></radialGradient></defs></svg>`
	result, err := ValidateAnatomySVG(valid)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(result, "<!--") || !strings.Contains(result, `fill="url(#browser)"`) {
		t.Fatalf("comments must be removed and gradients preserved: %s", result)
	}
	if _, err := ValidateAnatomySVG(result); err != nil {
		t.Fatalf("normalized gradients must remain valid: %v", err)
	}
	for name, input := range map[string]string{
		"missing":            `<svg><rect fill="url(#missing)"/></svg>`,
		"nonGradient":        `<svg><rect id="shape"/><path fill="url(#shape)"/></svg>`,
		"duplicateID":        `<svg><linearGradient id="g"/><radialGradient id="g"/></svg>`,
		"duplicateAttribute": `<svg color="red" color="blue"/>`,
		"invalidID":          `<svg><linearGradient id="bad id"/></svg>`,
		"external":           `<svg><rect fill="url(https://example.com/x#g)"/></svg>`,
		"data":               `<svg><rect fill="url(data:image/svg+xml;base64,PHN2Zy8+)"/></svg>`,
		"fallback":           `<svg><rect fill="url(#g) red"/><linearGradient id="g"/></svg>`,
		"escaped":            `<svg><rect fill="u\72l(#g)"/><linearGradient id="g"/></svg>`,
		"wrongAttribute":     `<svg color="url(#g)"><linearGradient id="g"/></svg>`,
		"gradientHref":       `<svg><linearGradient id="g" href="#g"/></svg>`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ValidateAnatomySVG(input); err == nil {
				t.Fatal("unsafe or unresolved reference accepted")
			}
		})
	}
}

func TestAnatomySVGValidationReason(t *testing.T) {
	_, err := ValidateAnatomySVG(`<svg><path onload="alert(1)"/></svg>`)
	if err == nil || !strings.Contains(err.Error(), "path") || !strings.Contains(err.Error(), "onload") {
		t.Fatalf("expected precise element and attribute rejection, got %v", err)
	}
}

func TestAnatomyGenerationParsing(t *testing.T) {
	payload, _ := json.Marshal(AnatomyGenerationResult{Title: "请求流程", SVG: `<svg viewBox="0 0 10 10"><text>你好</text></svg>`})
	if _, err := parseAnatomyGeneration("```json\n" + string(payload) + "\n```"); err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{`{}`, `not json`, `{"title":"x","svg":"<svg onload=\"x\"/>"}`} {
		if _, err := parseAnatomyGeneration(input); err == nil {
			t.Fatalf("invalid result accepted: %s", input)
		}
	}
}
func TestAnatomyRequiresUser(t *testing.T) {
	ctx := context.Background()
	if _, err := ListAnatomyProjects(ctx); err == nil {
		t.Fatal("list missing auth")
	}
	if _, err := GetAnatomyProject(ctx, "other"); err == nil {
		t.Fatal("get missing auth")
	}
	if _, err := SaveAnatomyProject(ctx, AnatomyProjectInput{}); err == nil {
		t.Fatal("save missing auth")
	}
	if _, err := GenerateAnatomySVG(ctx, AnatomyGenerationRequest{WorkflowAgentDraftRequest: WorkflowAgentDraftRequest{Prompt: "test"}}); err == nil {
		t.Fatal("generation missing auth")
	}
}

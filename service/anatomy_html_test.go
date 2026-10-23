package service

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestAnatomyHTMLValidation(t *testing.T) {
	input := `<!DOCTYPE html><html lang="zh"><head><title>图解</title><style>body{color:red}svg{fill:url(#g)}</style></head><body><svg><defs><linearGradient id="g"/></defs><rect/></svg><button onclick="play()">播放</button><script>function play(){document.body.dataset.step='1'}</script></body></html>`
	output, err := ValidateAnatomyHTML(input)
	if err != nil {
		t.Fatal(err)
	}
	if output != strings.Replace(input, "<head>", "<head>"+anatomyHTMLCSPMeta, 1) {
		t.Fatal("source changed beyond CSP insertion")
	}
	again, err := ValidateAnatomyHTML(output)
	if err != nil || again != output {
		t.Fatalf("not idempotent: %v", err)
	}
	for name, body := range map[string]string{
		"scriptSrc":   `<script src="https://example.com/a.js"></script>`,
		"image":       `<img src="//example.com/a">`,
		"relative":    `<img src="/private">`,
		"srcset":      `<img srcset="a 1x">`,
		"link":        `<a href="https://example.com">离开</a>`,
		"encodedLink": `<a href="&#106;avascript:alert(1)">离开</a>`,
		"frame":       `<iframe srcdoc="hello"></iframe>`,
		"object":      `<object data="a"></object>`,
		"form":        `<form><button>发送</button></form>`,
		"base":        `<base href="https://example.com">`,
		"refresh":     `<meta http-equiv="refresh" content="0;url=https://example.com">`,
		"csp":         `<meta http-equiv="Content-Security-Policy" content="default-src *">`,
		"stylesheet":  `<link rel="stylesheet" href="a.css">`,
		"cssURL":      `<style>body{background:url(https://example.com/a)}</style>`,
		"cssImport":   `<style>@import 'a.css';</style>`,
		"target":      `<a href="#a" target="_top">跳转</a>`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := ValidateAnatomyHTML(`<html><head></head><body>` + body + `</body></html>`); err == nil {
				t.Fatal("external primitive accepted")
			}
		})
	}
	for _, input := range []string{"", `<div>fragment</div>`, `<html><body>missing head</body></html>`, `<html><head></head><body>unclosed`, `<html><head></head><body></body></html><html></html>`, strings.Repeat("x", anatomyHTMLLimit+1)} {
		if _, err := ValidateAnatomyHTML(input); err == nil {
			t.Fatal("incomplete or oversized HTML accepted")
		}
	}
}

func TestAnatomyHTMLSizeBoundary(t *testing.T) {
	base := `<html><head></head><body></body></html>`
	input := strings.Replace(base, "<body>", "<body>"+strings.Repeat(" ", anatomyHTMLLimit-len(base)-len(anatomyHTMLCSPMeta)), 1)
	output, err := ValidateAnatomyHTML(input)
	if err != nil || len(output) != anatomyHTMLLimit {
		t.Fatalf("boundary rejected: %v", err)
	}
	if _, err := ValidateAnatomyHTML(output); err != nil {
		t.Fatal(err)
	}
	if _, err := ValidateAnatomyHTML(strings.Replace(input, "<body>", "<body> ", 1)); err == nil {
		t.Fatal("CSP must fit in size limit")
	}
}

func TestAnatomyReportBounds(t *testing.T) {
	report := model.AnatomyReport{Engine: "harbor", Steps: 2, ResourcesRead: []string{"SKILL.md"}, BrowserCheck: "not-run", BrowserDetails: "未运行"}
	if err := validateAnatomyReport(report); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(report)
	var decoded model.AnatomyReport
	if err := json.Unmarshal(data, &decoded); err != nil || decoded.BrowserCheck != "not-run" {
		t.Fatalf("report roundtrip: %v", err)
	}
	report.Warnings = []string{strings.Repeat("x", 16*1024)}
	if err := validateAnatomyReport(report); err == nil {
		t.Fatal("oversized report accepted")
	}
}

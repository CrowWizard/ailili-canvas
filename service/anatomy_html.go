package service

import (
	"encoding/json"
	"io"
	"regexp"
	"strings"

	"github.com/CrowWizard/canvas/model"
	"golang.org/x/net/html"
)

// HTML must only run in an opaque-origin iframe sandbox="allow-scripts".
// CSP is defense in depth, not a replacement for that sandbox.
const anatomyHTMLLimit = 8 << 20

const anatomyHTMLCSPMeta = `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; font-src 'none'; connect-src 'none'; media-src 'none'; object-src 'none'; frame-src 'none'; worker-src 'none'; base-uri 'none'; form-action 'none';">`

var anatomyCSSURL = regexp.MustCompile(`(?i)url\(\s*['"]?#[a-z_][a-z0-9_.-]*['"]?\s*\)`)

func validateAnatomyCSS(css string) bool {
	// Escapes/comments can hide imports or URL schemes. Keep the accepted CSS
	// straightforward; the browser CSP independently blocks network requests.
	lower := strings.ToLower(css)
	if strings.ContainsAny(lower, "\\") || strings.Contains(lower, "/*") || strings.Contains(lower, "@import") {
		return false
	}
	return !strings.Contains(anatomyCSSURL.ReplaceAllString(lower, ""), "url(")
}

// ValidateAnatomyHTML preserves inline script/style source and inserts a fixed
// policy before any generated head content. It does not sanitize scripts.
func ValidateAnatomyHTML(input string) (string, error) {
	fail := func() (string, error) {
		return "", safeMessageError{message: "HTML格式或安全校验失败：需要完整的自包含HTML，禁止外部资源、导航、表单和嵌入页面，最多8MiB"}
	}
	if len(input) == 0 || len(input) > anatomyHTMLLimit {
		return fail()
	}
	z := html.NewTokenizer(strings.NewReader(input))
	roots, heads, bodies := 0, 0, 0
	rootOpen, headOpen, bodyOpen, closed := false, false, false, false
	headEnd, position, policies := -1, 0, 0
	rawText := ""
	blocked := wordSet("iframe frame frameset object embed form base link portal")
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			if z.Err() != io.EOF {
				return fail()
			}
			break
		}
		raw := string(z.Raw())
		start := position
		position += len(raw)
		token := z.Token()
		switch kind {
		case html.StartTagToken, html.SelfClosingTagToken:
			tag := token.Data
			if closed || blocked[tag] {
				return fail()
			}
			switch tag {
			case "html":
				roots++
				if roots != 1 || rootOpen || kind == html.SelfClosingTagToken {
					return fail()
				}
				rootOpen = true
			case "head":
				heads++
				if !rootOpen || heads != 1 || bodies != 0 || kind == html.SelfClosingTagToken {
					return fail()
				}
				headOpen = true
				headEnd = position
			case "body":
				bodies++
				if !rootOpen || headOpen || heads != 1 || bodies != 1 || kind == html.SelfClosingTagToken {
					return fail()
				}
				bodyOpen = true
			default:
				if !headOpen && !bodyOpen {
					return fail()
				}
			}
			if tag == "meta" {
				for _, a := range token.Attr {
					if a.Key == "http-equiv" {
						if strings.EqualFold(a.Val, "Content-Security-Policy") && raw == anatomyHTMLCSPMeta && start == headEnd && policies == 0 {
							policies++
							continue
						}
						return fail()
					}
				}
			}
			for _, a := range token.Attr {
				key := strings.ToLower(a.Key)
				value := strings.TrimSpace(a.Val)
				if key == "target" || key == "srcdoc" || key == "srcset" || key == "action" || key == "formaction" || key == "ping" || key == "background" || key == "data" || key == "manifest" || key == "codebase" {
					return fail()
				}
				if key == "src" || key == "href" || key == "xlink:href" {
					if strings.HasPrefix(value, "#") {
						continue
					}
					if (tag == "img" || tag == "image") && key != "href" && strings.HasPrefix(value, "data:image/") {
						continue
					}
					return fail()
				}
				if key == "style" || key == "fill" || key == "stroke" {
					if !validateAnatomyCSS(value) {
						return fail()
					}
				}
			}
			if tag == "style" || tag == "script" {
				rawText = tag
			}
		case html.EndTagToken:
			switch token.Data {
			case "head":
				if !headOpen {
					return fail()
				}
				headOpen = false
			case "body":
				if !bodyOpen {
					return fail()
				}
				bodyOpen = false
			case "html":
				if !rootOpen || headOpen || bodyOpen || heads != 1 || bodies != 1 {
					return fail()
				}
				rootOpen = false
				closed = true
			}
			rawText = ""
		case html.TextToken:
			if rawText == "style" && !validateAnatomyCSS(token.Data) {
				return fail()
			}
			if !headOpen && !bodyOpen && strings.TrimSpace(token.Data) != "" {
				return fail()
			}
		}
	}
	if !closed || headEnd < 0 {
		return fail()
	}
	if policies == 0 {
		input = input[:headEnd] + anatomyHTMLCSPMeta + input[headEnd:]
	}
	if len(input) > anatomyHTMLLimit {
		return fail()
	}
	return input, nil
}

func validateAnatomyReport(report model.AnatomyReport) error {
	data, err := json.Marshal(report)
	if err != nil || len(data) > 16*1024 || report.Steps < 0 || report.Steps > 100 || len(report.ResourcesRead) > 64 || len(report.Warnings) > 64 {
		return safeMessageError{message: "生成报告无效或超过16KB"}
	}
	switch report.BrowserCheck {
	case "", "not-run", "passed", "failed":
	default:
		return safeMessageError{message: "浏览器检查状态无效"}
	}
	return nil
}

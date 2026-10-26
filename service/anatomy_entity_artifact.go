package service

import (
	"fmt"
	"io"
	"strings"

	"golang.org/x/net/html"
)

// \u4EC5\u66FF\u6362\u56FE\u7247\u5C5E\u6027\u4E2D\u7684\u5360\u4F4D\u7B26\uFF0C\u907F\u514D\u628A\u6A21\u578B\u6587\u672C\u4E2D\u7684\u5176\u4ED6\u5185\u5BB9\u5F53\u4F5C\u56FE\u7247\u5F15\u7528\u3002
func anatomyEntityPlaceholderAttr(tag, key string) bool {
	return (tag == "img" && key == "src") || (tag == "image" && (key == "href" || key == "xlink:href"))
}

// Expand only actual image attributes, never script or arbitrary model text.
// The template remains small and is the only source returned to the text model.
func (s *anatomyMakerState) renderEntityImages() (string, error) {
	if (!s.restored && len(s.entities) == 0) || len(s.images) != len(s.entities) {
		return "", fmt.Errorf("\u5168\u90E8\u5B9E\u4F53\u5FC5\u987B\u5148\u5B8C\u6210\u914D\u56FE")
	}
	used := make(map[string]bool, len(s.entities))
	if err := s.checkSceneAssembly(); err != nil {
		return "", err
	}
	var output strings.Builder
	z := html.NewTokenizer(strings.NewReader(s.artifact))
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			if z.Err() != io.EOF {
				return "", z.Err()
			}
			break
		}
		raw := string(z.Raw())
		if kind == html.StartTagToken || kind == html.SelfClosingTagToken {
			token := z.Token()
			changed := false
			for i := range token.Attr {
				attr := &token.Attr[i]
				if !strings.HasPrefix(attr.Val, "anatomy-entity:") {
					continue
				}
				id := strings.TrimPrefix(attr.Val, "anatomy-entity:")
				dataURL, exists := s.images[id]
				if !anatomyEntityPlaceholderAttr(token.Data, attr.Key) || !exists || !strings.HasPrefix(dataURL, "data:image/") {
					return "", fmt.Errorf("\u7EC4\u4EF6\u56FE\u7247\u5F15\u7528\u65E0\u6548\uFF1A%s\uFF1B\u987B\u5728SVG\u5185\u7528<image xlink:href=\"anatomy-entity:ID\">\u5F15\u7528\u5DF2\u751F\u6210ID", id)
				}
				attr.Val = dataURL
				used[id], changed = true, true
			}
			if changed {
				raw = token.String()
			}
		}
		if output.Len()+len(raw) > anatomyHTMLLimit-len(anatomyHTMLCSPMeta) {
			return "", fmt.Errorf("\u5185\u5D4C\u56FE\u7247\u540E\u7684\u4F5C\u54C1\u8D85\u8FC78MiB\uFF0C\u8BF7\u51CF\u5C11\u91CD\u590D\u7EC4\u4EF6")
		}
		output.WriteString(raw)
	}
	artifact := output.String()
	if strings.Contains(artifact, "anatomy-entity:") {
		return "", fmt.Errorf("\u4F5C\u54C1\u5305\u542B\u672A\u66FF\u6362\u7684\u7EC4\u4EF6\u56FE\u7247\u5360\u4F4D\u7B26")
	}
	for _, entity := range s.entities {
		if !used[entity.ID] {
			return "", fmt.Errorf("\u4F5C\u54C1\u7F3A\u5C11\u7EC4\u4EF6\u201C%s\u201D\u7684\u56FE\u7247\uFF0C\u8BF7\u5728SVG\u5185\u4F7F\u7528<image xlink:href=\"anatomy-entity:%s\">", entity.Name, entity.ID)
		}
	}
	return artifact, nil
}

// \u6821\u9A8C\u6BCF\u4E2A\u573A\u666F\u90FD\u5728\u81EA\u5DF1\u7684SVG\u5185\u7EC4\u88C5\u8BE5\u573A\u666F\u58F0\u660E\u7684\u5168\u90E8\u7EC4\u4EF6\uFF0C\u800C\u4E0D\u662F\u653E\u4E00\u5F20\u6574\u56FE\u3002
func (s *anatomyMakerState) checkSceneAssembly() error {
	if len(s.scenes) == 0 {
		return nil
	}
	doc, err := html.Parse(strings.NewReader(s.artifact))
	if err != nil {
		return err
	}
	assembled := make(map[string]map[string]bool, len(s.scenes))
	var walk func(n *html.Node, scene string, inSVG bool)
	walk = func(n *html.Node, scene string, inSVG bool) {
		if n.Type == html.ElementNode {
			inSVG = inSVG || strings.EqualFold(n.Data, "svg")
			for _, attr := range n.Attr {
				if attr.Key == "data-scene" && strings.TrimSpace(attr.Val) != "" {
					scene = strings.TrimSpace(attr.Val)
					if assembled[scene] == nil {
						assembled[scene] = make(map[string]bool)
					}
				}
				isHref := attr.Key == "href" || attr.Key == "xlink:href" || (attr.Namespace == "xlink" && attr.Key == "href")
				if scene != "" && inSVG && strings.EqualFold(n.Data, "image") && isHref && strings.HasPrefix(attr.Val, "anatomy-entity:") {
					assembled[scene][strings.TrimPrefix(attr.Val, "anatomy-entity:")] = true
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, scene, inSVG)
		}
	}
	walk(doc, "", false)
	for _, scene := range s.scenes {
		if assembled[scene.ID] == nil {
			return fmt.Errorf("\u4F5C\u54C1\u7F3A\u5C11\u573A\u666F\u201C%s\u201D\uFF0C\u8BF7\u4F7F\u7528\u72EC\u7ACB\u7684data-scene\u5BB9\u5668", scene.Name)
		}
		for _, entityID := range scene.Entities {
			if !assembled[scene.ID][entityID] {
				return fmt.Errorf("\u573A\u666F\u201C%s\u201D\u672A\u5728SVG\u5185\u7EC4\u88C5\u7EC4\u4EF6\u201C%s\u201D\uFF0C\u8BF7\u5728\u8BE5\u573A\u666F\u7684<svg>\u4E2D\u7528<image xlink:href=\"anatomy-entity:%s\">\u5B9A\u4F4D\u7EC4\u4EF6", scene.Name, entityID, entityID)
			}
		}
	}
	return nil
}

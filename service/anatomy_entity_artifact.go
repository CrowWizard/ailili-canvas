package service

import (
	"fmt"
	"io"
	"strings"

	"golang.org/x/net/html"
)

// Expand only actual image attributes, never script or arbitrary model text.
// The template remains small and is the only source returned to the text model.
func (s *anatomyMakerState) renderEntityImages() (string, error) {
	if (!s.restored && len(s.entities) == 0) || len(s.images) != len(s.entities) {
		return "", fmt.Errorf("全部实体必须先完成配图")
	}
	used := make(map[string]bool, len(s.entities))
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
				if token.Data != "img" || attr.Key != "src" || !exists || !strings.HasPrefix(dataURL, "data:image/") {
					return "", fmt.Errorf("实体图片引用无效：%s；须用img的src引用已生成ID", id)
				}
				attr.Val = dataURL
				used[id], changed = true, true
			}
			if changed {
				raw = token.String()
			}
		}
		if output.Len()+len(raw) > anatomyHTMLLimit-len(anatomyHTMLCSPMeta) {
			return "", fmt.Errorf("内嵌图片后的作品超过8MiB，请减少重复图片")
		}
		output.WriteString(raw)
	}
	if strings.Contains(output.String(), "anatomy-entity:") {
		return "", fmt.Errorf("作品包含未替换的实体图片占位符")
	}
	for _, entity := range s.entities {
		if !used[entity.ID] {
			return "", fmt.Errorf("作品缺少实体“%s”的图片，请使用<img src=\"anatomy-entity:%s\">", entity.Name, entity.ID)
		}
	}
	return output.String(), nil
}

package service

import (
	"bytes"
	"context"
	"encoding/xml"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/CrowWizard/canvas/model"
	"github.com/CrowWizard/canvas/repository"
	"github.com/google/uuid"
)

type AnatomyProjectInput struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Prompt  string `json:"prompt"`
	SVG     string `json:"svg"`
	HTML    string `json:"html"`
	Report  string `json:"report"`
	Example string `json:"example"`
}

func agentGenerationID(ctx context.Context) string {
	if value, ok := ctx.Value(generationIDContextKey{}).(string); ok {
		return value
	}
	return ""
}

type generationIDContextKey struct{}

func WithGenerationID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, generationIDContextKey{}, id)
}

func anatomyUser(ctx context.Context) (string, error) {
	u, ok := UserFromContext(ctx)
	if !ok || strings.TrimSpace(u.ID) == "" {
		return "", safeMessageError{message: "请先登录"}
	}
	return u.ID, nil
}
func ListAnatomyProjects(ctx context.Context) ([]model.AnatomyProject, error) {
	uid, err := anatomyUser(ctx)
	if err != nil {
		return nil, err
	}
	return repository.ListAnatomyProjects(uid)
}
func GetAnatomyProject(ctx context.Context, id string) (model.AnatomyProject, error) {
	uid, err := anatomyUser(ctx)
	if err != nil {
		return model.AnatomyProject{}, err
	}
	return repository.GetAnatomyProject(uid, id)
}
func SaveAnatomyProject(ctx context.Context, in AnatomyProjectInput) (model.AnatomyProject, error) {
	uid, err := anatomyUser(ctx)
	if err != nil {
		return model.AnatomyProject{}, err
	}
	in.Title = strings.TrimSpace(in.Title)
	in.Prompt = strings.TrimSpace(in.Prompt)
	if in.Title == "" || len([]rune(in.Title)) > 100 || len(in.Prompt) > 12000 || len(in.Report) > 16*1024 {
		return model.AnatomyProject{}, safeMessageError{message: "标题不能为空且最多100字，提示词最多12000字节"}
	}
	if in.Example != "" && in.Example != "dial-indicator" && in.Example != "desk-computer" {
		return model.AnatomyProject{}, safeMessageError{message: "未知示例"}
	}
	if in.Example != "" {
		in.HTML = ""
		in.SVG = ""
	} else if strings.TrimSpace(in.HTML) != "" {
		in.SVG = ""
		in.HTML, err = ProtectAnatomyHTML(in.HTML)
		if err != nil {
			return model.AnatomyProject{}, err
		}
	} else {
		in.SVG, err = ValidateAnatomySVG(in.SVG)
		if err != nil {
			return model.AnatomyProject{}, err
		}
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	project := model.AnatomyProject{UserID: uid, ID: strings.TrimSpace(in.ID), Title: in.Title, Prompt: in.Prompt, SVG: in.SVG, HTML: in.HTML, Report: in.Report, Example: in.Example, CreatedAt: now, UpdatedAt: now}
	if project.ID == "" {
		project.ID = uuid.NewString()
		return repository.CreateAnatomyProject(project)
	}
	existing, err := repository.GetAnatomyProject(uid, project.ID)
	if err != nil {
		return model.AnatomyProject{}, err
	}
	project.CreatedAt = existing.CreatedAt
	return repository.UpdateAnatomyProject(project)
}

var svgElements = wordSet("svg g defs linearGradient radialGradient stop rect circle ellipse line polyline polygon path text tspan title desc")
var svgAttrs = wordSet("viewBox width height x y x1 x2 y1 y2 cx cy r rx ry d points fill fill-rule stroke stroke-width stroke-linecap stroke-linejoin stroke-dasharray stroke-dashoffset stroke-opacity fill-opacity opacity transform font-size font-family font-weight text-anchor dominant-baseline stop-color stop-opacity offset id gradientUnits gradientTransform spreadMethod color role aria-label version preserveAspectRatio fx fy fr")
var svgID = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]*$`)
var svgGradientRef = regexp.MustCompile(`^url\(#([A-Za-z_][A-Za-z0-9_.-]*)\)$`)

func wordSet(words string) map[string]bool {
	result := map[string]bool{}
	for _, word := range strings.Fields(words) {
		result[word] = true
	}
	return result
}

// Re-encode a restricted SVG tree; the browser never receives unchecked source markup.
func ValidateAnatomySVG(input string) (string, error) {
	fail := func(reason string) (string, error) {
		return "", safeMessageError{message: "SVG格式或安全校验失败：" + reason}
	}
	if len(input) == 0 || len(input) > 512*1024 {
		return fail("内容为空或超过512KB")
	}
	ids := map[string]string{}
	var refs []string
	decoder := xml.NewDecoder(strings.NewReader(input))
	var output bytes.Buffer
	encoder := xml.NewEncoder(&output)
	depth, nodes, roots := 0, 0, 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fail("XML解析失败")
		}
		switch value := token.(type) {
		case xml.StartElement:
			nodes++
			if nodes > 5000 || depth >= 64 {
				return fail("超过5000节点或64层深度")
			}
			if !svgElements[value.Name.Local] || (value.Name.Space != "" && value.Name.Space != "http://www.w3.org/2000/svg") {
				return fail("不允许的元素或命名空间：" + value.Name.Local)
			}
			if depth == 0 {
				roots++
				if roots != 1 || value.Name.Local != "svg" {
					return fail("必须只有一个svg根元素")
				}
			} else if value.Name.Local == "svg" {
				return fail("不允许嵌套svg元素")
			}
			attrs := []xml.Attr{}
			seen := map[string]bool{}
			for _, a := range value.Attr {
				if a.Name.Local == "xmlns" && a.Name.Space == "" && a.Value == "http://www.w3.org/2000/svg" {
					continue
				}
				if a.Name.Space != "" || !svgAttrs[a.Name.Local] {
					return fail("元素 " + value.Name.Local + " 不允许属性：" + a.Name.Local)
				}
				if seen[a.Name.Local] {
					return fail("重复属性：" + a.Name.Local)
				}
				seen[a.Name.Local] = true
				if a.Name.Local == "id" {
					if !svgID.MatchString(a.Value) || ids[a.Value] != "" {
						return fail("id格式无效或重复")
					}
					ids[a.Value] = value.Name.Local
				}
				lower := strings.ToLower(a.Value)
				if strings.Contains(lower, "url") {
					ref := svgGradientRef.FindStringSubmatch(a.Value)
					if (a.Name.Local != "fill" && a.Name.Local != "stroke") || ref == nil {
						return fail("属性 " + a.Name.Local + " 仅允许fill/stroke使用内部渐变url(#id)，禁止外链")
					}
					refs = append(refs, ref[1])
				} else if strings.ContainsAny(lower, "\\<>&:") {
					return fail("属性 " + a.Name.Local + " 含不允许的值")
				}
				attrs = append(attrs, a)
			}
			if depth == 0 {
				attrs = append(attrs, xml.Attr{Name: xml.Name{Local: "xmlns"}, Value: "http://www.w3.org/2000/svg"})
			}
			value.Name.Space = ""
			value.Attr = attrs
			token = value
			depth++
		case xml.EndElement:
			depth--
			value.Name.Space = ""
			token = value
		case xml.CharData:
			if depth == 0 && strings.TrimSpace(string(value)) != "" {
				return fail("根元素外不允许文本")
			}
		case xml.Comment:
			continue // Discard harmless comments rather than rendering model-supplied markup.
		default:
			return fail("不允许XML指令或处理指令")
		}
		if err := encoder.EncodeToken(token); err != nil {
			return fail("XML编码失败")
		}
	}
	if roots != 1 || depth != 0 {
		return fail("svg根元素缺失或未闭合")
	}
	for _, id := range refs {
		if ids[id] != "linearGradient" && ids[id] != "radialGradient" {
			return fail("内部引用必须指向已定义的渐变：" + id)
		}
	}
	if err := encoder.Flush(); err != nil {
		return "", err
	}
	return output.String(), nil
}

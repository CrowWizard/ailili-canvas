package service

import "math"

func canvasLayoutNumber(value any) float64 {
	switch v := value.(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	}
	return 0
}
func nodeCoordinate(node map[string]any, axis string) float64 {
	position, _ := node["position"].(map[string]any)
	return canvasLayoutNumber(position[axis])
}
func nodeDimension(node map[string]any, dimension string, fallback int) int {
	value := int(canvasLayoutNumber(node[dimension]))
	if value <= 0 {
		return fallback
	}
	return value
}

func nextAgentPosition(nodes []map[string]any, sourceIDs []string, width, height int) map[string]any {
	wanted := map[string]bool{}
	for _, id := range sourceIDs {
		wanted[id] = true
	}
	candidates := []map[string]any{}
	for _, node := range nodes {
		metadata := nodeMetadata(node)
		if len(wanted) > 0 {
			if wanted[itemString(node, "id")] {
				candidates = append(candidates, node)
			}
		} else if node["type"] != "group" && node["type"] != "config" && node["type"] != "director" && metadata["groupId"] == nil && !boolValue(metadata["excludeUpstreamText"]) {
			candidates = append(candidates, node)
		}
	}
	startX, startY := 0.0, 0.0
	right := math.Inf(-1)
	for _, node := range candidates {
		edge := nodeCoordinate(node, "x") + float64(nodeDimension(node, "width", 320))
		if edge > right {
			right = edge
			startX, startY = edge+96, nodeCoordinate(node, "y")
		}
	}
	maxSlots := (len(nodes) + 1) * 6
	if maxSlots < 30 {
		maxSlots = 30
	}
	for slot := range maxSlots {
		x := startX + float64(slot%3)*(float64(width)+72)
		y := startY + float64(slot/3)*(float64(height)+72)
		collision := false
		for _, node := range nodes {
			nx, ny := nodeCoordinate(node, "x"), nodeCoordinate(node, "y")
			nw, nh := float64(nodeDimension(node, "width", 320)), float64(nodeDimension(node, "height", 220))
			if x < nx+nw+72 && x+float64(width)+72 > nx && y < ny+nh+72 && y+float64(height)+72 > ny {
				collision = true
				break
			}
		}
		if !collision {
			return map[string]any{"x": x, "y": y}
		}
	}
	bottom := startY
	for _, node := range nodes {
		bottom = math.Max(bottom, nodeCoordinate(node, "y")+float64(nodeDimension(node, "height", 220))+72)
	}
	return map[string]any{"x": startX, "y": bottom}
}

func arrangeAgentNodes(nodes, targets []map[string]any) []string {
	if len(targets) == 0 {
		return []string{}
	}
	startX, startY := math.Inf(1), math.Inf(1)
	for _, target := range targets {
		startX, startY = math.Min(startX, nodeCoordinate(target, "x")), math.Min(startY, nodeCoordinate(target, "y"))
	}
	x, y, rowHeight := startX, startY, 0.0
	positions := map[string]map[string]any{}
	arranged := []string{}
	for index := range targets {
		target := targets[index]
		if index > 0 && index%4 == 0 {
			x, y, rowHeight = startX, y+rowHeight+72, 0
		}
		id := itemString(target, "id")
		positions[id] = map[string]any{"x": x, "y": y}
		arranged = append(arranged, id)
		x += float64(nodeDimension(target, "width", 320)) + 72
		rowHeight = math.Max(rowHeight, float64(nodeDimension(target, "height", 220)))
	}
	for _, target := range targets {
		if target["type"] != "group" {
			continue
		}
		id := itemString(target, "id")
		position := positions[id]
		dx, dy := canvasLayoutNumber(position["x"])-nodeCoordinate(target, "x"), canvasLayoutNumber(position["y"])-nodeCoordinate(target, "y")
		for _, child := range nodes {
			cid := itemString(child, "id")
			if nodeMetadata(child)["groupId"] == id && positions[cid] == nil {
				positions[cid] = map[string]any{"x": nodeCoordinate(child, "x") + dx, "y": nodeCoordinate(child, "y") + dy}
			}
		}
	}
	for _, node := range nodes {
		if position := positions[itemString(node, "id")]; position != nil {
			node["position"] = position
		}
	}
	return arranged
}

func createAgentGroup(nodes, selected []map[string]any, title string) map[string]any {
	left, top, right, bottom := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, node := range selected {
		x, y := nodeCoordinate(node, "x"), nodeCoordinate(node, "y")
		left, top = math.Min(left, x), math.Min(top, y)
		right, bottom = math.Max(right, x+float64(nodeDimension(node, "width", 320))), math.Max(bottom, y+float64(nodeDimension(node, "height", 220)))
	}
	if title == "" {
		title = "分组"
	}
	id := newID("group")
	for _, node := range selected {
		nodeMetadata(node)["groupId"] = id
	}
	return map[string]any{"id": id, "type": "group", "title": title, "position": map[string]any{"x": left - 48, "y": top - 48}, "width": right - left + 96, "height": bottom - top + 96, "metadata": map[string]any{}}
}

func agentPhaseIndex(phase string) int {
	phases := []string{"intake", "concept", "script", "breakdown", "references", "storyboard", "video", "audio", "review", "complete"}
	for index := range phases {
		if phases[index] == phase {
			return index
		}
	}
	return -1
}

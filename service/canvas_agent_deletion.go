package service

func canvasDeletionIDs(nodes []map[string]any, root string) map[string]bool {
	deleted := map[string]bool{root: true}
	changed := true
	for changed {
		changed = false
		for _, node := range nodes {
			id := itemString(node, "id")
			metadata := nodeMetadata(node)
			if deleted[id] {
				for _, key := range []string{"batchChildIds", "sequenceShotIds"} {
					switch values := metadata[key].(type) {
					case []any:
						for _, value := range values {
							if child, ok := value.(string); ok && !deleted[child] {
								deleted[child] = true
								changed = true
							}
						}
					case []string:
						for _, child := range values {
							if !deleted[child] {
								deleted[child] = true
								changed = true
							}
						}
					}
				}
				if child, ok := metadata["sequenceOutputId"].(string); ok && !deleted[child] {
					deleted[child] = true
					changed = true
				}
			}
			for _, key := range []string{"sequenceGroupId", "groupId"} {
				if group, ok := metadata[key].(string); ok && deleted[group] && !deleted[id] {
					deleted[id] = true
					changed = true
				}
			}
		}
	}
	return deleted
}
func updateAfterCanvasDeletion(nodes []map[string]any, deleted map[string]bool) []map[string]any {
	remaining := []map[string]any{}
	for _, node := range nodes {
		if deleted[itemString(node, "id")] {
			continue
		}
		metadata := nodeMetadata(node)
		if group, ok := metadata["groupId"].(string); ok && deleted[group] {
			delete(metadata, "groupId")
		}
		switch values := metadata["batchChildIds"].(type) {
		case []any:
			kept := []any{}
			for _, value := range values {
				if child, ok := value.(string); !ok || !deleted[child] {
					kept = append(kept, value)
				}
			}
			metadata["batchChildIds"] = kept
		case []string:
			kept := []string{}
			for _, child := range values {
				if !deleted[child] {
					kept = append(kept, child)
				}
			}
			metadata["batchChildIds"] = kept
		}
		remaining = append(remaining, node)
	}
	return remaining
}

package service

func isCanvasWriteAction(name string) bool {
	switch name {
	case "create_primary_script_node", "create_text_node", "update_text_node", "update_node", "delete_node", "create_connection", "delete_connection", "create_group", "arrange_nodes", "generate_image", "edit_image", "generate_video", "generate_audio":
		return true
	}
	return false
}

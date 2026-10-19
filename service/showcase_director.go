package service

import (
	"net/url"
)

// The embedded director exports version-1 scenes. Only scene geometry, camera
// settings, typed animation values and owned raster assets are portable.
func sanitizeShowcaseDirector(value any, resolve showcaseMediaResolver) (map[string]any, error) {
	source, ok := value.(map[string]any)
	if !ok || source["version"] != float64(1) { return nil, showcaseInputError("导演台场景版本不受支持，请将场景导出为图片或视频后发布") }
	scene, ok := source["scene"].(map[string]any)
	if !ok { return nil, showcaseInputError("导演台场景设置无效") }
	safeScene := map[string]any{}
	copyShowcaseScalars(safeScene, scene, nil, []string{"scale", "panoramaYaw", "panoramaRadius", "groundOpacity", "groundHeight"}, []string{"showLabels", "showGrid", "snapToGrid", "showGround"})
	safeScene["backgroundColor"] = showcaseDirectorColor(showcaseString(scene["backgroundColor"]), "#000000")
	for _, key := range []string{"position", "rotation"} { if scene[key] != nil { vector, err := showcaseDirectorVector(scene[key]); if err != nil { return nil, err }; safeScene[key] = vector } }
	assets, ok := source["assets"].([]any)
	if !ok { return nil, showcaseInputError("导演台资源列表无效") }
	safeAssets := make([]any, 0, len(assets))
	assetIDs := map[string]bool{}
	for _, item := range assets {
		asset, ok := item.(map[string]any)
		if !ok { return nil, showcaseInputError("导演台资源格式无效") }
		if asset["sourceType"] != "image" || asset["kind"] != "panorama" { return nil, showcaseInputError("导演台包含本地或外部 3D 模型资源，无法独立复制；请将场景导出为图片或视频后发布") }
		id := showcaseString(asset["id"])
		if id == "" || assetIDs[id] { return nil, showcaseInputError("导演台资源 ID 无效或重复") }
		assetIDs[id] = true
		object, err := showcaseResolvePair(showcaseString(asset["storageKey"]), showcaseString(asset["url"]), "image", resolve)
		if err != nil { return nil, err }
		clean := map[string]any{"id":id,"sourceType":"image","kind":"panorama","storageKey":"server:"+object.ID,"url":"/api/files/"+url.PathEscape(object.ID)+"/content"}
		copyShowcaseScalars(clean, asset, []string{"fileName", "name", "projectionMode"}, nil, nil)
		safeAssets = append(safeAssets, clean)
	}
	objects, ok := source["objects"].([]any)
	if !ok { return nil, showcaseInputError("导演台对象列表无效") }
	safeObjects := make([]any, 0, len(objects))
	objectIDs, crowdIDs := map[string]bool{}, map[string]bool{}
	for _, item := range objects {
		object, ok := item.(map[string]any)
		if !ok { return nil, showcaseInputError("导演台对象格式无效") }
		id, kind := showcaseString(object["id"]), showcaseString(object["kind"])
		if id == "" || objectIDs[id] { return nil, showcaseInputError("导演台对象 ID 无效或重复") }
		switch kind { case "character", "camera", "prop", "primitive", "geometry", "light": default: return nil, showcaseInputError("导演台包含不受支持的场景对象，请导出为图片或视频后发布") }
		objectIDs[id] = true
		clean := map[string]any{"id":id,"kind":kind}
		copyShowcaseScalars(clean, object, []string{"name", "bodyType", "geometryType", "linkedCameraId", "assetRefId", "crowdId", "crowdLabel"}, []string{"opacity"}, []string{"visible", "locked"})
		if color := showcaseString(object["color"]); color != "" { clean["color"] = showcaseDirectorColor(color, "#4F8EF7") }
		if crowd := showcaseString(clean["crowdId"]); crowd != "" { crowdIDs[crowd] = true }
		if asset := showcaseString(clean["assetRefId"]); asset != "" && !assetIDs[asset] { return nil, showcaseInputError("导演台对象引用了无法复制的模型资源，请导出为图片或视频后发布") }
		transform, err := showcaseDirectorTransform(object["transform"])
		if err != nil { return nil, err }; clean["transform"] = transform
		if rig, ok := object["characterRig"].(map[string]any); ok {
			cleanRig := map[string]any{}
			copyShowcaseScalars(cleanRig, rig, []string{"rigType", "posePresetId"}, nil, nil)
			if controls, ok := rig["controls"].(map[string]any); ok { cleanRig["controls"] = showcaseDirectorControls(controls) }
			clean["characterRig"] = cleanRig
		}
		safeObjects = append(safeObjects, clean)
	}
	cameras, ok := source["cameras"].([]any)
	if !ok { return nil, showcaseInputError("导演台机位列表无效") }
	safeCameras := make([]any, 0, len(cameras))
	cameraIDs := map[string]bool{}
	for _, item := range cameras {
		camera, ok := item.(map[string]any)
		if !ok { return nil, showcaseInputError("导演台机位格式无效") }
		id := showcaseString(camera["id"])
		if id == "" || cameraIDs[id] { return nil, showcaseInputError("导演台机位 ID 无效或重复") }
		cameraIDs[id] = true
		clean := map[string]any{"id":id}
		copyShowcaseScalars(clean, camera, []string{"name", "targetMode", "targetObjectId"}, []string{"fov"}, nil)
		if target := showcaseString(clean["targetObjectId"]); target != "" && !objectIDs[target] { return nil, showcaseInputError("导演台机位引用了失效对象") }
		transform, err := showcaseDirectorTransform(camera["transform"])
		if err != nil { return nil, err }; clean["transform"] = transform
		if camera["target"] != nil { target, err := showcaseDirectorVector(camera["target"]); if err != nil { return nil, err }; clean["target"] = target }
		safeCameras = append(safeCameras, clean)
	}
	for _, item := range safeObjects { object := item.(map[string]any); if id := showcaseString(object["linkedCameraId"]); id != "" && !cameraIDs[id] { return nil, showcaseInputError("导演台对象引用了失效机位") } }
	activeCamera := showcaseString(source["activeCameraId"])
	if activeCamera != "" && !cameraIDs[activeCamera] { return nil, showcaseInputError("导演台当前机位已失效") }
	var panorama any
	if id := showcaseString(source["panoramaAssetId"]); id != "" {
		if !assetIDs[id] { return nil, showcaseInputError("导演台全景资源尚未存为独立服务器媒体，请重新连接服务器全景图后发布") }
		panorama = id
	}
	timeline := map[string]any{"durationSeconds":10,"tracks":[]any{}}
	if sourceTimeline, ok := source["timeline"].(map[string]any); ok {
		copyShowcaseScalars(timeline, sourceTimeline, nil, []string{"durationSeconds"}, nil)
		tracks, ok := sourceTimeline["tracks"].([]any)
		if !ok { return nil, showcaseInputError("导演台时间轴格式无效") }
		cleanTracks := make([]any, 0, len(tracks))
		for _, item := range tracks {
			track, ok := item.(map[string]any)
			if !ok { return nil, showcaseInputError("导演台动画轨道格式无效") }
			targetType, targetID, property := showcaseString(track["targetType"]), showcaseString(track["targetId"]), showcaseString(track["property"])
			if !((targetType == "object" && objectIDs[targetID]) || (targetType == "camera" && cameraIDs[targetID]) || (targetType == "crowd" && crowdIDs[targetID])) { return nil, showcaseInputError("导演台动画轨道引用了失效对象") }
			if property != "position" && property != "rotation" && property != "scale" && property != "pose" && property != "fov" { return nil, showcaseInputError("导演台包含不受支持的动画属性") }
			frames, ok := track["keyframes"].([]any)
			if !ok { return nil, showcaseInputError("导演台关键帧格式无效") }
			cleanFrames := make([]any, 0, len(frames))
			for _, item := range frames {
				frame, ok := item.(map[string]any)
				if !ok || !showcaseNumber(frame["time"]) { return nil, showcaseInputError("导演台关键帧时间无效") }
				cleanFrame := map[string]any{"time":frame["time"]}
				if property == "fov" { if !showcaseNumber(frame["value"]) { return nil, showcaseInputError("导演台视角关键帧无效") }; cleanFrame["value"] = frame["value"] } else if property == "pose" {
					controls, ok := frame["value"].(map[string]any); if !ok { return nil, showcaseInputError("导演台姿态关键帧无效") }; cleanFrame["value"] = showcaseDirectorControls(controls)
				} else { vector, err := showcaseDirectorVector(frame["value"]); if err != nil { return nil, err }; cleanFrame["value"] = vector }
				if easing, ok := frame["easing"].(map[string]any); ok {
					cleanEasing := map[string]any{}
					for _, key := range []string{"incoming","outgoing"} { if pair, ok := easing[key].([]any); ok && len(pair) == 2 && showcaseNumber(pair[0]) && showcaseNumber(pair[1]) { cleanEasing[key] = []any{pair[0],pair[1]} } }
					cleanFrame["easing"] = cleanEasing
				}
				cleanFrames = append(cleanFrames, cleanFrame)
			}
			cleanTracks = append(cleanTracks, map[string]any{"targetType":targetType,"targetId":targetID,"property":property,"keyframes":cleanFrames})
		}
		timeline["tracks"] = cleanTracks
	}
	return map[string]any{"version":1,"scene":safeScene,"assets":safeAssets,"objects":safeObjects,"cameras":safeCameras,"activeCameraId":activeCamera,"panoramaAssetId":panorama,"timeline":timeline}, nil
}

func showcaseDirectorVector(value any) ([]any, error) {
	vector, ok := value.([]any)
	if !ok || len(vector) != 3 || !showcaseNumber(vector[0]) || !showcaseNumber(vector[1]) || !showcaseNumber(vector[2]) { return nil, showcaseInputError("导演台坐标或旋转数据无效") }
	return []any{vector[0],vector[1],vector[2]}, nil
}

func showcaseDirectorTransform(value any) (map[string]any, error) {
	transform, ok := value.(map[string]any)
	if !ok { return nil, showcaseInputError("导演台对象变换无效") }
	clean := map[string]any{}
	for _, key := range []string{"position", "rotation", "scale"} { if transform[key] != nil { vector, err := showcaseDirectorVector(transform[key]); if err != nil { return nil, err }; clean[key] = vector } }
	return clean, nil
}

func showcaseDirectorControls(source map[string]any) map[string]any {
	clean := map[string]any{}
	copyShowcaseScalars(clean, source, nil, []string{"body.pitch", "body.yaw", "body.roll", "body.offsetY", "torso.pitch", "torso.yaw", "torso.roll", "head.pitch", "head.yaw", "head.roll", "leftShoulder.pitch", "leftShoulder.spread", "leftShoulder.twist", "rightShoulder.pitch", "rightShoulder.spread", "rightShoulder.twist", "leftElbow.bend", "rightElbow.bend", "leftHip.pitch", "leftHip.spread", "leftHip.twist", "rightHip.pitch", "rightHip.spread", "rightHip.twist", "leftKnee.bend", "rightKnee.bend", "leftHand.twist", "leftHand.roll", "leftHand.pitch", "rightHand.twist", "rightHand.roll", "rightHand.pitch", "leftFoot.twist", "leftFoot.roll", "leftFoot.pitch", "rightFoot.twist", "rightFoot.roll", "rightFoot.pitch"}, nil)
	return clean
}

func showcaseDirectorColor(value, fallback string) string {
	if len(value) != 4 && len(value) != 7 && len(value) != 9 { return fallback }
	if value[0] != '#' { return fallback }
	for _, digit := range value[1:] { if !(digit >= '0' && digit <= '9' || digit >= 'a' && digit <= 'f' || digit >= 'A' && digit <= 'F') { return fallback } }
	return value
}

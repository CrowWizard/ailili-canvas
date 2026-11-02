package service

import (
	"reflect"
	"sort"
	"testing"

	"github.com/CrowWizard/canvas/model"
)

func TestCanvasImageTaskStorageIDsRetainEveryOutput(t *testing.T) {
	task := model.CanvasImageTask{
		StorageKey: "server:a", ImageURL: "/api/files/a/content",
		ImageURLs: []string{"/api/files/a/content", "/api/files/b/content", "/api/files/c/content", "/api/files/d/content"},
	}
	ids := canvasImageTaskStorageIDs(task)
	sort.Strings(ids)
	if !reflect.DeepEqual(ids, []string{"a", "b", "c", "d"}) {
		t.Fatalf("storage refs = %v", ids)
	}
	response := CanvasImageTaskResponse(task)
	if !reflect.DeepEqual(response["image_urls"], task.ImageURLs) {
		t.Fatalf("response lost outputs: %v", response)
	}
}

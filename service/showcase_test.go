package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CrowWizard/canvas/config"
	"github.com/CrowWizard/canvas/model"
)

func showcaseTestResolver(value, kind string) (model.StorageObject, error) {
	id, err := showcaseMediaID(value)
	if err != nil { return model.StorageObject{}, err }
	if strings.HasPrefix(id, "foreign") { return model.StorageObject{}, ErrMediaForbidden }
	mimeType := "image/png"
	if strings.HasPrefix(id, "video") { mimeType = "video/mp4" }
	if strings.HasPrefix(id, "audio") { mimeType = "audio/mpeg" }
	if !showcaseMIMEKind(mimeType, kind) { return model.StorageObject{}, errors.New("wrong type") }
	return model.StorageObject{ID:id,MimeType:mimeType,Bytes:100,Width:320,Height:180}, nil
}

func showcaseTestNode(id, kind string, metadata map[string]any) map[string]any {
	return map[string]any{"id":id,"type":kind,"title":id,"position":map[string]any{"x":0,"y":1},"width":320,"height":180,"metadata":metadata}
}

func TestShowcaseSnapshotAllowlistAndIndependentMediaRemap(t *testing.T) {
	nodes := []any{
		showcaseTestNode("image", "image", map[string]any{"storageKey":"server:image-source","content":"/api/files/image-source/content?ticket=source-ticket","thumbnailUrl":"/api/files/thumbnail/content","references":[]string{"/api/files/reference/content"},"imageTaskId":"private-task","apiKey":"private-key","channelId":"private-channel"}),
		showcaseTestNode("panorama", "panorama", map[string]any{"storageKey":"server:panorama-source","panoramaProjection":"equirectangular"}),
		showcaseTestNode("text", "text", map[string]any{"content":"meaningful source text","fontSize":20}),
		showcaseTestNode("config", "config", map[string]any{"prompt":"safe prompt","model":"test-model","channelId":"private-channel","endpoint":"https://private.invalid"}),
		showcaseTestNode("video", "video", map[string]any{"storageKey":"server:video-source","videoTaskId":"private-task"}),
		showcaseTestNode("compose", "videoCompose", map[string]any{"composeSourceIds":[]string{"video"},"composeOutputStorageKey":"server:video-output","composeOutputNodeId":"video"}),
		showcaseTestNode("audio", "audio", map[string]any{"storageKey":"server:audio-source","audioTaskId":"private-task"}),
		showcaseTestNode("director", "director", map[string]any{"prompt":"camera notes"}),
		showcaseTestNode("group", "group", map[string]any{"groupKind":"video-sequence","sequenceShotIds":[]string{"video"},"sequenceOutputId":"video"}),
	}
	raw, _ := json.Marshal(map[string]any{"id":"source-project","flowId":"source-flow","flowRevision":40,"nodes":nodes,"connections":[]any{map[string]any{"id":"edge","fromNodeId":"config","toNodeId":"image","runtime":"secret"}},"agentConfig":map[string]any{"apiKey":"private-key"},"chatSessions":[]any{"private-chat"},"config":map[string]any{"endpoint":"https://private.invalid"}})
	snapshot, err := sanitizeShowcaseProject(raw, "publication", "Published title", "fresh-time", showcaseTestResolver)
	if err != nil { t.Fatal(err) }
	if len(snapshot["nodes"].([]any)) != 9 { t.Fatal("node types were dropped") }
	remap := map[string]string{}
	for _, id := range []string{"image-source","thumbnail","reference","panorama-source","video-source","video-output","audio-source"} { remap[id] = "copy-"+id }
	remapShowcaseMedia(snapshot, remap, false, "")
	private, _ := json.Marshal(snapshot)
	refs := collectServerStorageObjectIDs(private)
	for _, id := range []string{"copy-image-source","copy-thumbnail","copy-reference","copy-panorama-source","copy-video-source","copy-video-output","copy-audio-source"} {
		found := false; for _, ref := range refs { if ref == id { found = true } }; if !found { t.Fatalf("copy reference lost: %s", id) }
	}
	remapShowcaseMedia(snapshot, nil, true, "publication")
	public, _ := json.Marshal(snapshot)
	for _, secret := range []string{"source-project","source-flow","flowRevision","private-key","private-channel","private-chat","private-task","private.invalid","source-ticket","storageKey","composeOutputStorageKey","api/files/"} {
		if bytes.Contains(public, []byte(secret)) { t.Fatalf("private data leaked: %s in %s", secret, public) }
	}
	if !bytes.Contains(public, []byte("/api/showcase/publication/files/copy-image-source/content")) || !bytes.Contains(public, []byte("safe prompt")) { t.Fatalf("safe data missing: %s", public) }
}

func TestShowcaseRejectsForeignEphemeralUnsafeAndDanglingContent(t *testing.T) {
	for name, node := range map[string]map[string]any{
		"foreign-media":showcaseTestNode("n","image",map[string]any{"storageKey":"server:foreign-object"}),
		"ephemeral-image":showcaseTestNode("n","image",map[string]any{"content":"blob:https://canvas.invalid/local"}),
		"external-credentials":showcaseTestNode("n","video",map[string]any{"content":"https://user:secret@private.invalid/video.mp4"}),
		"mismatched-reference":showcaseTestNode("n","image",map[string]any{"storageKey":"server:own","content":"/api/files/foreign-object/content"}),
		"foreign-thumbnail":showcaseTestNode("n","image",map[string]any{"storageKey":"server:own","thumbnailUrl":"/api/files/foreign-object/content"}),
		"foreign-generation-reference":showcaseTestNode("n","config",map[string]any{"references":[]string{"/api/files/foreign-object/content"}}),
		"dangling-compose":showcaseTestNode("n","videoCompose",map[string]any{"composeSourceIds":[]string{"missing"}}),
		"unsupported-node":showcaseTestNode("n","html",map[string]any{"content":"<script>alert(1)</script>"}),
	} {
		t.Run(name, func(t *testing.T) { raw, _ := json.Marshal(map[string]any{"nodes":[]any{node},"connections":[]any{}}); _, err := sanitizeShowcaseProject(raw,"work","title","now",showcaseTestResolver); if err == nil { t.Fatal("unsupported/foreign content accepted") }; if safe, ok := err.(interface{SafeMessage() string}); !ok || safe.SafeMessage() == "" { t.Fatalf("error is not actionable: %v",err) } })
	}
	for _, mimeType := range []string{"image/svg+xml","text/html","application/xhtml+xml","application/pdf","application/javascript"} { if showcaseMIMEKind(mimeType, "") { t.Fatalf("unsafe MIME accepted: %s",mimeType) } }
}

func TestShowcaseDirectorDropsRuntimeAndRejectsUncopyableAssets(t *testing.T) {
	var source map[string]any
	_ = json.Unmarshal([]byte(`{"version":1,"scene":{"backgroundColor":"url(https://private.invalid)","showGrid":true,"apiKey":"secret"},"assets":[],"objects":[{"id":"person","kind":"character","transform":{"position":[0,0,0],"rotation":[0,0,0],"scale":[1,1,1]},"characterRig":{"rigType":"ue4-mannequin","posePresetId":"stand","controls":{"head.yaw":12,"apiKey":"secret","secretNumericKey":123}}}],"cameras":[],"activeCameraId":null,"panoramaAssetId":null,"timeline":{"durationSeconds":10,"tracks":[]},"token":"secret","captures":["data:image/png;base64,secret"]}`), &source)
	clean, err := sanitizeShowcaseDirector(source, showcaseTestResolver)
	if err != nil { t.Fatal(err) }
	raw, _ := json.Marshal(clean)
	for _, secret := range []string{"apiKey","secret","captures","private.invalid","token"} { if bytes.Contains(raw,[]byte(secret)) { t.Fatalf("director private state leaked: %s",raw) } }
	if !bytes.Contains(raw,[]byte("head.yaw")) { t.Fatal("meaningful rig setting lost") }
	source["assets"] = []any{map[string]any{"id":"local-model","kind":"prop","sourceType":"model","url":"blob:local"}}
	if _, err := sanitizeShowcaseDirector(source, showcaseTestResolver); err == nil { t.Fatal("uncopyable model silently dropped") }
}

func TestShowcaseCopiedBytesRejectForgedMime(t *testing.T) {
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes,image.NewRGBA(image.Rect(0,0,2,2))); err != nil { t.Fatal(err) }
	for name, data := range map[string][]byte{"png":pngBytes.Bytes(),"svg":[]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),"html":[]byte(`<!doctype html><html><script>alert(1)</script></html>`),"audio-as-video":[]byte("RIFF\x24\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x44\xac\x00\x00\x88\x58\x01\x00\x02\x00\x10\x00data\x00\x00\x00\x00")} {
		t.Run(name,func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) { if r.Header.Get("Range") != "bytes=0-4095" { t.Error("signature inspection must be bounded") }; w.Header().Set("Content-Type","image/png"); _, _ = w.Write(data) }))
			defer server.Close()
			client := showcaseS3Client(model.StorageProvider{Endpoint:server.URL,Region:"us-east-1",AccessKeyID:"access",SecretAccessKey:"secret",UsePathStyle:true})
			declaredType := "image/png"
			if name == "audio-as-video" { declaredType = "video/mp4" }
			err := validateShowcaseCopyBytes(context.Background(),client,model.StorageObject{Bucket:"private",ObjectKey:"copy",MimeType:declaredType})
			if (err == nil) != (name == "png") { t.Fatalf("MIME spoofing result for %s: %v",name,err) }
		})
	}
}

func TestShowcaseNoMediaNeedsNoStorageAndAuthIsRequiredForWrites(t *testing.T) {
	previous := config.Cfg
	config.Cfg = config.Config{}
	t.Cleanup(func(){ config.Cfg = previous })
	copies, refs, err := copyShowcaseObjects(context.Background(),"user",nil,"unused","now")
	if err != nil || len(copies) != 0 || len(refs) != 0 { t.Fatalf("text-only project unexpectedly requires S3: %v",err) }
	if _,err := PublishShowcase(context.Background(),PublishShowcaseInput{}); !errors.Is(err,ErrMediaAuthentication) { t.Fatalf("unauthenticated publish: %v",err) }
	if _,err := CloneShowcase(context.Background(),"work"); !errors.Is(err,ErrMediaAuthentication) { t.Fatalf("unauthenticated clone: %v",err) }
	if err := DeleteShowcase(context.Background(),"work"); !errors.Is(err,ErrMediaAuthentication) { t.Fatalf("unauthenticated unpublish: %v",err) }
}

func TestShowcaseDerivedThumbnailsAreNotCoreMedia(t *testing.T) {
	for _, cache := range []string{"data:image/png;base64,derived-cache", "blob:https://canvas.invalid/cache", "https://external.invalid/cache.jpg"} {
		raw, _ := json.Marshal(map[string]any{"nodes":[]any{showcaseTestNode("video","video",map[string]any{"storageKey":"server:video-source","thumbnailUrl":cache})},"connections":[]any{}})
		project, err := sanitizeShowcaseProject(raw,"work","title","now",showcaseTestResolver)
		if err != nil { t.Fatalf("derived cache blocked server-backed video: %v",err) }
		metadata := project["nodes"].([]any)[0].(map[string]any)["metadata"].(map[string]any)
		if metadata["thumbnailUrl"] != nil { t.Fatal("transient thumbnail cache was published") }
		if metadata["storageKey"] != "server:video-source" { t.Fatal("authoritative video reference lost") }
	}
}

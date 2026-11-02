package middleware

import (
	"net/http"
	"testing"
)

func TestShowcasePublicReadBoundary(t *testing.T) {
	for _, test := range []struct{ method, path string }{
		{http.MethodGet, "/api/contact"},
		{http.MethodGet, "/api/showcase"},
		{http.MethodGet, "/api/showcase/work"},
		{http.MethodGet, "/api/showcase/work/files/object/content"},
		{http.MethodHead, "/api/showcase/work/files/object/content"},
		{http.MethodGet, "/api/showcase/work/files/object/thumbnail"},
		{http.MethodHead, "/api/showcase/work/files/object/thumbnail"},
	} {
		if !publicAuthRoute(test.method, test.path) {
			t.Errorf("public read rejected: %s %s", test.method, test.path)
		}
	}
	for _, path := range []string{"/api/showcase", "/api/showcase/work", "/api/showcase/work/clone", "/api/showcase/work/files/object/content", "/api/showcase/work/files/object/thumbnail"} {
		for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
			if publicAuthRoute(method, path) {
				t.Errorf("write became anonymous: %s %s", method, path)
			}
		}
	}
	for _, test := range []struct{ method, path string }{
		{http.MethodHead, "/api/showcase"},
		{http.MethodHead, "/api/showcase/work"},
		{http.MethodGet, "/api/showcase/"},
		{http.MethodGet, "/api/showcase//files/object/content"},
		{http.MethodGet, "/api/showcase/work/clone"},
		{http.MethodGet, "/api/showcase/work/files//content"},
		{http.MethodGet, "/api/showcase/work/files/object/content/extra"},
		{http.MethodGet, "/api/showcase/work/files/object/access"},
		{http.MethodGet, "/api/showcases/work"},
		{http.MethodGet, "/api/files/object/content"},
		{http.MethodHead, "/api/files/object/content"},
		{http.MethodGet, "/api/showcase-private/work/files/object/content"},
		{http.MethodGet, "/api/showcase/work/files/object/thumbnail/extra"},
		{http.MethodGet, "/api/showcase/work/files/object/thumbnail/status"},
	} {
		if publicAuthRoute(test.method, test.path) {
			t.Errorf("unrelated/private path became public: %s %s", test.method, test.path)
		}
	}
}

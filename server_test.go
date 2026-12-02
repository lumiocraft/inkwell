package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func do(t *testing.T, h http.Handler, method, target, body string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Host = "127.0.0.1:8484"
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestAPIRoundTrip(t *testing.T) {
	h := NewServer(newStore(t))
	w := do(t, h, "PUT", "/api/note?name=hello", `{"body":"# Hi\n[[other]]","base":""}`, nil)
	if w.Code != 200 {
		t.Fatalf("put: %d %s", w.Code, w.Body)
	}
	var put map[string]string
	json.Unmarshal(w.Body.Bytes(), &put)
	w = do(t, h, "GET", "/api/note?name=hello", "", nil)
	var got map[string]string
	json.Unmarshal(w.Body.Bytes(), &got)
	if got["body"] != "# Hi\n[[other]]" || got["hash"] != put["hash"] {
		t.Fatalf("get: %v", got)
	}
	if w = do(t, h, "PUT", "/api/note?name=hello", `{"body":"x","base":"wrong"}`, nil); w.Code != 409 {
		t.Fatalf("stale put: %d", w.Code)
	}
	if w = do(t, h, "GET", "/api/search?q=hi", "", nil); !strings.Contains(w.Body.String(), `"hello"`) {
		t.Fatalf("search: %s", w.Body)
	}
	if w = do(t, h, "GET", "/api/note?name=../etc/passwd", "", nil); w.Code != 400 {
		t.Fatalf("traversal: %d", w.Code)
	}
	if w = do(t, h, "GET", "/api/note?name=missing", "", nil); w.Code != 404 {
		t.Fatalf("missing: %d", w.Code)
	}
	if w = do(t, h, "DELETE", "/api/note?name=hello", "", nil); w.Code != 200 {
		t.Fatalf("delete: %d", w.Code)
	}
}

func TestRefusesForeignHostAndOrigin(t *testing.T) {
	h := NewServer(newStore(t))
	r := httptest.NewRequest("GET", "/api/notes", nil)
	r.Host = "evil.example.com"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("foreign host: %d", w.Code)
	}
	w = do(t, h, "PUT", "/api/note?name=x", `{"body":"x","base":""}`, map[string]string{"Origin": "https://evil.example.com"})
	if w.Code != 403 {
		t.Fatalf("foreign origin: %d", w.Code)
	}
	w = do(t, h, "PUT", "/api/note?name=x", `{"body":"x","base":""}`, map[string]string{"Origin": "http://127.0.0.1:8484"})
	if w.Code != 200 {
		t.Fatalf("same origin: %d", w.Code)
	}
}

func TestServesApp(t *testing.T) {
	h := NewServer(newStore(t))
	for _, p := range []string{"/", "/app.js", "/style.css"} {
		if w := do(t, h, "GET", p, "", nil); w.Code != 200 || w.Body.Len() == 0 {
			t.Fatalf("%s: %d", p, w.Code)
		}
	}
}

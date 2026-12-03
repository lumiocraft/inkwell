package main

import (
	"embed"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"strings"
)

//go:embed web
var webFS embed.FS

type Server struct {
	store *Store
	mux   *http.ServeMux
}

func NewServer(st *Store) *Server {
	s := &Server{store: st, mux: http.NewServeMux()}
	sub, _ := fs.Sub(webFS, "web")
	s.mux.Handle("/", http.FileServer(http.FS(sub)))
	s.mux.HandleFunc("/api/notes", s.notes)
	s.mux.HandleFunc("/api/note", s.note)
	s.mux.HandleFunc("/api/search", s.search)
	s.mux.HandleFunc("/api/backlinks", s.backlinks)
	s.mux.HandleFunc("/api/resolve", s.resolve)
	s.mux.HandleFunc("/api/history", s.history)
	s.mux.HandleFunc("/api/version", s.version)
	return s
}

// ServeHTTP only answers local browsers: it refuses foreign Host headers
// (DNS rebinding) and cross-site writes.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		host = r.Host
	}
	host = strings.Trim(host, "[]")
	if host != "localhost" && host != "127.0.0.1" && host != "::1" {
		http.Error(w, "forbidden host", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		if o := r.Header.Get("Origin"); o != "" {
			u, err := url.Parse(o)
			if err != nil || u.Host != r.Host {
				http.Error(w, "forbidden origin", http.StatusForbidden)
				return
			}
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'")
	s.mux.ServeHTTP(w, r)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	switch {
	case errors.Is(err, ErrBadName):
		code = http.StatusBadRequest
	case errors.Is(err, ErrNotFound):
		code = http.StatusNotFound
	case errors.Is(err, ErrConflict):
		code = http.StatusConflict
	case errors.Is(err, ErrTooBig):
		code = http.StatusRequestEntityTooLarge
	}
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func (s *Server) notes(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, s.store.List())
}

func (s *Server) note(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	switch r.Method {
	case http.MethodGet:
		body, hash, err := s.store.Read(name)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, map[string]string{"name": name, "body": body, "hash": hash})
	case http.MethodPut:
		var in struct {
			Body string `json:"body"`
			Base string `json:"base"`
		}
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxNoteSize+4096))
		if err == nil {
			err = json.Unmarshal(data, &in)
		}
		if err != nil {
			writeJSON(w, 400, map[string]string{"error": "bad request"})
			return
		}
		hash, err := s.store.Save(name, in.Body, in.Base)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, map[string]string{"hash": hash})
	case http.MethodDelete:
		if err := s.store.Delete(name); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, 200, map[string]string{"ok": "moved to .inkwell/trash"})
	default:
		http.Error(w, "method not allowed", 405)
	}
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	hits := s.store.Search(r.URL.Query().Get("q"), 50)
	if hits == nil {
		hits = []Hit{}
	}
	writeJSON(w, 200, hits)
}

func (s *Server) backlinks(w http.ResponseWriter, r *http.Request) {
	name, err := CleanName(r.URL.Query().Get("name"))
	if err != nil {
		fail(w, err)
		return
	}
	out := s.store.Backlinks(name)
	if out == nil {
		out = []Note{}
	}
	writeJSON(w, 200, out)
}

func (s *Server) resolve(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]string{"name": s.store.Resolve(r.URL.Query().Get("target"))})
}

func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	vs, err := s.store.Versions(r.URL.Query().Get("name"))
	if err != nil {
		fail(w, err)
		return
	}
	if vs == nil {
		vs = []Version{}
	}
	writeJSON(w, 200, vs)
}

func (s *Server) version(w http.ResponseWriter, r *http.Request) {
	body, err := s.store.ReadVersion(r.URL.Query().Get("name"), r.URL.Query().Get("id"))
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"body": body})
}

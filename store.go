package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	metaDir     = ".inkwell"
	maxVersions = 200
	maxNoteSize = 5 << 20
)

var (
	ErrConflict = errors.New("the note changed on disk since you opened it")
	ErrBadName  = errors.New("invalid note name")
	ErrNotFound = errors.New("note not found")
	ErrTooBig   = errors.New("note is too large")
)

var linkRe = regexp.MustCompile(`\[\[([^\]\|#\n]+)(?:[\|#][^\]\n]*)?\]\]`)

// Note is the in-memory index entry for one markdown file.
type Note struct {
	Name  string    `json:"name"`
	Title string    `json:"title"`
	Mod   time.Time `json:"mod"`
	Size  int64     `json:"size"`

	lower string
	links []string
}

// Version is one saved snapshot of a note.
type Version struct {
	ID   string    `json:"id"`
	Time time.Time `json:"time"`
	Size int64     `json:"size"`
}

// Hit is one search result.
type Hit struct {
	Name    string `json:"name"`
	Title   string `json:"title"`
	Snippet string `json:"snippet"`
	score   int
	mod     time.Time
}

// Store keeps notes as plain .md files under root and an in-memory index.
type Store struct {
	root  string
	mu    sync.Mutex
	notes map[string]*Note
	rmap  map[string]string // lowercase name, title or basename -> note name; nil when stale
}

func NewStore(root string) (*Store, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(abs, 0o755); err != nil {
		return nil, err
	}
	return &Store{root: abs, notes: map[string]*Note{}}, nil
}

// CleanName validates a note name such as "ideas/garden" (no extension).
func CleanName(name string) (string, error) {
	name = strings.TrimSpace(strings.ReplaceAll(name, "\\", "/"))
	name = strings.TrimSuffix(name, ".md")
	if name == "" || len(name) > 200 {
		return "", ErrBadName
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".") || strings.TrimSpace(part) != part || reservedName(part) {
			return "", ErrBadName
		}
		for _, r := range part {
			if r < 32 || strings.ContainsRune(`<>:"|?*`, r) {
				return "", ErrBadName
			}
		}
	}
	return name, nil
}

var reservedRe = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])$`)

// reservedName reports Windows device names such as CON or COM1, with or
// without an extension, which cannot be used as file names there.
func reservedName(part string) bool {
	base := part
	if i := strings.Index(base, "."); i >= 0 {
		base = base[:i]
	}
	return reservedRe.MatchString(strings.TrimSpace(base))
}

func (s *Store) path(name string) string {
	return filepath.Join(s.root, filepath.FromSlash(name)+".md")
}

func Hash(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:8])
}

func titleOf(name, body string) string {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(line[2:])
		}
		if line != "" {
			break
		}
	}
	if i := strings.LastIndex(name, "/"); i >= 0 {
		return name[i+1:]
	}
	return name
}

// Refresh re-reads files whose size or time changed and drops deleted ones.
func (s *Store) Refresh() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := map[string]bool{}
	err := filepath.WalkDir(s.root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p != s.root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".md") || strings.HasPrefix(d.Name(), ".") {
			return nil
		}
		rel, _ := filepath.Rel(s.root, p)
		name, err := CleanName(filepath.ToSlash(rel))
		if err != nil {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		seen[name] = true
		if old, ok := s.notes[name]; ok && old.Mod.Equal(info.ModTime()) && old.Size == info.Size() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		s.notes[name] = index(name, string(b), info.ModTime(), info.Size())
		s.rmap = nil
		return nil
	})
	for name := range s.notes {
		if !seen[name] {
			delete(s.notes, name)
			s.rmap = nil
		}
	}
	return err
}

func index(name, body string, mod time.Time, size int64) *Note {
	n := &Note{Name: name, Title: titleOf(name, body), Mod: mod, Size: size}
	n.lower = strings.ToLower(n.Title + "\n" + name + "\n" + body)
	for _, m := range linkRe.FindAllStringSubmatch(body, -1) {
		n.links = append(n.links, strings.ToLower(strings.TrimSpace(m[1])))
	}
	return n
}

// List returns all notes, newest first.
func (s *Store) List() []Note {
	_ = s.Refresh()
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Note, 0, len(s.notes))
	for _, n := range s.notes {
		out = append(out, *n)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Mod.Equal(out[j].Mod) {
			return out[i].Mod.After(out[j].Mod)
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Read returns the note body and its hash.
func (s *Store) Read(name string) (string, string, error) {
	name, err := CleanName(name)
	if err != nil {
		return "", "", err
	}
	b, err := os.ReadFile(s.path(name))
	if errors.Is(err, fs.ErrNotExist) {
		return "", "", ErrNotFound
	}
	if err != nil {
		return "", "", err
	}
	return string(b), Hash(b), nil
}

// Save writes a note atomically. baseHash is the hash the editor loaded; an
// empty baseHash means "this is a new note". If the file on disk no longer
// matches, nothing is written and ErrConflict is returned.
func (s *Store) Save(name, body, baseHash string) (string, error) {
	name, err := CleanName(name)
	if err != nil {
		return "", err
	}
	if len(body) > maxNoteSize {
		return "", ErrTooBig
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.path(name)
	cur, err := os.ReadFile(p)
	exists := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if exists && Hash(cur) != baseHash {
		return "", ErrConflict
	}
	if !exists && baseHash != "" {
		return "", ErrConflict
	}
	if exists && string(cur) == body {
		return Hash(cur), nil
	}
	if exists {
		if err := s.snapshot(name, cur); err != nil {
			return "", fmt.Errorf("could not keep a version, note not changed: %w", err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	if err := writeAtomic(p, []byte(body)); err != nil {
		return "", err
	}
	if info, err := os.Stat(p); err == nil {
		s.notes[name] = index(name, body, info.ModTime(), info.Size())
		s.rmap = nil
	}
	return Hash([]byte(body)), nil
}

func writeAtomic(p string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(p), ".inkwell-tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	ok := false
	defer func() {
		if !ok {
			f.Close()
			os.Remove(tmp)
		}
	}()
	if _, err := f.Write(data); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		return err
	}
	ok = true
	if d, err := os.Open(filepath.Dir(p)); err == nil {
		d.Sync()
		d.Close()
	}
	return nil
}

func (s *Store) histDir(name string) string {
	return filepath.Join(s.root, metaDir, "history", filepath.FromSlash(name))
}

func (s *Store) snapshot(name string, data []byte) error {
	dir := s.histDir(name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// skip when the newest snapshot is identical
	if vs := s.versionFiles(name); len(vs) > 0 {
		if last, err := os.ReadFile(filepath.Join(dir, vs[len(vs)-1])); err == nil && string(last) == string(data) {
			return nil
		}
	}
	id := time.Now().UTC().Format("20060102-150405.000000")
	if err := writeAtomic(filepath.Join(dir, id+".md"), data); err != nil {
		return err
	}
	vs := s.versionFiles(name)
	for len(vs) > maxVersions {
		os.Remove(filepath.Join(dir, vs[0]))
		vs = vs[1:]
	}
	return nil
}

func (s *Store) versionFiles(name string) []string {
	ents, err := os.ReadDir(s.histDir(name))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") && !strings.HasPrefix(e.Name(), ".") {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

// Versions lists saved snapshots, newest first.
func (s *Store) Versions(name string) ([]Version, error) {
	name, err := CleanName(name)
	if err != nil {
		return nil, err
	}
	var out []Version
	for _, f := range s.versionFiles(name) {
		id := strings.TrimSuffix(f, ".md")
		t, err := time.Parse("20060102-150405.000000", id)
		if err != nil {
			continue
		}
		var size int64
		if info, err := os.Stat(filepath.Join(s.histDir(name), f)); err == nil {
			size = info.Size()
		}
		out = append(out, Version{ID: id, Time: t, Size: size})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out, nil
}

var versionIDRe = regexp.MustCompile(`^\d{8}-\d{6}\.\d{6}$`)

// ReadVersion returns the text of one snapshot.
func (s *Store) ReadVersion(name, id string) (string, error) {
	name, err := CleanName(name)
	if err != nil || !versionIDRe.MatchString(id) {
		return "", ErrBadName
	}
	b, err := os.ReadFile(filepath.Join(s.histDir(name), id+".md"))
	if errors.Is(err, fs.ErrNotExist) {
		return "", ErrNotFound
	}
	return string(b), err
}

// Delete moves a note to .inkwell/trash. Nothing is ever erased.
func (s *Store) Delete(name string) error {
	name, err := CleanName(name)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.path(name)
	if _, err := os.Stat(p); err != nil {
		return ErrNotFound
	}
	dst := filepath.Join(s.root, metaDir, "trash", filepath.FromSlash(name)+"-"+time.Now().UTC().Format("20060102-150405")+".md")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.Rename(p, dst); err != nil {
		return err
	}
	delete(s.notes, name)
	s.rmap = nil
	return nil
}

// resolve maps a link target to a note name. Exact names win over titles,
// titles over base names; ties go to the alphabetically first note. The map
// is built once and reused until a note is added, changed or removed.
func (s *Store) resolve(target string) string {
	if s.rmap == nil {
		names := make([]string, 0, len(s.notes))
		for name := range s.notes {
			names = append(names, name)
		}
		sort.Strings(names)
		m := make(map[string]string, len(names)*3)
		add := func(k, name string) {
			if _, ok := m[k]; !ok {
				m[k] = name
			}
		}
		for _, name := range names {
			add(strings.ToLower(name), name)
		}
		for _, name := range names {
			add(strings.ToLower(s.notes[name].Title), name)
		}
		for _, name := range names {
			if i := strings.LastIndex(name, "/"); i >= 0 {
				add(strings.ToLower(name[i+1:]), name)
			}
		}
		s.rmap = m
	}
	return s.rmap[strings.ToLower(strings.TrimSuffix(strings.TrimSpace(target), ".md"))]
}

// Backlinks lists notes that link to name with [[name]].
func (s *Store) Backlinks(name string) []Note {
	_ = s.Refresh()
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []Note
	for _, n := range s.notes {
		if n.Name == name {
			continue
		}
		for _, l := range n.links {
			if s.resolve(l) == name {
				out = append(out, *n)
				break
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Resolve finds the note a [[link]] points to ("" if none yet).
func (s *Store) Resolve(target string) string {
	_ = s.Refresh()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.resolve(target)
}

// Search finds notes containing every word of q.
func (s *Store) Search(q string, limit int) []Hit {
	_ = s.Refresh()
	terms := strings.Fields(strings.ToLower(q))
	if len(terms) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var hits []Hit
	for _, n := range s.notes {
		score := 0
		ok := true
		first := -1
		for _, t := range terms {
			i := strings.Index(n.lower, t)
			if i < 0 {
				ok = false
				break
			}
			if first < 0 || i < first {
				first = i
			}
			score += strings.Count(n.lower, t)
			if strings.Contains(strings.ToLower(n.Title), t) {
				score += 20
			}
			if strings.Contains(strings.ToLower(n.Name), t) {
				score += 10
			}
		}
		if !ok {
			continue
		}
		hits = append(hits, Hit{Name: n.Name, Title: n.Title, score: score, mod: n.Mod, Snippet: s.snippet(n.Name, terms[0])})
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].mod.After(hits[j].mod)
	})
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}
	return hits
}

func (s *Store) snippet(name, term string) string {
	b, err := os.ReadFile(s.path(name))
	if err != nil {
		return ""
	}
	text := string(b)
	i := strings.Index(strings.ToLower(text), term)
	if i < 0 {
		i = 0
	}
	start, end := i-40, i+100
	if start < 0 {
		start = 0
	}
	if end > len(text) {
		end = len(text)
	}
	// a snippet that starts or stops mid-word reads like a glitch, so snap to spaces
	if start > 0 {
		if j := strings.IndexAny(text[start:end], " \n\t"); j >= 0 {
			start += j + 1
		}
	}
	if end < len(text) {
		if j := strings.LastIndexAny(text[start:end], " \n\t"); j > 0 {
			end = start + j
		}
	}
	for start > 0 && !isRuneStart(text[start]) {
		start--
	}
	for end < len(text) && !isRuneStart(text[end]) {
		end++
	}
	chunk := wikiAlias.ReplaceAllString(text[start:end], "$1")
	return strings.Join(strings.Fields(snipClean.Replace(chunk)), " ")
}

var wikiAlias = regexp.MustCompile(`\[\[[^\]\|\n]+\|([^\]\n]+)\]\]`)

var snipClean = strings.NewReplacer("[[", "", "]]", "", "**", "", "# ", "", "> ", "", "|", " ")

func isRuneStart(b byte) bool { return b&0xC0 != 0x80 }

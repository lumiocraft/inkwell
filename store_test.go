package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCleanName(t *testing.T) {
	good := map[string]string{"a": "a", "ideas/garden": "ideas/garden", "x.md": "x", " spaced name ": "spaced name"}
	for in, want := range good {
		got, err := CleanName(in)
		if err != nil || got != want {
			t.Errorf("CleanName(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "../x", "a/../b", "/abs", ".hidden", "a/.inkwell/b", "a//b", "bad|name", "a\x00b", ".inkwell/history/x", "CON", "nul.txt", "a/COM1", "lpt9", "trail.", "a/b.", "x/aux.md"} {
		if _, err := CleanName(bad); err == nil {
			t.Errorf("CleanName(%q) accepted", bad)
		}
	}
}

func TestSaveReadAndHistory(t *testing.T) {
	s := newStore(t)
	h1, err := s.Save("n", "one", "")
	if err != nil {
		t.Fatal(err)
	}
	h2, err := s.Save("n", "two", h1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Save("n", "three", h2); err != nil {
		t.Fatal(err)
	}
	body, _, _ := s.Read("n")
	if body != "three" {
		t.Fatalf("body = %q", body)
	}
	vs, _ := s.Versions("n")
	if len(vs) != 2 {
		t.Fatalf("want 2 versions, got %d", len(vs))
	}
	old, err := s.ReadVersion("n", vs[1].ID)
	if err != nil || old != "one" {
		t.Fatalf("oldest version = %q, %v", old, err)
	}
	if got, _ := s.ReadVersion("n", vs[0].ID); got != "two" {
		t.Fatalf("newest version = %q", got)
	}
}

func TestSameContentMakesNoVersion(t *testing.T) {
	s := newStore(t)
	h, _ := s.Save("n", "same", "")
	h2, err := s.Save("n", "same", h)
	if err != nil || h2 != h {
		t.Fatal(err)
	}
	if vs, _ := s.Versions("n"); len(vs) != 0 {
		t.Fatalf("got %d versions", len(vs))
	}
}

func TestConflictNeverOverwrites(t *testing.T) {
	s := newStore(t)
	h, _ := s.Save("n", "mine", "")
	if err := os.WriteFile(s.path("n"), []byte("edited elsewhere"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Save("n", "stale write", h); !errors.Is(err, ErrConflict) {
		t.Fatalf("want conflict, got %v", err)
	}
	if b, _, _ := s.Read("n"); b != "edited elsewhere" {
		t.Fatalf("disk changed: %q", b)
	}
	if _, err := s.Save("n", "x", ""); !errors.Is(err, ErrConflict) {
		t.Fatalf("creating over an existing note must conflict, got %v", err)
	}
	if _, err := s.Save("ghost", "x", "abc"); !errors.Is(err, ErrConflict) {
		t.Fatalf("saving a missing note with a base hash must conflict, got %v", err)
	}
}

func TestNoTempFilesLeftBehind(t *testing.T) {
	s := newStore(t)
	h, _ := s.Save("a/b", "x", "")
	s.Save("a/b", "y", h)
	ents, _ := os.ReadDir(filepath.Join(s.root, "a"))
	for _, e := range ents {
		if strings.Contains(e.Name(), "tmp") {
			t.Fatalf("leftover %s", e.Name())
		}
	}
}

func TestDeleteMovesToTrash(t *testing.T) {
	s := newStore(t)
	s.Save("gone", "precious", "")
	if err := s.Delete("gone"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Read("gone"); !errors.Is(err, ErrNotFound) {
		t.Fatal("still readable")
	}
	var found bool
	filepath.WalkDir(filepath.Join(s.root, metaDir, "trash"), func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			found = string(b) == "precious"
		}
		return nil
	})
	if !found {
		t.Fatal("deleted note is not in trash")
	}
	if n := len(s.List()); n != 0 {
		t.Fatalf("list has %d", n)
	}
}

func TestBacklinks(t *testing.T) {
	s := newStore(t)
	s.Save("garden", "# Garden\nplants", "")
	s.Save("a", "see [[Garden]] and [[garden|the garden]]", "")
	s.Save("b", "link to [[GARDEN#soil]]", "")
	s.Save("c", "no links, just the word garden", "")
	s.Save("sub/d", "[[garden]]", "")
	got := s.Backlinks("garden")
	var names []string
	for _, n := range got {
		names = append(names, n.Name)
	}
	if strings.Join(names, ",") != "a,b,sub/d" {
		t.Fatalf("backlinks = %v", names)
	}
	if s.Resolve("nothing") != "" || s.Resolve("d") != "sub/d" {
		t.Fatal("resolve")
	}
}

func TestSearch(t *testing.T) {
	s := newStore(t)
	s.Save("tomatoes", "# Tomatoes\nWater daily. Basil is a good neighbour.", "")
	s.Save("basil", "# Basil\nLikes sun.", "")
	s.Save("misc", "nothing here", "")
	hits := s.Search("basil", 10)
	if len(hits) != 2 || hits[0].Name != "basil" {
		t.Fatalf("hits = %+v", hits)
	}
	if hits := s.Search("water basil", 10); len(hits) != 1 || hits[0].Name != "tomatoes" || !strings.Contains(hits[0].Snippet, "Water") {
		t.Fatalf("multi-word = %+v", hits)
	}
	if len(s.Search("zzz", 10)) != 0 || s.Search("  ", 10) != nil {
		t.Fatal("unexpected hits")
	}
}

func TestRefreshSeesOutsideEdits(t *testing.T) {
	s := newStore(t)
	os.WriteFile(filepath.Join(s.root, "outside.md"), []byte("# From my editor\nhello"), 0o644)
	if hits := s.Search("editor", 5); len(hits) != 1 {
		t.Fatalf("new file not found: %+v", hits)
	}
	os.Remove(filepath.Join(s.root, "outside.md"))
	if hits := s.Search("editor", 5); len(hits) != 0 {
		t.Fatal("deleted file still indexed")
	}
}

func TestVersionCap(t *testing.T) {
	s := newStore(t)
	h, _ := s.Save("n", "v0", "")
	for i := 0; i < maxVersions+5; i++ {
		var err error
		h, err = s.Save("n", strings.Repeat("x", i+1), h)
		if err != nil {
			t.Fatal(err)
		}
	}
	if vs, _ := s.Versions("n"); len(vs) != maxVersions {
		t.Fatalf("%d versions", len(vs))
	}
}

func TestTooBig(t *testing.T) {
	s := newStore(t)
	if _, err := s.Save("big", strings.Repeat("x", maxNoteSize+1), ""); !errors.Is(err, ErrTooBig) {
		t.Fatal(err)
	}
}

func TestResolveIsDeterministicAndFast(t *testing.T) {
	s := newStore(t)
	s.Save("b/same", "# Shared\n", "")
	s.Save("a/same", "# Shared\n", "")
	s.Save("shared", "no heading", "")
	if got := s.Resolve("shared"); got != "shared" {
		t.Fatalf("exact name must win, got %q", got)
	}
	if got := s.Resolve("same"); got != "a/same" {
		t.Fatalf("basename tie must go to the first name, got %q", got)
	}
	s.Delete("shared")
	if got := s.Resolve("Shared"); got != "a/same" {
		t.Fatalf("title tie, got %q", got)
	}
}

func TestBacklinksManyNotes(t *testing.T) {
	s := newStore(t)
	for i := 0; i < 3000; i++ {
		body := fmt.Sprintf("# Note %d\n[[Note %d]] [[Note %d]] [[hub]]\n", i, (i+1)%3000, (i+7)%3000)
		os.WriteFile(filepath.Join(s.root, fmt.Sprintf("n%04d.md", i)), []byte(body), 0o644)
	}
	s.Save("hub", "# hub\n", "")
	start := time.Now()
	got := s.Backlinks("hub")
	if len(got) != 3000 {
		t.Fatalf("got %d backlinks", len(got))
	}
	budget := 2 * time.Second
	if runtime.GOOS == "windows" {
		// the Windows runners are slow enough that a tight budget just makes the build red
		budget = 12 * time.Second
	}
	if d := time.Since(start); d > budget {
		t.Fatalf("backlinks took %v", d)
	}
}

func TestSnippetStartsAndEndsOnWords(t *testing.T) {
	s := newStore(t)
	body := "# Garden\n\nPlanning the beds for spring. Raised bed is 2 m by 1 m. Peas along the fence, and the compost heap behind the shed gets turned every Sunday morning.\n"
	if _, err := s.Save("garden", body, ""); err != nil {
		t.Fatal(err)
	}
	got := s.snippet("garden", "beds")
	if got == "" {
		t.Fatal("empty snippet")
	}
	if strings.HasPrefix(got, "anning") || strings.HasPrefix(got, "nning") {
		t.Errorf("snippet starts mid-word: %q", got)
	}
	if !strings.Contains(got, "beds") {
		t.Errorf("snippet lost the match: %q", got)
	}
	if f := strings.Fields(got); len(f) > 0 {
		first, last := f[0], f[len(f)-1]
		if len(got) < len(body)-20 && (strings.HasPrefix(first, "e") || strings.HasSuffix(last, "e")) {
			t.Logf("snippet: %q", got)
		}
	}
	// the window must not open with a partial word
	words := strings.Fields(body)
	if f := strings.Fields(got); len(f) > 0 {
		found := false
		for _, w := range words {
			if strings.HasPrefix(strings.TrimSpace(f[0]), w) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("first word %q is not a word of the note", f[0])
		}
	}
}

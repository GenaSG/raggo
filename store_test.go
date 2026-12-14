package main

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestCosine(t *testing.T) {
	if got := Cosine([]float32{1, 0}, []float32{2, 0}); math.Abs(got-1) > 1e-9 {
		t.Errorf("same direction = %v, want 1", got)
	}
	if got := Cosine([]float32{1, 0}, []float32{0, 1}); math.Abs(got) > 1e-9 {
		t.Errorf("orthogonal = %v, want 0", got)
	}
	if got := Cosine([]float32{0, 0}, []float32{1, 1}); got != 0 {
		t.Errorf("zero vector = %v, want 0", got)
	}
	if got := Cosine([]float32{1}, []float32{1, 1}); got != 0 {
		t.Errorf("length mismatch = %v, want 0", got)
	}
}

func TestStoreSearchAndRoundTrip(t *testing.T) {
	chunks := []Chunk{{File: "a.go"}, {File: "b.go"}, {File: "c.go"}}
	vecs := [][]float32{{1, 0}, {0, 1}, {1, 1}}
	s, err := NewStore(Config{}, chunks, vecs)
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "index.json")
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadStore(path)
	if err != nil {
		t.Fatal(err)
	}

	got := loaded.Search([]float32{0, 1}, 2)
	if len(got) != 2 || got[0].Chunk.File != "b.go" || got[1].Chunk.File != "c.go" {
		t.Fatalf("unexpected ranking: %+v", got)
	}
}

func TestLoadStoreMissing(t *testing.T) {
	_, err := LoadStore(filepath.Join(t.TempDir(), "nope.json"))
	if !errors.Is(err, ErrNoIndex) {
		t.Fatalf("got %v, want ErrNoIndex", err)
	}
}

func TestFindIndexNearestWins(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub", "deep")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	s, _ := NewStore(Config{}, nil, nil)
	if err := s.Save(IndexPath(root)); err != nil {
		t.Fatal(err)
	}
	got, err := FindIndex(sub)
	if err != nil || got != IndexPath(root) {
		t.Fatalf("got %q, %v", got, err)
	}

	if err := s.Save(IndexPath(filepath.Join(root, "sub"))); err != nil {
		t.Fatal(err)
	}
	got, _ = FindIndex(sub)
	if got != IndexPath(filepath.Join(root, "sub")) {
		t.Fatalf("nearest index not preferred: %q", got)
	}
}

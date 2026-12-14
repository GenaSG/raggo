package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
)

// Entry pairs a chunk with its embedding.
type Entry struct {
	Chunk  Chunk     `json:"chunk"`
	Vector []float32 `json:"vector"`
}

// Store is an in-memory vector index that can be persisted as JSON.
type Store struct {
	Config  Config  `json:"config"`
	Entries []Entry `json:"entries"`
}

// Result is a search hit.
type Result struct {
	Chunk Chunk
	Score float64
}

func NewStore(cfg Config, chunks []Chunk, vecs [][]float32) (*Store, error) {
	if len(chunks) != len(vecs) {
		return nil, fmt.Errorf("%d chunks but %d vectors", len(chunks), len(vecs))
	}
	s := &Store{Config: cfg, Entries: make([]Entry, len(chunks))}
	for i := range chunks {
		s.Entries[i] = Entry{Chunk: chunks[i], Vector: vecs[i]}
	}
	return s, nil
}

// Search returns the k entries most similar to query, best first.
func (s *Store) Search(query []float32, k int) []Result {
	results := make([]Result, 0, len(s.Entries))
	for _, e := range s.Entries {
		results = append(results, Result{Chunk: e.Chunk, Score: Cosine(query, e.Vector)})
	}
	sort.Slice(results, func(i, j int) bool { return results[i].Score > results[j].Score })
	if k < len(results) {
		results = results[:k]
	}
	return results
}

// Cosine returns the cosine similarity of a and b: 1 means same direction,
// 0 unrelated. It returns 0 for mismatched lengths or zero vectors.
func Cosine(a, b []float32) float64 {
	if len(a) != len(b) {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

const (
	dataDirName = ".raggo"
	indexFile   = "index.json"
)

// IndexPath returns where the index for an ingested root directory lives.
func IndexPath(root string) string {
	return filepath.Join(root, dataDirName, indexFile)
}

// FindIndex searches start and its parents for a .raggo index, nearest first.
func FindIndex(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		p := IndexPath(dir)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", ErrNoIndex
		}
		dir = parent
	}
}

func (s *Store) Save(path string) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path) // atomic: never leaves a half-written index
}

var ErrNoIndex = errors.New("no index found; run `raggo ingest <dir>` first")

func LoadStore(path string) (*Store, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNoIndex
	}
	if err != nil {
		return nil, err
	}
	var s Store
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("corrupt index %s: %w", path, err)
	}
	return &s, nil
}

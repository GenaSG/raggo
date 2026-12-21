package main

import (
	"slices"
	"testing"
)

func TestTokenize(t *testing.T) {
	got := tokenize("How do I call cJSON_GetErrorPtr or parseHTTPRequest?")
	for _, want := range []string{"cjson_geterrorptr", "cjson", "get", "error", "ptr", "parsehttprequest", "parse", "http", "request", "call"} {
		if !slices.Contains(got, want) {
			t.Errorf("missing %q in %v", want, got)
		}
	}
	for _, bad := range []string{"how", "do", "or"} {
		if slices.Contains(got, bad) {
			t.Errorf("stop word %q kept", bad)
		}
	}
}

func TestBM25PrefersRareTermMatch(t *testing.T) {
	chunks := []Chunk{
		{File: "a.c", Text: "int cJSON_Duplicate(const cJSON *item) { copy the item }"},
		{File: "b.c", Text: "int other(void) { copy copy copy }"},
		{File: "c.c", Text: "static int helper(void) { return 0; }"},
	}
	scores := NewBM25(chunks).Scores("how do I duplicate an item")
	if !(scores[0] > scores[1] && scores[1] >= scores[2]) {
		t.Errorf("scores = %v", scores)
	}
	if scores[2] != 0 {
		t.Errorf("unrelated chunk scored %v", scores[2])
	}
}

// Hybrid search must rescue a chunk that vector search ranks last but that
// uniquely matches a keyword.
func TestHybridRescuesKeywordMatch(t *testing.T) {
	chunks := []Chunk{
		{File: "a.c", Text: "alpha alpha"},
		{File: "b.c", Text: "beta beta"},
		{File: "c.c", Text: "gamma zebra"},
	}
	vecs := [][]float32{{1, 0}, {0.9, 0.1}, {0, 1}}
	store, err := NewStore(Config{}, chunks, vecs)
	if err != nil {
		t.Fatal(err)
	}
	s := NewSearcher(store)
	qv := []float32{1, 0}
	if got := s.Vector(qv, 3)[2].Chunk.File; got != "c.c" {
		t.Fatalf("setup: vector ranks %s last", got)
	}
	if got := s.Hybrid("zebra", qv, 3)[0].Chunk.File; got != "c.c" && got != "a.c" {
		t.Errorf("hybrid top = %s", got)
	}
	hits := s.Hybrid("zebra", qv, 2)
	found := false
	for _, h := range hits {
		found = found || h.Chunk.File == "c.c"
	}
	if !found || len(hits) != 2 {
		t.Errorf("hybrid top 2 = %+v", hits)
	}
}

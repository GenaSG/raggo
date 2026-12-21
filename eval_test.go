package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
)

// axisEmbedder maps a text to a one-hot vector by the first keyword it contains.
type axisEmbedder struct{ words []string }

func (a axisEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, t := range texts {
		v := make([]float32, len(a.words))
		for j, w := range a.words {
			if strings.Contains(t, w) {
				v[j] = 1
				break
			}
		}
		out[i] = v
	}
	return out, nil
}

func TestRunEvalRanksAndMetrics(t *testing.T) {
	emb := axisEmbedder{words: []string{"alpha", "beta", "gamma"}}
	chunks := []Chunk{
		{File: "src/a.c", Text: "alpha one"},
		{File: "src/b.c", Text: "beta two"},
		{File: "src/c.c", Text: "gamma three"},
	}
	vecs, _ := emb.Embed(context.Background(), []string{chunks[0].Text, chunks[1].Text, chunks[2].Text})
	store, err := NewStore(Config{}, chunks, vecs)
	if err != nil {
		t.Fatal(err)
	}
	set := &EvalSet{Questions: []EvalCase{
		{Question: "alpha?", Expect: []Expectation{{File: "a.c"}}},                     // suffix match, rank 1
		{Question: "beta?", Expect: []Expectation{{File: "src/b.c", Contains: "zzz"}}}, // content mismatch: miss
		{Question: "gamma?", Expect: []Expectation{{File: "x.c"}, {File: "c.c", Contains: "three"}}},
	}}
	search := func(_ string, qv []float32, k int) []Result { return store.Search(qv, k) }
	rep, err := RunEval(context.Background(), emb, search, set, 3, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Cases[0].Rank != 1 || rep.Cases[1].Rank != 0 || rep.Cases[2].Rank != 1 {
		t.Fatalf("ranks = %d %d %d", rep.Cases[0].Rank, rep.Cases[1].Rank, rep.Cases[2].Rank)
	}
	if got := rep.HitAt(1); got < 0.66 || got > 0.67 {
		t.Errorf("hit@1 = %v", got)
	}
	if got := rep.MRR(); got < 0.66 || got > 0.67 {
		t.Errorf("MRR = %v", got)
	}
	var buf bytes.Buffer
	printComparison(&buf, []string{"vector"}, []EvalReport{rep})
	if !strings.Contains(buf.String(), "miss") || !strings.Contains(buf.String(), "hit@1") {
		t.Errorf("report: %s", buf.String())
	}
}

func TestLoadEvalSetValidation(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.yaml")
	writeFile(t, good, []byte("questions:\n  - q: what?\n    expect:\n      - file: a.c\n        contains: foo\n"))
	if _, err := LoadEvalSet(good); err != nil {
		t.Fatal(err)
	}
	bad := map[string]string{
		"empty":       "",
		"no expect":   "questions:\n  - q: what?\n",
		"no file":     "questions:\n  - q: x\n    expect:\n      - contains: y\n",
		"unknown key": "questions:\n  - q: x\n    expec: []\n",
	}
	for name, body := range bad {
		p := filepath.Join(dir, name+".yaml")
		writeFile(t, p, []byte(body))
		if _, err := LoadEvalSet(p); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

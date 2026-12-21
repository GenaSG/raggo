package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadConfigDefaultsWhenMissing(t *testing.T) {
	cfg, found, err := LoadConfig(t.TempDir())
	if err != nil || found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	if cfg.Embedding.Model != defaultEmbedModel || cfg.Embedding.MaxTokens != defaultMaxTokens {
		t.Errorf("defaults not applied: %+v", cfg.Embedding)
	}
	if r := cfg.RuleFor("a/b.go"); r.Strategy != StrategyText || r.Size != defaultSize {
		t.Errorf("default rule = %+v", r)
	}
}

func TestLoadConfigRulesFirstMatchWins(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, configFileName), []byte(`
embedding:
  max_tokens: 256
chunking:
  - strategy: ast
    match: ["**/*.go"]
  - strategy: text
    size: 300
    overlap: 30
    match: ["*.txt", "docs/"]
  - strategy: text
    size: 50
    match: ["**"]
`))
	cfg, found, err := LoadConfig(root)
	if err != nil || !found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	if cfg.Embedding.MaxTokens != 256 || cfg.Embedding.Model != defaultEmbedModel {
		t.Errorf("embedding = %+v", cfg.Embedding)
	}
	cases := map[string]string{"pkg/x.go": StrategyAST, "notes.txt": StrategyText, "docs/a.md": StrategyText}
	for path, want := range cases {
		if got := cfg.RuleFor(path).Strategy; got != want {
			t.Errorf("%s: strategy %s, want %s", path, got, want)
		}
	}
	if r := cfg.RuleFor("notes.txt"); r.Size != 300 || r.Overlap != 30 {
		t.Errorf("notes.txt rule = %+v", r)
	}
	if r := cfg.RuleFor("other.md"); r.Size != 50 {
		t.Errorf("catch-all rule = %+v", r)
	}
}

func TestLoadConfigRejectsBadInput(t *testing.T) {
	bad := map[string]string{
		"unknown key":      "chunking:\n  - stratgy: text\n    match: ['*']\n",
		"unknown strategy": "chunking:\n  - strategy: magic\n    match: ['*']\n",
		"overlap >= size":  "chunking:\n  - strategy: text\n    size: 10\n    overlap: 10\n    match: ['*']\n",
		"no match":         "chunking:\n  - strategy: text\n",
		"overlap on ast":   "chunking:\n  - strategy: ast\n    overlap: 10\n    match: ['*']\n",
	}
	for name, body := range bad {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, configFileName), []byte(body))
		if _, _, err := LoadConfig(root); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestLoadConfigRuntimeOptions(t *testing.T) {
	cfg, _, _ := LoadConfig(t.TempDir())
	if cfg.Server.URL != defaultServerURL || cfg.Chat.Model != defaultChatModel || cfg.Retrieval.TopK != defaultTopK {
		t.Errorf("defaults: %+v %+v %+v", cfg.Server, cfg.Chat, cfg.Retrieval)
	}

	root := t.TempDir()
	writeFile(t, filepath.Join(root, configFileName), []byte("server:\n  url: http://box:9999/\nchat:\n  model: llama3\nretrieval:\n  top_k: 9\n"))
	got, _, err := LoadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	if got.Server.URL != "http://box:9999" || got.Chat.Model != "llama3" || got.Retrieval.TopK != 9 {
		t.Errorf("overrides: %+v %+v %+v", got.Server, got.Chat, got.Retrieval)
	}
	// Runtime options must not count as drift from the index.
	if !got.Equal(cfg) {
		t.Error("runtime options changed Equal")
	}

	writeFile(t, filepath.Join(root, configFileName), []byte("retrieval:\n  top_k: -1\n"))
	if _, _, err := LoadConfig(root); err == nil {
		t.Error("negative top_k accepted")
	}
}

func TestConfigEqual(t *testing.T) {
	a, _, _ := LoadConfig(t.TempDir())
	b, _, _ := LoadConfig(t.TempDir())
	if !a.Equal(b) {
		t.Error("identical configs reported different")
	}
	b.Embedding.MaxTokens = 128
	if a.Equal(b) {
		t.Error("different configs reported equal")
	}
}

// limitEmbedder rejects any text longer than max runes, like a model with a context limit.
type limitEmbedder struct{ max int }

func (l limitEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, s := range texts {
		if len([]rune(s)) > l.max {
			return nil, ErrContextLength
		}
		out[i] = []float32{float32(len(s))}
	}
	return out, nil
}

func TestEmbedChunksSplitsOversized(t *testing.T) {
	big := strings.Repeat("word ", 40) // 200 chars
	in := []Chunk{
		{File: "a", StartLine: 1, EndLine: 1, Text: "small"},
		{File: "b", StartLine: 10, EndLine: 10, Text: big},
	}
	got, vecs, splits, err := EmbedChunks(context.Background(), limitEmbedder{max: 60}, in, 2)
	if err != nil {
		t.Fatal(err)
	}
	if splits == 0 || len(got) != len(vecs) || len(got) < 5 {
		t.Fatalf("splits=%d chunks=%d vecs=%d", splits, len(got), len(vecs))
	}
	for _, c := range got {
		if len([]rune(c.Text)) > 60 {
			t.Errorf("chunk still too big: %d", len(c.Text))
		}
		if c.File == "b" && c.StartLine < 10 {
			t.Errorf("line numbers lost the file offset: %+v", c)
		}
	}
}

func TestEmbedChunksUnsplittable(t *testing.T) {
	_, _, _, err := EmbedChunks(context.Background(), limitEmbedder{max: 0}, []Chunk{{File: "a", Text: "x"}}, 1)
	if err == nil {
		t.Fatal("expected error for a chunk that cannot fit")
	}
}

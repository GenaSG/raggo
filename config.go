package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	ignore "github.com/sabhiram/go-gitignore"
	"gopkg.in/yaml.v3"
)

const configFileName = ".raggoconfig.yaml"

const (
	StrategyText = "text"
	StrategyAST  = "ast"
)

const (
	defaultEmbedModel = "embeddinggemma:300m"
	defaultMaxTokens  = 512
	defaultSize       = 800
	defaultOverlap    = 100
	defaultASTSize    = 1200 // characters; code averages about 2 characters per token

	defaultServerURL = "http://localhost:11434"
	defaultChatModel = "gemma3:latest"
	defaultTopK      = 5
	defaultMode      = ModeAuto

	defaultSystemPrompt = `Answer using the provided context as your source of information.
	Treat the context as source material for reasoning, analysis, and generating new content when requested, not merely as a collection of facts to retrieve.
	Cite relevant snippets like [1], including file paths where available. Distinguish between information explicitly present in the context and your own inferences.
	If the context is insufficient, explain the limitations rather than inventing information.`

	ModeVector = "vector"
	ModeHybrid = "hybrid"
	ModeAuto   = "auto"
)

type EmbeddingConfig struct {
	Model     string `yaml:"model" json:"model"`
	MaxTokens int    `yaml:"max_tokens" json:"max_tokens"`
}

// ServerConfig locates the Ollama API used for both embedding and chat.
type ServerConfig struct {
	URL string `yaml:"url"`
}

type ChatConfig struct {
	Model        string `yaml:"model"`
	SystemPrompt string `yaml:"system_prompt"`
}

type RetrievalConfig struct {
	TopK int    `yaml:"top_k"`
	Mode string `yaml:"mode"` // "vector", "hybrid" (vector + BM25) or "auto" (hybrid when the question has 'quoted' terms or identifiers)
}

// ChunkRule selects a chunking strategy for the files matching Match.
// Size is the maximum chunk size in characters. Overlap applies to the text
// strategy only.
type ChunkRule struct {
	Strategy string   `yaml:"strategy" json:"strategy"`
	Size     int      `yaml:"size,omitempty" json:"size,omitempty"`
	Overlap  int      `yaml:"overlap,omitempty" json:"overlap,omitempty"`
	Match    []string `yaml:"match" json:"match"`

	matcher *ignore.GitIgnore
}

// Config is the per-directory ingestion config (<root>/.raggoconfig.yaml).
// The resolved config is stored in the index so later runs can detect drift;
// only the fields that shape the index (embedding, chunking) are stored.
// Server, Chat and Retrieval are runtime options and are not (json:"-").
type Config struct {
	Embedding EmbeddingConfig `yaml:"embedding" json:"embedding"`
	Chunking  []ChunkRule     `yaml:"chunking" json:"chunking"`

	Server    ServerConfig    `yaml:"server" json:"-"`
	Chat      ChatConfig      `yaml:"chat" json:"-"`
	Retrieval RetrievalConfig `yaml:"retrieval" json:"-"`
}

// defaultRule applies to files that match no rule.
func defaultRule() *ChunkRule {
	return &ChunkRule{Strategy: StrategyText, Size: defaultSize, Overlap: defaultOverlap}
}

// LoadConfig reads <root>/.raggoconfig.yaml. found is false when the file is
// absent, in which case defaults are returned. Unknown keys are an error.
func LoadConfig(root string) (cfg Config, found bool, err error) {
	path := filepath.Join(root, configFileName)
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return cfg, false, err
	default:
		found = true
		dec := yaml.NewDecoder(bytes.NewReader(data))
		dec.KnownFields(true)
		if err := dec.Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
			return cfg, found, fmt.Errorf("%s: %w", path, err)
		}
	}
	if cfg.Embedding.Model == "" {
		cfg.Embedding.Model = defaultEmbedModel
	}
	if cfg.Embedding.MaxTokens == 0 {
		cfg.Embedding.MaxTokens = defaultMaxTokens
	}
	if cfg.Server.URL == "" {
		cfg.Server.URL = defaultServerURL
	}
	if cfg.Chat.Model == "" {
		cfg.Chat.Model = defaultChatModel
	}
	if cfg.Chat.SystemPrompt == "" {
		cfg.Chat.SystemPrompt = defaultSystemPrompt
	}
	if cfg.Retrieval.TopK == 0 {
		cfg.Retrieval.TopK = defaultTopK
	}
	if cfg.Retrieval.Mode == "" {
		cfg.Retrieval.Mode = defaultMode
	}
	if err := cfg.prepare(); err != nil {
		return cfg, found, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, found, nil
}

// prepare validates the config, fills rule defaults and compiles the matchers.
func (c *Config) prepare() error {
	if c.Embedding.MaxTokens < 0 {
		return errors.New("embedding.max_tokens must be positive")
	}
	if c.Retrieval.TopK < 0 {
		return errors.New("retrieval.top_k must be positive")
	}
	if c.Retrieval.Mode != ModeVector && c.Retrieval.Mode != ModeHybrid && c.Retrieval.Mode != ModeAuto {
		return fmt.Errorf("retrieval.mode must be %q, %q or %q, got %q", ModeVector, ModeHybrid, ModeAuto, c.Retrieval.Mode)
	}
	c.Server.URL = strings.TrimRight(c.Server.URL, "/")
	for i := range c.Chunking {
		r := &c.Chunking[i]
		switch r.Strategy {
		case StrategyText:
			if r.Size == 0 {
				r.Size = defaultSize
			}
			if r.Size < 0 || r.Overlap < 0 || r.Overlap >= r.Size {
				return fmt.Errorf("chunking[%d]: need size > 0 and 0 <= overlap < size", i)
			}
		case StrategyAST:
			if r.Overlap != 0 {
				return fmt.Errorf("chunking[%d]: overlap does not apply to the %s strategy", i, StrategyAST)
			}
			if r.Size == 0 {
				r.Size = defaultASTSize
			}
			if r.Size < 0 {
				return fmt.Errorf("chunking[%d]: size must be positive", i)
			}
		default:
			return fmt.Errorf("chunking[%d]: unknown strategy %q (want %q or %q)", i, r.Strategy, StrategyText, StrategyAST)
		}
		if len(r.Match) == 0 {
			return fmt.Errorf("chunking[%d]: match must list at least one pattern", i)
		}
		r.matcher = ignore.CompileIgnoreLines(r.Match...)
	}
	return nil
}

// RuleFor returns the first rule matching the slash-separated relative path,
// or the default text rule.
func (c *Config) RuleFor(rel string) *ChunkRule {
	for i := range c.Chunking {
		if c.Chunking[i].matcher.MatchesPath(rel) {
			return &c.Chunking[i]
		}
	}
	return defaultRule()
}

// Equal reports whether two configs would produce the same index.
func (c Config) Equal(o Config) bool {
	a, _ := json.Marshal(c)
	b, _ := json.Marshal(o)
	return bytes.Equal(a, b)
}

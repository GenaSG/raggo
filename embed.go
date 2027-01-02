package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

// Embedder turns texts into vectors. Keeping it an interface lets tests
// and other providers plug in without touching the rest of the code.
type Embedder interface {
	Embed(ctx context.Context, texts []string) ([][]float32, error)
}

// OllamaClient talks to a local Ollama server.
type OllamaClient struct {
	BaseURL string
	Model   string
	HTTP    *http.Client
	// MaxTokens, when set, is sent as num_ctx so Ollama enforces it.
	MaxTokens int
	// Truncate lets Ollama silently cut over-long inputs. When false, inputs
	// over the limit fail with ErrContextLength instead.
	Truncate bool
}

// ErrContextLength means an input exceeded the embedding context length.
var ErrContextLength = errors.New("input exceeds the embedding context length")

func NewOllamaClient(baseURL, model string) *OllamaClient {
	return &OllamaClient{
		BaseURL: baseURL,
		Model:   model,
		HTTP:    &http.Client{Timeout: 2 * time.Minute},
	}
}

type embedOptions struct {
	NumCtx int `json:"num_ctx"`
}

type embedRequest struct {
	Model    string        `json:"model"`
	Input    []string      `json:"input"`
	Truncate bool          `json:"truncate"`
	Options  *embedOptions `json:"options,omitempty"`
}

type embedResponse struct {
	Embeddings [][]float32 `json:"embeddings"`
	Error      string      `json:"error"`
}

// Embed sends all texts in one batch request to /api/embed.
func (c *OllamaClient) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	payload := embedRequest{Model: c.Model, Input: texts, Truncate: c.Truncate}
	if c.MaxTokens > 0 {
		payload.Options = &embedOptions{NumCtx: c.MaxTokens}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/embed", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("calling ollama: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var out embedResponse
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("decoding response (status %d): %w", resp.StatusCode, err)
	}
	if resp.StatusCode != http.StatusOK {
		if strings.Contains(out.Error, "exceeds the context length") {
			return nil, ErrContextLength
		}
		return nil, fmt.Errorf("ollama status %d: %s", resp.StatusCode, out.Error)
	}
	if len(out.Embeddings) != len(texts) {
		return nil, fmt.Errorf("got %d embeddings for %d inputs", len(out.Embeddings), len(texts))
	}
	return out.Embeddings, nil
}

// EmbedAll embeds texts in batches to keep request sizes reasonable.
func EmbedAll(ctx context.Context, e Embedder, texts []string, batch int) ([][]float32, error) {
	all := make([][]float32, 0, len(texts))
	for i := 0; i < len(texts); i += batch {
		vecs, err := e.Embed(ctx, texts[i:min(i+batch, len(texts))])
		if err != nil {
			return nil, err
		}
		all = append(all, vecs...)
	}
	return all, nil
}

// EmbedChunks embeds chunk texts in batches. A batch that overflows the
// context is retried chunk by chunk, and a chunk that still overflows is
// split in half and retried. It returns the (possibly split) chunks with
// their vectors, and how many splits were needed.
func EmbedChunks(ctx context.Context, e Embedder, chunks []Chunk, batch int) ([]Chunk, [][]float32, int, error) {
	var outC []Chunk
	var outV [][]float32
	splits := 0
	for i := 0; i < len(chunks); i += batch {
		group := chunks[i:min(i+batch, len(chunks))]
		texts := make([]string, len(group))
		for j, c := range group {
			texts[j] = c.EmbedText()
		}
		vecs, err := e.Embed(ctx, texts)
		if err == nil {
			outC = append(outC, group...)
			outV = append(outV, vecs...)
			continue
		}
		if !errors.Is(err, ErrContextLength) {
			return nil, nil, 0, err
		}
		for _, c := range group {
			cs, vs, n, err := embedOne(ctx, e, c)
			if err != nil {
				return nil, nil, 0, err
			}
			outC, outV, splits = append(outC, cs...), append(outV, vs...), splits+n
		}
	}
	return outC, outV, splits, nil
}

func embedOne(ctx context.Context, e Embedder, c Chunk) ([]Chunk, [][]float32, int, error) {
	vecs, err := e.Embed(ctx, []string{c.EmbedText()})
	if err == nil {
		return []Chunk{c}, vecs, 0, nil
	}
	if !errors.Is(err, ErrContextLength) {
		return nil, nil, 0, err
	}
	halves := splitChunk(c)
	if len(halves) < 2 {
		return nil, nil, 0, fmt.Errorf("%s:%d-%d cannot be split further: %w", c.File, c.StartLine, c.EndLine, err)
	}
	var outC []Chunk
	var outV [][]float32
	splits := 1
	for _, h := range halves {
		cs, vs, n, err := embedOne(ctx, e, h)
		if err != nil {
			return nil, nil, 0, err
		}
		outC, outV, splits = append(outC, cs...), append(outV, vs...), splits+n
	}
	return outC, outV, splits, nil
}

// splitChunk halves a chunk, keeping line numbers relative to the file.
func splitChunk(c Chunk) []Chunk {
	n := utf8.RuneCountInString(c.Text)
	if n < 2 {
		return nil
	}
	parts := ChunkChars(c.File, c.Text, (n+1)/2, 0)
	for i := range parts {
		parts[i].StartLine += c.StartLine - 1
		parts[i].EndLine += c.StartLine - 1
		parts[i].Symbols = c.Symbols
		parts[i].Section = c.Section
	}
	return parts
}

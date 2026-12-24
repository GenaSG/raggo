package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
	Stream   bool          `json:"stream"`
}

// chatChunk is one line of Ollama's newline-delimited JSON stream.
type chatChunk struct {
	Message chatMessage `json:"message"`
	Done    bool        `json:"done"`
	Error   string      `json:"error"`
}

// Chat streams the model's reply to w as it is generated.
func (c *OllamaClient) Chat(ctx context.Context, model string, msgs []chatMessage, w io.Writer) error {
	body, err := json.Marshal(chatRequest{Model: model, Messages: msgs, Stream: true})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	// Streaming replies can outlast the default client timeout, so rely on ctx.
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		return fmt.Errorf("calling ollama: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<10))
		return fmt.Errorf("ollama status %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}

	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		var ch chatChunk
		if err := json.Unmarshal(sc.Bytes(), &ch); err != nil {
			return fmt.Errorf("decoding stream: %w", err)
		}
		if ch.Error != "" {
			return fmt.Errorf("ollama: %s", ch.Error)
		}
		if _, err := io.WriteString(w, ch.Message.Content); err != nil {
			return err
		}
		if ch.Done {
			break
		}
	}
	return sc.Err()
}

// BuildPrompt assembles the retrieved chunks and the question into chat messages.
func BuildPrompt(question string, hits []Result) []chatMessage {
	var b strings.Builder
	for i, h := range hits {
		fmt.Fprintf(&b, "[%d] %s:%d-%d\n```\n%s\n```\n\n", i+1, h.Chunk.File, h.Chunk.StartLine, h.Chunk.EndLine, h.Chunk.Text)
	}
	//system := "You answer questions about a codebase using only the numbered context snippets provided. " +
	//	"Cite snippets like [1] with file paths. If the context does not contain the answer, say so."
	system := `Answer using the provided context as your source of information.
	Treat the context as source material for reasoning, analysis, and generating new content when requested, not merely as a collection of facts to retrieve.
	Cite relevant snippets like [1], including file paths where available. Distinguish between information explicitly present in the context and your own inferences.
	If the context is insufficient, explain the limitations rather than inventing information.`
	return []chatMessage{
		{Role: "system", Content: system},
		{Role: "user", Content: "Context:\n\n" + b.String() + "Question: " + question},
	}
}

package main

import (
	"strings"
	"testing"
)

func TestAddSections(t *testing.T) {
	text := "# Title\n\nintro\n\n## Functions\n\n#### func [GrabKey](https://x/y\\#L1)\n\n```\n# not a heading\n```\n\ntext\n\n## Other\n\nmore\n"
	chunks := []Chunk{
		{StartLine: 3}, {StartLine: 7}, {StartLine: 10}, {StartLine: 13}, {StartLine: 16},
	}
	addSections(text, chunks)
	want := []string{
		"Title",
		"Title > Functions > func GrabKey",
		"Title > Functions > func GrabKey",
		"Title > Functions > func GrabKey",
		"Title > Other",
	}
	for i, c := range chunks {
		if c.Section != want[i] {
			t.Errorf("chunk %d section = %q, want %q", i, c.Section, want[i])
		}
	}
}

func TestEmbedTextHeader(t *testing.T) {
	c := Chunk{File: "a.go", Section: "API > Conn", Symbols: []string{"GetKeyboardMapping", "grabkeys"}, Text: "body"}
	want := "File: a.go\nSection: API > Conn\nSymbols: GetKeyboardMapping, grabkeys\nbody"
	if got := c.EmbedText(); got != want {
		t.Errorf("EmbedText = %q, want %q", got, strings.TrimSpace(want))
	}
}

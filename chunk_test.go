package main

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestChunkCharsRespectsSizeAndLines(t *testing.T) {
	text := "alpha\nbeta\n\ngamma delta\nepsilon\n"
	chunks := ChunkChars("f.txt", text, 12, 0)
	if len(chunks) < 2 {
		t.Fatalf("expected several chunks, got %+v", chunks)
	}
	var joined strings.Builder
	for _, c := range chunks {
		if utf8.RuneCountInString(c.Text) > 12 {
			t.Errorf("chunk too large: %q", c.Text)
		}
		joined.WriteString(c.Text)
	}
	if joined.String() != text {
		t.Errorf("chunks do not reassemble the text: %q", joined.String())
	}
	if chunks[0].StartLine != 1 || chunks[len(chunks)-1].EndLine != 5 {
		t.Errorf("line range wrong: first %+v last %+v", chunks[0], chunks[len(chunks)-1])
	}
}

func TestChunkCharsOverlap(t *testing.T) {
	text := "aaaa\nbbbb\ncccc\ndddd\neeee\n"
	chunks := ChunkChars("f", text, 10, 5)
	for i := 1; i < len(chunks); i++ {
		prev, cur := chunks[i-1], chunks[i]
		if cur.StartLine > prev.EndLine {
			t.Errorf("chunk %d does not overlap its predecessor: %+v / %+v", i, prev, cur)
		}
		if cur.StartLine <= chunks[i-1].StartLine {
			t.Errorf("no forward progress at chunk %d", i)
		}
	}
}

func TestChunkCharsHardCutKeepsRunes(t *testing.T) {
	text := strings.Repeat("é", 25) // no separators at all
	chunks := ChunkChars("f", text, 10, 0)
	if len(chunks) != 3 {
		t.Fatalf("got %d chunks, want 3", len(chunks))
	}
	for _, c := range chunks {
		if !utf8.ValidString(c.Text) || utf8.RuneCountInString(c.Text) > 10 {
			t.Errorf("bad chunk %q", c.Text)
		}
	}
}

func TestChunkCharsEdgeCases(t *testing.T) {
	if got := ChunkChars("f", "", 10, 0); got != nil {
		t.Errorf("empty: %v", got)
	}
	if got := ChunkChars("f", "  \n\n ", 10, 0); got != nil {
		t.Errorf("whitespace only: %v", got)
	}
	if got := ChunkChars("f", "abc", 10, 10); got != nil {
		t.Errorf("overlap >= size: %v", got)
	}
	if got := ChunkChars("f", "short", 100, 10); len(got) != 1 {
		t.Errorf("short text: %v", got)
	}
}

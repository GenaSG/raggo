package main

import (
	"sort"
	"strings"
)

// Chunk is a contiguous piece of a single file.
type Chunk struct {
	File      string `json:"file"`       // slash-separated, relative to the ingested root
	StartLine int    `json:"start_line"` // 1-based, inclusive
	EndLine   int    `json:"end_line"`   // 1-based, inclusive
	Text      string `json:"text"`
	// Symbols names the definitions this chunk overlaps, so that the tail of a
	// long function still says which function it belongs to.
	Symbols []string `json:"symbols,omitempty"`
	// Section is the Markdown heading path where the chunk starts.
	Section string `json:"section,omitempty"`
}

// EmbedText is what gets embedded and BM25-indexed: the chunk text preceded
// by a header with its file, heading path and symbol names. The header gives
// chunks that don't contain their function's name (continuations) something
// to match.
func (c Chunk) EmbedText() string {
	var b strings.Builder
	b.WriteString("File: " + c.File + "\n")
	if c.Section != "" {
		b.WriteString("Section: " + c.Section + "\n")
	}
	if len(c.Symbols) > 0 {
		b.WriteString("Symbols: " + strings.Join(c.Symbols, ", ") + "\n")
	}
	b.WriteString(c.Text)
	return b.String()
}

type span struct{ start, end int } // rune offsets, end exclusive

// separators are tried in order: paragraphs, lines, words, then a hard cut.
var separators = []string{"\n\n", "\n", " "}

// ChunkChars splits text into chunks of at most size characters, preferring
// paragraph, then line, then word boundaries. Consecutive chunks share about
// overlap characters of trailing context.
func ChunkChars(file, text string, size, overlap int) []Chunk {
	if size <= 0 || overlap < 0 || overlap >= size {
		return nil
	}
	rs := []rune(text)
	leaves := splitLeaves(rs, 0, len(rs), size, separators)

	var newlines []int
	for i, r := range rs {
		if r == '\n' {
			newlines = append(newlines, i)
		}
	}
	lineAt := func(off int) int { return 1 + sort.SearchInts(newlines, off) }

	var chunks []Chunk
	for _, sp := range mergeLeaves(leaves, size, overlap) {
		body := string(rs[sp.start:sp.end])
		if strings.TrimSpace(body) == "" {
			continue
		}
		chunks = append(chunks, Chunk{
			File:      file,
			StartLine: lineAt(sp.start),
			EndLine:   lineAt(sp.end - 1),
			Text:      body,
		})
	}
	return chunks
}

// splitLeaves recursively breaks rs[s:e] into spans of at most size runes.
func splitLeaves(rs []rune, s, e, size int, seps []string) []span {
	if e-s <= size {
		return []span{{s, e}}
	}
	if len(seps) == 0 {
		var out []span
		for i := s; i < e; i += size {
			out = append(out, span{i, min(i+size, e)})
		}
		return out
	}
	pieces := splitAfter(rs, s, e, []rune(seps[0]))
	if len(pieces) == 1 {
		return splitLeaves(rs, s, e, size, seps[1:])
	}
	var out []span
	for _, p := range pieces {
		out = append(out, splitLeaves(rs, p.start, p.end, size, seps[1:])...)
	}
	return out
}

// splitAfter cuts rs[s:e] after every occurrence of sep, keeping sep with the
// piece that precedes it.
func splitAfter(rs []rune, s, e int, sep []rune) []span {
	var out []span
	start := s
	for i := s; i+len(sep) <= e; {
		if runesEqual(rs[i:i+len(sep)], sep) {
			i += len(sep)
			out = append(out, span{start, i})
			start = i
			continue
		}
		i++
	}
	if start < e {
		out = append(out, span{start, e})
	}
	return out
}

func runesEqual(a, b []rune) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// mergeLeaves greedily packs consecutive leaves into chunks of at most size,
// starting each new chunk with trailing leaves of the previous one (up to
// overlap characters) while still leaving room for the next new leaf.
func mergeLeaves(leaves []span, size, overlap int) []span {
	var out []span
	for i := 0; i < len(leaves); {
		start := leaves[i].start
		j := i
		for j < len(leaves) && leaves[j].end-start <= size {
			j++
		}
		out = append(out, span{start, leaves[j-1].end})
		if j == len(leaves) {
			break
		}
		next := j
		for next > i+1 &&
			leaves[j-1].end-leaves[next-1].start <= overlap &&
			leaves[j].end-leaves[next-1].start <= size {
			next--
		}
		i = next
	}
	return out
}

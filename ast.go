package main

import (
	"errors"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/gomantics/chunkx"
	"github.com/gomantics/chunkx/languages"
)

// errNoAST means the file could not be chunked by syntax tree.
var errNoAST = errors.New("no usable syntax tree")

// runeCounter makes chunkx measure size in characters. Its default counter
// counts whitespace-separated words, which badly undersizes code.
type runeCounter struct{}

func (runeCounter) CountTokens(text string) (int, error) {
	return utf8.RuneCountInString(text), nil
}

var astChunker = chunkx.NewChunker()

// astLanguage returns the tree-sitter language for path, if there is one.
func astLanguage(path string) (languages.LanguageName, bool) {
	base := filepath.Base(path)
	// ".h" is claimed by both C and C++ and chunkx picks one at random.
	if strings.EqualFold(filepath.Ext(base), ".h") {
		return languages.C, true
	}
	cfg, _ := languages.DetectLanguage(base)
	return cfg.Name, cfg.GetParser != nil
}

// ChunkAST splits text along top-level syntax nodes into chunks of at most
// about size characters. Each definition gets a chunk of its own (with its
// leading comment), so a chunk describes one function instead of pieces of
// several; only runs of tiny units (includes, macros, prototypes) are packed
// together. A definition larger than size is split by splitNode. It returns
// errNoAST if parsing failed.
func ChunkAST(file, text string, lang languages.LanguageName, size int) ([]Chunk, error) {
	syms, units := analyzeFile(text, lang)
	if len(units) == 0 {
		return splitNode(file, text, lang, size, nil)
	}
	newlines := newlineOffsets(text)
	lineAt := func(b int) int { return 1 + sort.SearchInts(newlines, b) }
	small := size / 4

	var out []Chunk
	var group *unit // run of tiny units being packed
	emit := func(u unit, names []string) {
		start, end := trimSpan(text, u)
		if start >= end {
			return
		}
		out = append(out, Chunk{File: file, StartLine: lineAt(start), EndLine: lineAt(end - 1), Text: text[start:end], Symbols: names})
	}
	flushGroup := func() {
		if group != nil {
			start, end := trimSpan(text, *group)
			emit(*group, symbolsIn(syms, start, end))
			group = nil
		}
	}
	for _, u := range units {
		start, end := trimSpan(text, u)
		n := utf8.RuneCountInString(text[start:end])
		switch {
		case n > size:
			flushGroup()
			names := symbolsIn(syms, start, end)
			pieces, err := splitNode(file, text[start:end], lang, size, nil)
			if err != nil {
				pieces = ChunkChars(file, text[start:end], size, 0)
			}
			for _, p := range pieces {
				p.StartLine += lineAt(start) - 1
				p.EndLine += lineAt(start) - 1
				p.Symbols = names
				out = append(out, p)
			}
		case n < small:
			if group != nil && utf8.RuneCountInString(text[group.start:u.end]) <= size {
				group.end = u.end
			} else {
				flushGroup()
				g := u
				group = &g
			}
		default:
			flushGroup()
			emit(u, symbolsIn(syms, start, end))
		}
	}
	flushGroup()
	if len(out) == 0 {
		return nil, errNoAST
	}
	return out, nil
}

// trimSpan shrinks a unit to exclude leading and trailing whitespace.
func trimSpan(text string, u unit) (int, int) {
	s, e := u.start, u.end
	for s < e && strings.ContainsRune(" \t\r\n", rune(text[s])) {
		s++
	}
	for e > s && strings.ContainsRune(" \t\r\n", rune(text[e-1])) {
		e--
	}
	return s, e
}

func newlineOffsets(text string) []int {
	var out []int
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			out = append(out, i)
		}
	}
	return out
}

// splitNode splits text with chunkx, which groups syntax nodes up to size and
// recurses into the ones that are too big. It is used for definitions that
// do not fit in one chunk. Line numbers are relative to text.
func splitNode(file, text string, lang languages.LanguageName, size int, syms []symbol) ([]Chunk, error) {
	parts, err := astChunker.Chunk(text,
		chunkx.WithLanguage(lang),
		chunkx.WithMaxSize(size),
		chunkx.WithTokenCounter(runeCounter{}))
	if err != nil {
		return nil, err
	}
	kept := parts[:0]
	for _, p := range parts {
		if len(p.NodeTypes) == 1 && p.NodeTypes[0] == "generic" {
			return nil, errNoAST
		}
		if p.StartByte < 0 || p.EndByte > len(text) || p.StartByte >= p.EndByte {
			return nil, errNoAST
		}
		if strings.TrimSpace(p.Content) != "" {
			kept = append(kept, p)
		}
	}
	return mergeParts(file, text, kept, size, syms), nil
}

// mergeParts joins adjacent parts while they fit in size. chunkx flushes its
// groups at every level of recursion, so an oversized function leaves its
// signature alone in a tiny chunk, cut off from the body. A small leading part
// is also merged when that overshoots size by up to 50%; the embedder splits
// anything that really exceeds the token limit.
func mergeParts(file, text string, parts []chunkx.Chunk, size int, syms []symbol) []Chunk {
	var out []Chunk
	var cur chunkx.Chunk
	have := false
	flush := func() {
		if have {
			out = append(out, Chunk{File: file, StartLine: cur.StartLine, EndLine: cur.EndLine, Text: text[cur.StartByte:cur.EndByte],
				Symbols: symbolsIn(syms, cur.StartByte, cur.EndByte)})
		}
	}
	for _, p := range parts {
		if have {
			curLen := utf8.RuneCountInString(text[cur.StartByte:cur.EndByte])
			joined := utf8.RuneCountInString(text[cur.StartByte:p.EndByte])
			if joined <= size || (curLen < size/4 && joined <= size*3/2) {
				cur.EndByte, cur.EndLine = p.EndByte, p.EndLine
				continue
			}
			flush()
		}
		cur, have = p, true
	}
	flush()
	return out
}

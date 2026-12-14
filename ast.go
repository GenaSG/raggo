package main

import (
	"errors"
	"path/filepath"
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

// ChunkAST splits text along syntax tree boundaries into chunks of at most
// about size characters. A node that fits is kept whole, otherwise its children
// are grouped or split recursively. It returns errNoAST if parsing failed and
// chunkx fell back to its generic line-based splitter.
func ChunkAST(file, text string, lang languages.LanguageName, size int) ([]Chunk, error) {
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
	return mergeParts(file, text, kept, size), nil
}

// mergeParts joins adjacent parts while they fit in size. chunkx flushes its
// groups at every level of recursion, so an oversized function leaves its
// signature alone in a tiny chunk, cut off from the body. A small leading part
// is also merged when that overshoots size by up to 50%; the embedder splits
// anything that really exceeds the token limit.
func mergeParts(file, text string, parts []chunkx.Chunk, size int) []Chunk {
	var out []Chunk
	var cur chunkx.Chunk
	have := false
	flush := func() {
		if have {
			out = append(out, Chunk{File: file, StartLine: cur.StartLine, EndLine: cur.EndLine, Text: text[cur.StartByte:cur.EndByte]})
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

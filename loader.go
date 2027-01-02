package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"unicode/utf8"

	ignore "github.com/sabhiram/go-gitignore"
)

const ignoreFileName = ".raggoignore"

// binarySniffLen is how many leading bytes are inspected to detect binary files.
const binarySniffLen = 8000

// LoadStats describes what the walk did, so ingest can report it.
type LoadStats struct {
	Files         int
	Ignored       int            // matched .raggoignore
	Binary        int            // looked like binary data
	HasIgnoreFile bool           // whether <root>/.raggoignore existed
	ByStrategy    map[string]int // files chunked per strategy
	ASTFallbacks  map[string]int // files the ast strategy could not handle, by extension
	FallbackFiles []string       // the same files as "path: reason"
}

// LoadChunks walks root and chunks every non-binary file that isn't excluded
// by .git, .raggo or the patterns in <root>/.raggoignore (gitignore syntax).
// Each file is chunked by the first matching rule in cfg. onFile, if not nil,
// is called after each chunked file with the number of files done so far.
func LoadChunks(root string, cfg *Config, onFile func(done int)) ([]Chunk, LoadStats, error) {
	stats := LoadStats{ByStrategy: map[string]int{}, ASTFallbacks: map[string]int{}}
	var matcher *ignore.GitIgnore
	m, err := ignore.CompileIgnoreFile(filepath.Join(root, ignoreFileName))
	switch {
	case err == nil:
		matcher, stats.HasIgnoreFile = m, true
	case !errors.Is(err, os.ErrNotExist):
		return nil, stats, err
	}

	var chunks []Chunk
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == dataDirName || d.Name() == ".git") {
			return filepath.SkipDir
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if rel == evalFileName || rel == configFileName || rel == ignoreFileName {
			return nil // raggo's own files: the eval's questions would match themselves, the rest is noise
		}
		if matcher != nil {
			// The trailing slash lets "dir/" patterns match directories.
			match := rel
			if d.IsDir() {
				match += "/"
			}
			if matcher.MatchesPath(match) {
				stats.Ignored++
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if isBinary(data) {
			stats.Binary++
			return nil
		}
		stats.Files++
		fileChunks := chunkFile(rel, string(data), cfg.RuleFor(rel), &stats)
		if isMarkdown(rel) {
			addSections(string(data), fileChunks)
		}
		chunks = append(chunks, fileChunks...)
		if onFile != nil {
			onFile(stats.Files)
		}
		return nil
	})
	return chunks, stats, err
}

// chunkFile applies the rule's strategy. Files that the ast strategy cannot
// handle (no grammar, or parsing failed) fall back to the default text rule
// and are counted by extension.
func chunkFile(rel, text string, rule *ChunkRule, stats *LoadStats) []Chunk {
	if rule.Strategy == StrategyAST {
		reason := "no grammar for this file type"
		if lang, ok := astLanguage(rel); ok {
			chunks, err := ChunkAST(rel, text, lang, rule.Size)
			if err == nil {
				stats.ByStrategy[StrategyAST]++
				return chunks
			}
			reason = err.Error()
		}
		stats.ASTFallbacks[fileExt(rel)]++
		stats.FallbackFiles = append(stats.FallbackFiles, rel+": "+reason)
		rule = defaultRule()
	}
	stats.ByStrategy[rule.Strategy]++
	return ChunkChars(rel, text, rule.Size, rule.Overlap)
}

func fileExt(rel string) string {
	if ext := filepath.Ext(rel); ext != "" {
		return ext
	}
	return filepath.Base(rel)
}

// isBinary reports whether data looks like binary: a NUL byte or invalid
// UTF-8 within the first binarySniffLen bytes.
func isBinary(data []byte) bool {
	sample := data
	truncated := len(sample) > binarySniffLen
	if truncated {
		sample = sample[:binarySniffLen]
	}
	if bytes.IndexByte(sample, 0) >= 0 {
		return true
	}
	if truncated {
		// The cut may split a multi-byte rune; drop up to 3 trailing bytes.
		for i := 0; i < utf8.UTFMax-1 && len(sample) > 0 && !utf8.Valid(sample); i++ {
			sample = sample[:len(sample)-1]
		}
	}
	return !utf8.Valid(sample)
}

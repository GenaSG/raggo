package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const sampleConfig = `# raggo configuration. Every key is optional; the values shown are the defaults
# unless marked otherwise. Unknown keys are errors.

embedding:
  model: embeddinggemma:300m   # changing it requires re-running ingest
  max_tokens: 512              # context limit of the embedding model

# Chunking rules; the first rule whose patterns match a file wins.
# Files matching no rule are split as text (800 characters, 100 overlap).
chunking:
  - strategy: ast              # one chunk per function/type (tree-sitter)
    size: 1200                 # maximum characters per chunk
    match: ["**/*.go", "**/*.c", "**/*.h"]
  - strategy: text             # split by paragraph, line, word
    size: 800
    overlap: 100               # characters shared by neighbouring chunks
    match: ["**/*.md"]

server:
  url: http://localhost:11434  # Ollama API

chat:
  model: gemma3:latest
  # system_prompt: |
  #   Answer using the provided context. Cite snippets like [1].

retrieval:
  top_k: 5                     # chunks sent to the chat model
  mode: auto                   # auto, vector or hybrid; auto uses keyword search
                               # when the question has 'quoted' terms or identifiers
`

const sampleIgnore = `# raggo ignore file (gitignore syntax). Matching files are not indexed.
# .git/, .raggo/ and binary files are always skipped.

# dependencies and vendored code
node_modules/
vendor/
third_party/

# build output
build/
dist/
target/
bin/
*.o
*.a
*.so
*.min.js

# lockfiles and generated files
*.lock
package-lock.json
go.sum
*.pb.go

# tests and fixtures (remove these lines if you want to query them)
# *_test.go
# tests/
`

// initCommand writes sample config and ignore files into dir. Existing files
// are never overwritten.
func initCommand(dir string) error {
	if info, err := os.Stat(dir); err != nil {
		return err
	} else if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	for _, f := range []struct{ name, content string }{
		{configFileName, sampleConfig},
		{ignoreFileName, sampleIgnore},
	} {
		path := filepath.Join(dir, f.name)
		err := writeNew(path, f.content)
		switch {
		case errors.Is(err, os.ErrExist):
			fmt.Printf("skipped %s (already exists)\n", path)
		case err != nil:
			return err
		default:
			fmt.Printf("created %s\n", path)
		}
	}
	return nil
}

func writeNew(path, content string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(content); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

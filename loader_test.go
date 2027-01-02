package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func chunkedFiles(chunks []Chunk, root string) []string {
	var files []string
	for _, c := range chunks {
		rel := c.File
		if !slices.Contains(files, rel) {
			files = append(files, rel)
		}
	}
	slices.Sort(files)
	return files
}

func TestLoadChunksWithoutIgnoreFile(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.txt"), []byte("hello\n"))
	writeFile(t, filepath.Join(root, "Makefile"), []byte("all:\n"))
	writeFile(t, filepath.Join(root, "img.bin"), []byte{0x89, 'P', 0, 1, 2})
	writeFile(t, filepath.Join(root, ".git", "config"), []byte("x\n"))
	writeFile(t, filepath.Join(root, ".raggo", "index.json"), []byte("{}\n"))

	cfg, _, _ := LoadConfig(root)
	var last int
	chunks, stats, err := LoadChunks(root, &cfg, func(done int) { last = done })
	if err != nil {
		t.Fatal(err)
	}
	if last != stats.Files {
		t.Errorf("progress reported %d files, stats say %d", last, stats.Files)
	}
	if got := chunkedFiles(chunks, root); !slices.Equal(got, []string{"Makefile", "a.txt"}) {
		t.Fatalf("files = %v", got)
	}
	if stats.HasIgnoreFile || stats.Binary != 1 || stats.Files != 2 {
		t.Fatalf("stats = %+v", stats)
	}
}

func TestLoadChunksHonoursRaggoignore(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, ".raggoignore"), []byte("*.lock\nbuild/\n!build/keep.txt\n"))
	writeFile(t, filepath.Join(root, configFileName), []byte("chunking: []\n"))
	writeFile(t, filepath.Join(root, "a.go"), []byte("package a\n"))
	writeFile(t, filepath.Join(root, "x.lock"), []byte("lock\n"))
	writeFile(t, filepath.Join(root, "build", "out.txt"), []byte("out\n"))
	writeFile(t, filepath.Join(root, "sub", "y.lock"), []byte("lock\n"))

	cfg, _, _ := LoadConfig(root)
	chunks, stats, err := LoadChunks(root, &cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := chunkedFiles(chunks, root)
	// raggo's own config and ignore files are never ingested.
	if !slices.Equal(got, []string{"a.go"}) {
		t.Fatalf("files = %v", got)
	}
	if !stats.HasIgnoreFile || stats.Ignored != 3 {
		t.Fatalf("stats = %+v", stats)
	}
}

func TestIsBinary(t *testing.T) {
	if isBinary([]byte("héllo wörld\n")) {
		t.Error("utf-8 text flagged as binary")
	}
	if !isBinary([]byte{'a', 0, 'b'}) {
		t.Error("NUL byte not flagged")
	}
	if !isBinary([]byte{0xff, 0xfe, 'a'}) {
		t.Error("invalid utf-8 not flagged")
	}
	// A multi-byte rune split at the sniff boundary must not count as binary.
	long := make([]byte, 0, binarySniffLen+4)
	for len(long) < binarySniffLen-1 {
		long = append(long, 'a')
	}
	long = append(long, []byte("é and more text")...)
	if isBinary(long) {
		t.Error("rune split at sniff boundary flagged as binary")
	}
}

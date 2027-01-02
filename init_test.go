package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInitCommand(t *testing.T) {
	dir := t.TempDir()
	if err := initCommand(dir); err != nil {
		t.Fatal(err)
	}
	cfg, found, err := LoadConfig(dir)
	if err != nil || !found {
		t.Fatalf("sample config must load: found=%v err=%v", found, err)
	}
	if cfg.Retrieval.Mode != defaultMode || len(cfg.Chunking) != 2 {
		t.Fatalf("cfg = %+v", cfg)
	}
	if _, stats, err := LoadChunks(dir, &cfg, nil); err != nil || !stats.HasIgnoreFile {
		t.Fatalf("sample ignore must load: %+v %v", stats, err)
	}

	// A second run keeps user edits.
	path := filepath.Join(dir, ignoreFileName)
	if err := os.WriteFile(path, []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := initCommand(dir); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != "mine\n" {
		t.Fatalf("existing file overwritten: %q", got)
	}
}

func TestInitCommandMissingDir(t *testing.T) {
	if err := initCommand(filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Fatal("expected error for a missing directory")
	}
}

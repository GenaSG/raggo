package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/gomantics/chunkx/languages"
)

func TestFileSymbolsC(t *testing.T) {
	src := "#define MAX 3\nstatic int count;\nvoid\nmanage(Window w)\n{\n\treturn;\n}\n"
	var names []string
	for _, s := range fileSymbols(src, languages.C) {
		names = append(names, s.name)
	}
	want := []string{"MAX", "count", "manage"}
	if !reflect.DeepEqual(names, want) {
		t.Errorf("symbols = %v, want %v", names, want)
	}
}

func TestFileSymbolsGo(t *testing.T) {
	src := "package p\n\ntype Conn struct{}\n\nfunc (c *Conn) Close() {}\n\nfunc New() *Conn { return nil }\n"
	var names []string
	for _, s := range fileSymbols(src, languages.Go) {
		names = append(names, s.name)
	}
	want := []string{"Conn", "Close", "New"}
	if !reflect.DeepEqual(names, want) {
		t.Errorf("symbols = %v, want %v", names, want)
	}
}

// A long function is split into several chunks; every one of them must name
// the function, including the tail that no longer contains its signature.
func TestChunkASTSymbolsOnContinuation(t *testing.T) {
	body := strings.Repeat("\tdo_something(1);\n", 40)
	src := "void\nbig(void)\n{\n" + body + "}\n"
	chunks, err := ChunkAST("a.c", src, languages.C, 200)
	if err != nil || len(chunks) < 2 {
		t.Fatalf("chunks = %d, err = %v; want a split", len(chunks), err)
	}
	for i, c := range chunks {
		if !reflect.DeepEqual(c.Symbols, []string{"big"}) {
			t.Errorf("chunk %d symbols = %v, want [big]", i, c.Symbols)
		}
	}
	if !strings.Contains(chunks[1].EmbedText(), "Symbols: big\n") {
		t.Errorf("EmbedText lacks symbols header: %q", chunks[1].EmbedText())
	}
}

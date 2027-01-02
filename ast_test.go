package main

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/gomantics/chunkx/languages"
)

const cSample = `#include <stdio.h>

/* adds two numbers */
int add(int a, int b) {
	return a + b;
}

int mul(int a, int b) {
	int r = 0;
	for (int i = 0; i < b; i++) {
		r += a;
	}
	return r;
}
`

func TestChunkASTKeepsFunctionsWhole(t *testing.T) {
	chunks, err := ChunkAST("m.c", cSample, languages.C, 140)
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) < 2 {
		t.Fatalf("expected several chunks, got %+v", chunks)
	}
	for _, c := range chunks {
		if utf8.RuneCountInString(c.Text) > 140 {
			t.Errorf("chunk over the size limit: %q", c.Text)
		}
		// A function body must not be cut: braces stay balanced.
		if strings.Count(c.Text, "{") != strings.Count(c.Text, "}") {
			t.Errorf("function split mid-body: %q", c.Text)
		}
	}
	// Line numbers are 1-based and point at the right text.
	lines := strings.Split(cSample, "\n")
	for _, c := range chunks {
		first := strings.Split(c.Text, "\n")[0]
		if lines[c.StartLine-1] != first {
			t.Errorf("start line %d is %q, chunk starts with %q", c.StartLine, lines[c.StartLine-1], first)
		}
	}
}

func TestChunkASTOversizedFunctionIsSplit(t *testing.T) {
	var b strings.Builder
	b.WriteString("void big(void) {\n")
	for i := 0; i < 60; i++ {
		b.WriteString("\tdo_something_with_a_long_name(1, 2, 3);\n")
	}
	b.WriteString("}\n")
	chunks, err := ChunkAST("big.c", b.String(), languages.C, 300)
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) < 5 {
		t.Fatalf("expected the function to be split, got %d chunks", len(chunks))
	}
}

func TestChunkASTDoesNotStrandSignatures(t *testing.T) {
	var b strings.Builder
	b.WriteString("static int big(const char *name, int count)\n{\n")
	for i := 0; i < 40; i++ {
		b.WriteString("\tdo_something_with_a_long_name(1, 2, 3);\n")
	}
	b.WriteString("}\n")
	src := b.String()

	chunks, err := ChunkAST("big.c", src, languages.C, 300)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range chunks {
		if utf8.RuneCountInString(c.Text) < 75 {
			t.Errorf("tiny chunk left behind: %q", c.Text)
		}
		if !strings.Contains(src, c.Text) {
			t.Errorf("chunk text is not a slice of the source: %q", c.Text)
		}
	}
	if first := chunks[0].Text; !strings.Contains(first, "do_something") {
		t.Errorf("signature separated from its body: %q", first)
	}
}

func TestChunkASTOneDefinitionPerChunk(t *testing.T) {
	src := "#include <a.h>\n#include <b.h>\n\n/* adds */\nint add(int a, int b)\n{\n\treturn a + b;\n}\n\n/* subtracts */\nint sub(int a, int b)\n{\n\treturn a - b;\n}\n"
	chunks, err := ChunkAST("m.c", src, languages.C, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(chunks) != 3 {
		t.Fatalf("got %d chunks, want includes + add + sub: %+v", len(chunks), chunks)
	}
	if !strings.HasPrefix(chunks[0].Text, "#include <a.h>") || !strings.Contains(chunks[0].Text, "<b.h>") {
		t.Errorf("includes not grouped: %q", chunks[0].Text)
	}
	for i, want := range []struct{ prefix, sym string }{{"/* adds */", "add"}, {"/* subtracts */", "sub"}} {
		c := chunks[i+1]
		if !strings.HasPrefix(c.Text, want.prefix) || len(c.Symbols) != 1 || c.Symbols[0] != want.sym {
			t.Errorf("chunk %d = %q symbols %v, want comment + %s alone", i+1, c.Text, c.Symbols, want.sym)
		}
	}
	lines := strings.Split(src, "\n")
	for _, c := range chunks {
		if first := strings.Split(c.Text, "\n")[0]; lines[c.StartLine-1] != first {
			t.Errorf("start line %d is %q, chunk starts with %q", c.StartLine, lines[c.StartLine-1], first)
		}
	}
}

func TestAstLanguage(t *testing.T) {
	for _, tc := range []struct {
		path string
		want languages.LanguageName
		ok   bool
	}{
		{"pkg/a.go", languages.Go, true},
		{"x/y.c", languages.C, true},
		{"x/y.h", languages.C, true}, // deterministic, not C++
		{"dir.with.dots/Program.cs", languages.CSharp, true},
		{"notes.txt", languages.Generic, false},
		{"Makefile", languages.Generic, false},
	} {
		for i := 0; i < 20; i++ { // map order is random, so repeat
			got, ok := astLanguage(tc.path)
			if got != tc.want || ok != tc.ok {
				t.Fatalf("%s: got (%s, %v), want (%s, %v)", tc.path, got, ok, tc.want, tc.ok)
			}
		}
	}
}

func TestChunkFileASTFallbackIsCounted(t *testing.T) {
	stats := &LoadStats{ByStrategy: map[string]int{}, ASTFallbacks: map[string]int{}}
	rule := &ChunkRule{Strategy: StrategyAST, Size: 1200}

	if got := chunkFile("a.go", "package a\n\nfunc A() {}\n", rule, stats); len(got) == 0 {
		t.Fatal("no chunks for go file")
	}
	if got := chunkFile("notes.txt", "just some notes\n", rule, stats); len(got) == 0 {
		t.Fatal("no fallback chunks for txt file")
	}
	if stats.ByStrategy[StrategyAST] != 1 || stats.ByStrategy[StrategyText] != 1 || stats.ASTFallbacks[".txt"] != 1 {
		t.Fatalf("stats = %+v", stats)
	}
}

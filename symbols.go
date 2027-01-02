package main

import (
	"context"
	"strings"

	"github.com/gomantics/chunkx/languages"
	sitter "github.com/smacker/go-tree-sitter"
)

// symbol is a named definition and its byte range in the file.
type symbol struct {
	name       string
	start, end int
}

// maxChunkSymbols caps how many names are listed in one chunk's header.
const maxChunkSymbols = 8

// unit is a top-level syntax node (a function, type, declaration group, ...)
// together with the comments and blank lines in front of it. Units tile the
// file from the first byte to the last.
type unit struct{ start, end int }

// fileSymbols returns the named definitions of a file (functions, types,
// macros, methods, ...) in source order, or nil if it cannot be parsed.
func fileSymbols(text string, lang languages.LanguageName) []symbol {
	syms, _ := analyzeFile(text, lang)
	return syms
}

// analyzeFile parses text once and returns its symbols and top-level units.
// Comment nodes are not units of their own: they belong to the unit that
// follows, so a doc comment stays with its function.
func analyzeFile(text string, lang languages.LanguageName) ([]symbol, []unit) {
	cfg, ok := languages.GetLanguageConfig(lang)
	if !ok || cfg.GetParser == nil {
		return nil, nil
	}
	parser := sitter.NewParser()
	defer parser.Close()
	parser.SetLanguage(cfg.GetParser())
	src := []byte(text)
	tree, err := parser.ParseCtx(context.Background(), nil, src)
	if err != nil || tree == nil {
		return nil, nil
	}
	defer tree.Close()
	root := tree.RootNode()
	var syms []symbol
	collectSymbols(root, src, &syms)

	var units []unit
	prevEnd := 0
	for i := 0; i < int(root.NamedChildCount()); i++ {
		c := root.NamedChild(i)
		if strings.Contains(c.Type(), "comment") {
			continue
		}
		units = append(units, unit{prevEnd, int(c.EndByte())})
		prevEnd = int(c.EndByte())
	}
	if len(units) > 0 {
		units[len(units)-1].end = len(text)
	}
	return syms, units
}

// collectSymbols walks down through unnamed wrappers (for example a Go
// type_declaration around its type_spec) and records every node that has a
// name. Class-like nodes are also searched for their members.
func collectSymbols(n *sitter.Node, src []byte, out *[]symbol) {
	for i := 0; i < int(n.NamedChildCount()); i++ {
		c := n.NamedChild(i)
		name := nodeName(c, src)
		if name == "" {
			collectSymbols(c, src, out)
			continue
		}
		*out = append(*out, symbol{name, int(c.StartByte()), int(c.EndByte())})
		if isContainer(c.Type()) {
			collectSymbols(c, src, out)
		}
	}
}

func isContainer(nodeType string) bool {
	for _, k := range []string{"class", "impl", "trait", "interface", "module", "namespace"} {
		if strings.Contains(nodeType, k) {
			return true
		}
	}
	return false
}

// nodeName returns the identifier a definition node declares. It uses the
// "name" field, or follows C-style "declarator" fields down to an identifier.
func nodeName(n *sitter.Node, src []byte) string {
	if nm := n.ChildByFieldName("name"); nm != nil {
		return nm.Content(src)
	}
	for d := n.ChildByFieldName("declarator"); d != nil; d = d.ChildByFieldName("declarator") {
		switch d.Type() {
		case "identifier", "field_identifier", "type_identifier":
			return d.Content(src)
		}
	}
	return ""
}

// symbolsIn lists the names of symbols that overlap the byte range.
func symbolsIn(syms []symbol, start, end int) []string {
	var names []string
	seen := map[string]bool{}
	for _, s := range syms {
		if s.start < end && s.end > start && !seen[s.name] {
			seen[s.name] = true
			names = append(names, s.name)
			if len(names) == maxChunkSymbols {
				break
			}
		}
	}
	return names
}

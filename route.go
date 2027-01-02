package main

import (
	"strings"
	"unicode"
)

// quotedTerms returns the 'single quoted' phrases in a query. A quote opens
// only at the start or after whitespace/an opening bracket, and closes only
// before whitespace, punctuation or the end, so apostrophes in "what's" or
// "function's" are left alone.
func quotedTerms(q string) []string {
	rs := []rune(q)
	var out []string
	for i := 0; i < len(rs); i++ {
		if rs[i] != '\'' || (i > 0 && !unicode.IsSpace(rs[i-1]) && !strings.ContainsRune("([{", rs[i-1])) {
			continue
		}
		for j := i + 1; j < len(rs); j++ {
			if rs[j] == '\'' && (j+1 == len(rs) || !(unicode.IsLetter(rs[j+1]) || unicode.IsDigit(rs[j+1]))) {
				if t := strings.TrimSpace(string(rs[i+1 : j])); t != "" {
					out = append(out, t)
				}
				i = j
				break
			}
		}
	}
	return out
}

// identifierTerms returns words in q that look like code identifiers:
// snake_case, camelCase/PascalCase, or a call such as foo().
func identifierTerms(q string) []string {
	var out []string
	for _, w := range strings.Fields(q) {
		call := strings.Contains(w, "()")
		w = strings.Trim(w, ".,;:?!\"'()[]{}`")
		if w == "" {
			continue
		}
		rs := []rune(w)
		camel := false
		for i := 1; i < len(rs); i++ {
			if unicode.IsLower(rs[i-1]) && unicode.IsUpper(rs[i]) {
				camel = true
			}
		}
		if call || camel || strings.ContainsRune(w, '_') {
			out = append(out, w)
		}
	}
	return out
}

// route decides how to search for a query in auto mode: the text BM25 should
// see, and whether to use keyword search at all. Quoted terms win; otherwise
// identifier-shaped words trigger it; otherwise the search is vector only.
func route(q string) (bm25Query string, hybrid bool) {
	if t := quotedTerms(q); len(t) > 0 {
		return strings.Join(t, " "), true
	}
	if t := identifierTerms(q); len(t) > 0 {
		return strings.Join(t, " "), true
	}
	return "", false
}

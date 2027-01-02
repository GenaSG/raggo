package main

import (
	"math"
	"sort"
	"strings"
	"unicode"
)

const (
	bm25K1 = 1.2
	bm25B  = 0.75
	// rrfK damps the influence of top ranks when fusing rankings (Reciprocal Rank Fusion).
	rrfK = 60
)

var stopWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`a an and are as at be by can do does for from how i in is it of on or that the this to what when where which who why with`) {
		stopWords[w] = true
	}
}

// tokenize lowercases text into search terms. Identifiers are kept whole and
// also split at underscores and camelCase boundaries, so "cJSON_GetErrorPtr"
// matches "cjson_geterrorptr" as well as "get", "error" and "ptr".
func tokenize(s string) []string {
	var out []string
	add := func(t string) {
		if len(t) >= 2 && !stopWords[t] {
			out = append(out, t)
		}
	}
	isWord := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }
	for _, run := range strings.FieldsFunc(s, func(r rune) bool { return !isWord(r) }) {
		whole := strings.ToLower(run)
		parts := splitIdentifier(run)
		if len(parts) == 1 && parts[0] == whole {
			add(whole)
			continue
		}
		add(whole)
		for _, p := range parts {
			if p != whole {
				add(p)
			}
		}
	}
	return out
}

// splitIdentifier splits at '_' and at lower-to-upper or letter-to-digit transitions.
func splitIdentifier(id string) []string {
	var parts []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			parts = append(parts, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	rs := []rune(id)
	for i, r := range rs {
		if r == '_' {
			flush()
			continue
		}
		if i > 0 && len(cur) > 0 {
			prev := rs[i-1]
			if (unicode.IsLower(prev) && unicode.IsUpper(r)) ||
				(unicode.IsUpper(prev) && unicode.IsUpper(r) && i+1 < len(rs) && unicode.IsLower(rs[i+1])) ||
				(unicode.IsLetter(prev) != unicode.IsLetter(r) && prev != '_') {
				flush()
			}
		}
		cur = append(cur, r)
	}
	flush()
	return parts
}

// BM25 scores chunks against a query by term frequency, weighted by how rare
// each term is across the corpus.
type BM25 struct {
	tf     []map[string]int
	length []int
	df     map[string]int
	avgLen float64
}

// NewBM25 indexes each chunk's file path and text.
func NewBM25(chunks []Chunk) *BM25 {
	b := &BM25{tf: make([]map[string]int, len(chunks)), length: make([]int, len(chunks)), df: map[string]int{}}
	total := 0
	for i, c := range chunks {
		terms := tokenize(c.EmbedText())
		tf := map[string]int{}
		for _, t := range terms {
			tf[t]++
		}
		for t := range tf {
			b.df[t]++
		}
		b.tf[i], b.length[i] = tf, len(terms)
		total += len(terms)
	}
	if len(chunks) > 0 {
		b.avgLen = float64(total) / float64(len(chunks))
	}
	return b
}

// Scores returns one BM25 score per chunk, in chunk order.
func (b *BM25) Scores(query string) []float64 {
	scores := make([]float64, len(b.tf))
	n := float64(len(b.tf))
	seen := map[string]bool{}
	for _, t := range tokenize(query) {
		if seen[t] {
			continue
		}
		seen[t] = true
		df := float64(b.df[t])
		if df == 0 {
			continue
		}
		idf := math.Log(1 + (n-df+0.5)/(df+0.5))
		for i, tf := range b.tf {
			f := float64(tf[t])
			if f == 0 {
				continue
			}
			norm := 1 - bm25B + bm25B*float64(b.length[i])/b.avgLen
			scores[i] += idf * f * (bm25K1 + 1) / (f + bm25K1*norm)
		}
	}
	return scores
}

// Searcher runs vector or hybrid (vector + BM25) search over a store.
type Searcher struct {
	store *Store
	bm25  *BM25
}

func NewSearcher(s *Store) *Searcher {
	chunks := make([]Chunk, len(s.Entries))
	for i, e := range s.Entries {
		chunks[i] = e.Chunk
	}
	return &Searcher{store: s, bm25: NewBM25(chunks)}
}

func (s *Searcher) Vector(qv []float32, k int) []Result { return s.store.Search(qv, k) }

// Hybrid fuses the vector ranking and the BM25 ranking with Reciprocal Rank
// Fusion, which needs no score normalisation. Chunks with no keyword match
// are ranked by vector similarity alone. Result.Score is the fused score.
func (s *Searcher) Hybrid(query string, qv []float32, k int) []Result {
	return s.fuse(query, qv, k)
}

// Auto picks vector or hybrid search per query (see route). The bool reports
// whether keyword search was used.
func (s *Searcher) Auto(query string, qv []float32, k int) ([]Result, bool) {
	bm, hybrid := route(query)
	if !hybrid {
		return s.Vector(qv, k), false
	}
	return s.fuse(bm, qv, k), true
}

func (s *Searcher) fuse(query string, qv []float32, k int) []Result {
	n := len(s.store.Entries)
	vec := make([]float64, n)
	for i, e := range s.store.Entries {
		vec[i] = Cosine(qv, e.Vector)
	}
	fused := make([]float64, n)
	addRanks(fused, vec, false)
	addRanks(fused, s.bm25.Scores(query), true)

	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool { return fused[idx[a]] > fused[idx[b]] })
	if k < n {
		idx = idx[:k]
	}
	out := make([]Result, len(idx))
	for i, j := range idx {
		out[i] = Result{Chunk: s.store.Entries[j].Chunk, Score: fused[j]}
	}
	return out
}

// addRanks adds 1/(rrfK+rank) to fused for each item, ranking by descending
// score. With skipZero, items scoring 0 get no contribution.
func addRanks(fused, scores []float64, skipZero bool) {
	idx := make([]int, len(scores))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool { return scores[idx[a]] > scores[idx[b]] })
	for rank, i := range idx {
		if skipZero && scores[i] <= 0 {
			break
		}
		fused[i] += 1 / float64(rrfK+rank+1)
	}
}

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const evalFileName = ".raggoeval.yaml"

// evalKs are the cut-offs reported as hit@k.
var evalKs = []int{1, 3, 5, 10}

// Expectation names a place in the code that answers a question. A chunk
// matches when its file equals File (or ends with "/"+File) and, if Contains
// is set, its text contains that substring. Matching by content instead of
// line numbers keeps the eval valid when the code or chunking changes.
type Expectation struct {
	File     string `yaml:"file"`
	Contains string `yaml:"contains"`
}

type EvalCase struct {
	Question string        `yaml:"q"`
	Expect   []Expectation `yaml:"expect"`
}

type EvalSet struct {
	Questions []EvalCase `yaml:"questions"`
}

// LoadEvalSet reads and validates an eval file; unknown keys are errors.
func LoadEvalSet(path string) (*EvalSet, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var set EvalSet
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&set); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(set.Questions) == 0 {
		return nil, fmt.Errorf("%s: no questions", path)
	}
	for i, c := range set.Questions {
		if strings.TrimSpace(c.Question) == "" || len(c.Expect) == 0 {
			return nil, fmt.Errorf("%s: question %d needs q and at least one expect entry", path, i+1)
		}
		for _, e := range c.Expect {
			if e.File == "" {
				return nil, fmt.Errorf("%s: question %d: expect entry without file", path, i+1)
			}
		}
	}
	return &set, nil
}

func (e Expectation) matches(c Chunk) bool {
	if c.File != e.File && !strings.HasSuffix(c.File, "/"+e.File) {
		return false
	}
	return e.Contains == "" || strings.Contains(c.Text, e.Contains)
}

// firstRank returns the 1-based rank of the first result matching any
// expectation, or 0 if none does.
func firstRank(results []Result, expect []Expectation) int {
	for i, r := range results {
		for _, e := range expect {
			if e.matches(r.Chunk) {
				return i + 1
			}
		}
	}
	return 0
}

type EvalCaseResult struct {
	Question string
	Rank     int // 0 = not found within MaxK
	Top      []Result
}

type EvalReport struct {
	Cases []EvalCaseResult
	MaxK  int
}

// HitAt is the fraction of questions answered within the top k.
func (r EvalReport) HitAt(k int) float64 {
	if len(r.Cases) == 0 {
		return 0
	}
	n := 0
	for _, c := range r.Cases {
		if c.Rank > 0 && c.Rank <= k {
			n++
		}
	}
	return float64(n) / float64(len(r.Cases))
}

// MRR is the mean reciprocal rank (0 for questions not found).
func (r EvalReport) MRR() float64 {
	if len(r.Cases) == 0 {
		return 0
	}
	sum := 0.0
	for _, c := range r.Cases {
		if c.Rank > 0 {
			sum += 1 / float64(c.Rank)
		}
	}
	return sum / float64(len(r.Cases))
}

// SearchFunc ranks the store's chunks for a question and its embedding.
type SearchFunc func(question string, qv []float32, k int) []Result

// RunEval embeds each question and records where the expected chunk ranks
// under search. onCase, if not nil, is called after each question with the
// number done.
func RunEval(ctx context.Context, e Embedder, search SearchFunc, set *EvalSet, maxK int, onCase func(done int)) (EvalReport, error) {
	rep := EvalReport{MaxK: maxK}
	for i, c := range set.Questions {
		vecs, err := e.Embed(ctx, []string{c.Question})
		if err != nil {
			return rep, fmt.Errorf("question %d: %w", i+1, err)
		}
		results := search(c.Question, vecs[0], maxK)
		rep.Cases = append(rep.Cases, EvalCaseResult{Question: c.Question, Rank: firstRank(results, c.Expect), Top: results})
		if onCase != nil {
			onCase(i + 1)
		}
	}
	return rep, nil
}

func evalCommand(dir, evalPath string) error {
	indexPath, err := FindIndex(dir)
	if err != nil {
		return err
	}
	root := filepath.Dir(filepath.Dir(indexPath))
	if evalPath == "" {
		evalPath = filepath.Join(root, evalFileName)
	}
	set, err := LoadEvalSet(evalPath)
	if err != nil {
		return err
	}
	cfg, _, err := LoadConfig(root)
	if err != nil {
		return err
	}
	sp := NewSpinner(os.Stderr)
	defer sp.Stop()
	finish := sp.Start("Loading index")
	store, err := LoadStore(indexPath)
	finish()
	if err != nil {
		return err
	}
	if !cfg.Equal(store.Config) {
		fmt.Fprintf(os.Stderr, "warning: %s in %s differs from the one used to build the index; re-run ingest\n", configFileName, root)
	}

	client := NewOllamaClient(cfg.Server.URL, store.Config.Embedding.Model)
	client.MaxTokens = store.Config.Embedding.MaxTokens
	client.Truncate = true
	emb := &cachedEmbedder{inner: client, cache: map[string][]float32{}}
	searcher := NewSearcher(store)
	modes := []struct {
		name   string
		search SearchFunc
	}{
		{ModeVector, func(_ string, qv []float32, k int) []Result { return searcher.Vector(qv, k) }},
		{ModeHybrid, func(q string, qv []float32, k int) []Result { return searcher.Hybrid(q, qv, k) }},
		{ModeAuto, func(q string, qv []float32, k int) []Result { r, _ := searcher.Auto(q, qv, k); return r }},
	}
	var names []string
	var reps []EvalReport
	for _, m := range modes {
		finish = sp.Start(fmt.Sprintf("Evaluating %d questions (%s)", len(set.Questions), m.name))
		rep, err := RunEval(context.Background(), emb, m.search, set, 10, nil)
		finish()
		if err != nil {
			return err
		}
		names, reps = append(names, m.name), append(reps, rep)
	}
	fmt.Printf("eval %s on %d chunks, model %s\n\n", evalPath, len(store.Entries), store.Config.Embedding.Model)
	printComparison(os.Stdout, names, reps)
	return nil
}

// cachedEmbedder remembers embeddings so each question is embedded once across modes.
type cachedEmbedder struct {
	inner Embedder
	cache map[string][]float32
}

func (c *cachedEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	var missing []string
	for i, t := range texts {
		if v, ok := c.cache[t]; ok {
			out[i] = v
		} else {
			missing = append(missing, t)
		}
	}
	if len(missing) > 0 {
		vecs, err := c.inner.Embed(ctx, missing)
		if err != nil {
			return nil, err
		}
		for i, t := range missing {
			c.cache[t] = vecs[i]
		}
		for i, t := range texts {
			out[i] = c.cache[t]
		}
	}
	return out, nil
}

// printComparison writes the rank of each question under every mode side by
// side, followed by the summary metrics per mode. All reports must come from
// the same eval set.
func printComparison(w io.Writer, names []string, reps []EvalReport) {
	fmt.Fprintf(w, "     ")
	for _, n := range names {
		fmt.Fprintf(w, " %-7s", n)
	}
	fmt.Fprintln(w)
	for i, c := range reps[0].Cases {
		fmt.Fprintf(w, "%3d. ", i+1)
		for _, r := range reps {
			rank := "miss"
			if r.Cases[i].Rank > 0 {
				rank = fmt.Sprintf("#%d", r.Cases[i].Rank)
			}
			fmt.Fprintf(w, " %-7s", rank)
		}
		fmt.Fprintf(w, " %s\n", c.Question)
	}
	fmt.Fprintf(w, "\n%d questions\n     ", len(reps[0].Cases))
	for _, n := range names {
		fmt.Fprintf(w, " %-7s", n)
	}
	fmt.Fprintln(w)
	for _, k := range evalKs {
		if k > reps[0].MaxK {
			continue
		}
		fmt.Fprintf(w, "hit@%-2d", k)
		for _, r := range reps {
			fmt.Fprintf(w, " %6.1f%%", 100*r.HitAt(k))
		}
		fmt.Fprintln(w)
	}
	fmt.Fprintf(w, "MRR  ")
	for _, r := range reps {
		fmt.Fprintf(w, " %7.3f", r.MRR())
	}
	fmt.Fprintln(w)
}

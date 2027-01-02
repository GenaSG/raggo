package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		fmt.Print(usage)
		return nil
	}
	switch args[0] {
	case "help", "-h", "--help":
		fmt.Print(helpText)
		return nil
	case "eval":
		if len(args) < 2 || len(args) > 3 {
			return fmt.Errorf("eval needs a directory and optionally an eval file")
		}
		evalPath := ""
		if len(args) == 3 {
			evalPath = args[2]
		}
		return evalCommand(args[1], evalPath)
	case "init":
		if len(args) != 2 {
			return fmt.Errorf("init needs exactly one directory")
		}
		return initCommand(args[1])
	case "ingest":
		if len(args) != 2 {
			return fmt.Errorf("ingest needs exactly one directory")
		}
		return ingest(args[1])
	case "ask":
		if len(args) != 3 {
			return fmt.Errorf("ask needs a directory and a question")
		}
		return ask(args[1], args[2])
	default:
		return fmt.Errorf("unknown command %q\n\n%s", args[0], usage)
	}
}

func ingest(dir string) error {
	cfg, found, err := LoadConfig(dir)
	if err != nil {
		return err
	}
	if found {
		fmt.Printf("using %s (embedding model %s, max %d tokens)\n", configFileName, cfg.Embedding.Model, cfg.Embedding.MaxTokens)
	} else {
		fmt.Printf("no %s in %s; using defaults: text chunks of %d characters, %d overlap\n", configFileName, dir, defaultSize, defaultOverlap)
	}
	sp := NewSpinner(os.Stderr)
	defer sp.Stop()
	finish := sp.Start("Chunking files")
	chunks, stats, err := LoadChunks(dir, &cfg, func(done int) {
		sp.SetTitle(fmt.Sprintf("Chunking files (%d done)", done))
	})
	finish()
	if err != nil {
		return err
	}
	if !stats.HasIgnoreFile {
		fmt.Printf("warning: no %s in %s; every non-binary file is ingested, including lockfiles, generated code and build output\n", ignoreFileName, dir)
	}
	fmt.Printf("read %d files (skipped %d by %s, %d binary), created %d chunks\n",
		stats.Files, stats.Ignored, ignoreFileName, stats.Binary, len(chunks))
	for _, name := range []string{StrategyText, StrategyAST} {
		if n := stats.ByStrategy[name]; n > 0 {
			fmt.Printf("  %s strategy: %d files\n", name, n)
		}
	}
	if len(stats.ASTFallbacks) > 0 {
		exts := make([]string, 0, len(stats.ASTFallbacks))
		total := 0
		for ext, n := range stats.ASTFallbacks {
			exts = append(exts, fmt.Sprintf("%s: %d", ext, n))
			total += n
		}
		sort.Strings(exts)
		fmt.Printf("warning: %d files matched the %s strategy but have no grammar or failed to parse; they were chunked as text (%s)\n",
			total, StrategyAST, strings.Join(exts, ", "))
		for i, f := range stats.FallbackFiles {
			if i == 5 {
				fmt.Printf("  ... and %d more\n", len(stats.FallbackFiles)-i)
				break
			}
			fmt.Printf("  %s\n", f)
		}
	}

	client := NewOllamaClient(cfg.Server.URL, cfg.Embedding.Model)
	client.MaxTokens = cfg.Embedding.MaxTokens
	finish = sp.Start(fmt.Sprintf("Embedding %d chunks", len(chunks)))
	chunks, vecs, splits, err := EmbedChunks(context.Background(), client, chunks, 16)
	finish()
	if err != nil {
		return err
	}
	fmt.Printf("embedded %d chunks", len(vecs))
	if len(vecs) > 0 {
		fmt.Printf(", %d dimensions", len(vecs[0]))
	}
	fmt.Println()
	if splits > 0 {
		fmt.Printf("warning: %d chunks exceeded %d tokens and were split; consider a smaller size in %s\n", splits, cfg.Embedding.MaxTokens, configFileName)
	}
	store, err := NewStore(cfg, chunks, vecs)
	if err != nil {
		return err
	}
	indexPath := IndexPath(dir)
	finish = sp.Start(fmt.Sprintf("Saving index (%d chunks)", len(chunks)))
	err = store.Save(indexPath)
	finish()
	if err != nil {
		return err
	}
	fmt.Printf("saved index to %s (inside the ingested directory)\n", indexPath)
	fmt.Printf("warning: the index is derived data and can be large; add %q to your .gitignore instead of committing it\n", dataDirName+"/")
	return nil
}

func formatSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func ask(dir, question string) error {
	ctx := context.Background()
	indexPath, err := FindIndex(dir)
	if err != nil {
		return err
	}
	root := filepath.Dir(filepath.Dir(indexPath))
	cur, _, err := LoadConfig(root)
	if err != nil {
		return err
	}
	sp := NewSpinner(os.Stderr)
	defer sp.Stop()
	title := "Loading index"
	if fi, err := os.Stat(indexPath); err == nil {
		title += " (" + formatSize(fi.Size()) + ")"
	}
	finish := sp.Start(title)
	store, err := LoadStore(indexPath)
	finish()
	if err != nil {
		return err
	}
	if !cur.Equal(store.Config) {
		fmt.Fprintf(os.Stderr, "warning: %s in %s differs from the one used to build the index; re-run ingest\n", configFileName, root)
	}

	// Queries must use the same model as the index; a long question is truncated rather than rejected.
	client := NewOllamaClient(cur.Server.URL, store.Config.Embedding.Model)
	client.MaxTokens = store.Config.Embedding.MaxTokens
	client.Truncate = true
	finish = sp.Start("Embedding question")
	qv, err := client.Embed(ctx, []string{question})
	finish()
	if err != nil {
		return err
	}
	fmt.Println()
	var hits []Result
	if cur.Retrieval.Mode == ModeAuto {
		var kw bool
		hits, kw = NewSearcher(store).Auto(question, qv[0], cur.Retrieval.TopK)
		if kw {
			fmt.Println("Using hybrid retrieval (auto)")
		} else {
			fmt.Println("Using vector retrieval (auto)")
		}
	} else if cur.Retrieval.Mode == ModeHybrid {
		fmt.Println("Using hybrid retrieval")
		hits = NewSearcher(store).Hybrid(question, qv[0], cur.Retrieval.TopK)
	} else {
		fmt.Println("Using vector retrieval")
		hits = store.Search(qv[0], cur.Retrieval.TopK)
	}
	fmt.Println()
	fmt.Println("Sources:")
	for _, h := range hits {
		fmt.Printf("  %s:%d-%d (%.3f)\n", h.Chunk.File, h.Chunk.StartLine, h.Chunk.EndLine, h.Score)
	}
	fmt.Println()
	sp.Start("Waiting for " + cur.Chat.Model)

	if err := client.Chat(ctx, cur.Chat.Model, BuildPrompt(question, cur.Chat.SystemPrompt, hits), &stopOnWrite{w: os.Stdout, sp: sp}); err != nil {
		return err
	}
	fmt.Println()
	return nil
}

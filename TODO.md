# raggo TODO

## Chunking
- [x] Implement the `ast` strategy via github.com/gomantics/chunkx (CAST algorithm on smacker/go-tree-sitter, 30+ languages). See `ast.go`.
  - [x] Go toolchain upgraded (chunkx needs go 1.25.3).
  - [x] Size measured in characters through a custom rune-count TokenCounter (chunkx's default counts words); `size` on `ast` rules defaults to 1200.
  - [x] `.h` is forced to C (chunkx picks C or C++ at random).
  - [x] Files with no grammar, or that fail to parse, fall back to `text` and are reported by extension at the end of ingest.
  - [x] Merge pass in `ast.go`: chunkx left tiny chunks (function signatures cut off from their bodies). On cJSON, tiny chunks (<100 chars) in the main sources went from 76 of 282 to 0.
  - [ ] Check chunkx is maintained (tests, issues); it is a young project.
  - [ ] Verify chunk sizes in real tokens against `max_tokens` on C and Go code, and tune the default `size` (2 chunks of 68 overflowed at 1200 characters).
  - [ ] Decide how to get symbol names for the `file | symbol` header (chunkx only returns node types).
  - [ ] Compare with other Go chunking libraries.
  - [ ] chunkx merges small sibling nodes, so a chunk may hold several functions; check whether that hurts retrieval.
  - [ ] The chunker is a shared global; revisit if chunking becomes parallel.
- [ ] Markdown strategy: split on headings and keep the heading path with each chunk.
- [ ] Prepend a `file: path | symbol: name` header to the text that gets embedded.
- [ ] Compare retrieval quality on a few real questions after each chunking change.

## Index format
- [ ] Store the implicit default rule (`text`, 800/100) explicitly in the saved config so default changes trigger the drift warning.
- [ ] Add a format/version field to the index, so `ask` can flag indexes built by an incompatible chunker.
- [ ] Hash `.raggoignore` and store it, so changes can trigger the drift warning.
- [ ] Binary index format instead of JSON (smaller, faster to load).

## Ingest performance
- [ ] Parallel embedding with goroutines.
- [ ] Progress output during embedding.
- [ ] Incremental ingest: hash files and re-embed only changed ones.
- [ ] Resume after failure instead of losing all work.

## Retrieval and answering
- [x] `raggo eval <dir> [file]`: runs questions from `.raggoeval.yaml` against the index (embeddings only) and reports rank per question, hit@1/3/5/10 and MRR. Expectations match by file and optional chunk substring. The eval file is never ingested.
- [ ] Eval follow-ups: save results to compare runs, a `--k` flag, eval sets for cJSON and a Go project, then try one change at a time (ignore tests/docs, symbol headers, hybrid search, topK, embedding models).
- [ ] Retrieval quality seen on cJSON (22k lines of C): README and test files often outrank the implementation in `cJSON.c`. Try: ignoring tests in `.raggoignore`, a larger `topK`, hybrid keyword search, symbol headers, and a stronger chat model than `gemma3`.
- [ ] Hybrid search: keyword/BM25 alongside vector similarity.
- [ ] Set `num_ctx` in the chat request so the prompt is not silently truncated.
- [x] `topK`, the chat model and the server URL are configurable in `.raggoconfig.yaml` (`retrieval.top_k`, `chat.model`, `server.url`). They are runtime options: not stored in the index, no drift warning. Possible later: env var / flag overrides.
- [ ] Support OpenAI-compatible servers (llama.cpp `llama-server`, LM Studio, vLLM): second `Embedder`/chat client using `/v1/embeddings` and `/v1/chat/completions`, selected by a `server.provider` key. Note: no `truncate`/`num_ctx` control there, so oversized chunks need a different guard.

## Structure and overview (later, after eval and retrieval work)
- [ ] Symbol and call index built with tree-sitter alongside the vector index: function definitions (name, file, lines), calls between them. Name-based resolution; known blind spots: function pointers, macros, overloads, same-named functions.
  - [ ] Queries: `leaf_functions`, `callers_of`, `callees_of`; expose as CLI commands and MCP tools.
  - [ ] Reuse symbol names as chunk headers (`file | symbol`) to improve retrieval.
- [ ] Overview ("10k ft") view: per-file and per-module summaries (symbols, dependencies, optional LLM-written one-liners) indexed as their own chunks, so broad questions retrieve summaries and detailed ones retrieve code.
- [ ] Evaluate whether this belongs in raggo or in a sibling tool sharing the tree-sitter layer.

## CLI
- [x] `raggo help`: short text covering how it works, `.raggoignore`, `.raggoconfig.yaml` with defaults, and build notes (in `help.go`).
- [ ] Expand `help` later (and `raggo help <command>`):
  - [ ] All subcommands, arguments and examples.
  - [ ] `.raggoconfig.yaml` format: `embedding` (`model`, `max_tokens`), `chunking` rules (`strategy`, `size`, `overlap`, `match`), defaults, first-match-wins, strict validation.
  - [ ] `.raggoignore` format (gitignore syntax) and the always-skipped `.git` and `.raggo`.
  - [ ] `.raggo/index.json` layout (`config`, `entries[].chunk` and `vector`), where it is stored and how `ask` finds it (nearest parent).
  - [ ] Advice to keep `.raggo/` out of version control.

## Build and distribution
- Decision: use tree-sitter via cgo (through chunkx / smacker/go-tree-sitter) with the default dynamic build.
  - Build needs a C and C++ compiler (`gcc`, `g++`); the binary needs glibc, libstdc++ and libgcc_s at run time (`ldd` confirmed; some grammars have C++ scanners). The binary is about 49 MB.
  - Build on the oldest glibc we want to support (e.g. a Debian stable container); a binary needs a glibc at least as new as the one it was built with.
  - musl-based distros (Alpine) cannot run the glibc build.
- [ ] Document these requirements in the `help` text and a README.
- [ ] Optional fully static routes (not needed now):
  - [ ] musl build: `CC=musl-gcc go build -ldflags '-linkmode external -extldflags "-static"' -tags 'netgo osusergo'` (needs `musl-tools`).
  - [ ] AppImage: bundle the binary with its libc dependencies.
  - [ ] Evaluate `zig cc` as the C compiler for static and cross-compiled builds.
  - [ ] After a static build, confirm with `ldd` that it is "not a dynamic executable".

## Testing on real code
- [ ] Try a large codebase (for example the Quake 2 source) and measure ingest time, index size and answer quality.

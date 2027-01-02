package main

const usage = `raggo - RAG over source code

Usage:
  raggo ingest <dir>             index source files under <dir>
  raggo ask <dir> "<question>"   answer a question using the index found at or above <dir>
  raggo eval <dir> [file]        measure retrieval quality (no chat model needed)
  raggo help                     show how indexing and configuration work
`

const helpText = usage + `
How it works
  ingest  walks <dir>, splits each text file into chunks, turns every chunk
          into an embedding vector with Ollama and saves everything to
          <dir>/.raggo/index.json.
  ask     embeds the question, finds the most similar chunks, and has the chat
          model answer from them. The index is searched upward from <dir>, so
          any subdirectory of an ingested tree works. Re-run ingest after the
          code changes; the index is not updated automatically.

Files and ignoring
  .raggoignore   gitignore syntax, in the ingested directory. Use it to skip
                 tests, vendored code, lockfiles and build output.
                 Always skipped: .git/ and .raggo/. Binary files are skipped.
                 Without this file everything non-binary is indexed.

Config: <dir>/.raggoconfig.yaml (optional; unknown keys are errors)
  embedding:
    model: embeddinggemma:300m       # changing it requires re-ingest
    max_tokens: 512                  # model context limit
  chunking:                          # first matching rule wins
    - strategy: ast                  # split along syntax tree (tree-sitter)
      size: 1200                     # max characters per chunk
      match: ["**/*.go", "**/*.c"]   # gitignore-style patterns
    - strategy: text                 # split by paragraph, line, word
      size: 800
      overlap: 100                   # characters shared by neighbours
      match: ["**/*.md"]
  server:    {url: http://localhost:11434}   # Ollama API
  chat:      
    model: gemma3:latest
    system_prompt: 'Answer using the provided context as your source of information.
      Treat the context as source material for reasoning, analysis, and generating new content when requested, not merely as a collection of facts to retrieve.
      Cite relevant snippets like [1], including file paths where available. Distinguish between information explicitly present in the context and your own inferences.
      If the context is insufficient, explain the limitations rather than inventing information.'
  retrieval: {top_k: 5, mode: auto}    # top_k chunks go to the chat model;
                                       # mode: auto (default): hybrid (+BM25 keywords) if the
                                       # question has 'quoted' terms or identifiers (foo_bar,
                                       # fooBar, foo()), else vector; or force vector / hybrid

  Defaults: omitted keys use the values shown above. With no file, or for
  files matching no rule, text chunks of 800 characters with 100 overlap.
  ast files that cannot be parsed fall back to text and are listed by ingest.
  The embedding and chunking settings are saved in the index, and ask warns
  if the file changed since. server, chat and retrieval take effect
  immediately and are not saved.

Eval: <dir>/.raggoeval.yaml (or the file given to raggo eval)
  questions:
    - q: "which function prints without formatting?"
      expect:                  # any one match counts as a hit
        - file: cJSON.c        # exact path or trailing path segments
          contains: cJSON_PrintUnformatted   # optional substring of the chunk
  Reports, per question, the rank of the first matching chunk, plus hit@1/3/5/10
  and MRR. Re-run after changing chunking, models or ignores to compare.

Build notes
  Needs gcc and g++ to build (tree-sitter via cgo); the binary needs glibc and
  libstdc++ at run time. Keep .raggo/ out of version control: it is derived
  data and can be large.
`

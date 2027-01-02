package main

import (
	"fmt"
	"strings"
)

// helpText shows sampleConfig (init.go), so the help and "raggo init" share one example.
var helpText = fmt.Sprintf(helpFormat, indent(sampleConfig, "  "))

func indent(s, prefix string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = prefix + l
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

const usage = `raggo - RAG over source code

Usage:
  raggo init <dir>               create sample .raggoconfig.yaml and .raggoignore in <dir>
  raggo ingest <dir>             index source files under <dir>
  raggo ask <dir> "<question>"   answer a question using the index found at or above <dir>
  raggo eval <dir> [file]        measure retrieval quality (no chat model needed)
  raggo help                     show how indexing and configuration work
`

const helpFormat = usage + `
How it works
  init    writes commented sample .raggoconfig.yaml and .raggoignore into <dir>
          to edit before the first ingest. Existing files are never overwritten.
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

Config: <dir>/.raggoconfig.yaml (optional; "raggo init <dir>" writes this sample)

%s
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

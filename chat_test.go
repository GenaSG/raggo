package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChatStreams(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"message":{"role":"assistant","content":"Hel"},"done":false}` + "\n"))
		w.Write([]byte(`{"message":{"role":"assistant","content":"lo"},"done":false}` + "\n"))
		w.Write([]byte(`{"message":{"role":"assistant","content":""},"done":true}` + "\n"))
	}))
	defer srv.Close()

	var sb strings.Builder
	err := NewOllamaClient(srv.URL, "m").Chat(context.Background(), "chat-model", nil, &sb)
	if err != nil || sb.String() != "Hello" {
		t.Fatalf("got %q, err %v", sb.String(), err)
	}
}

func TestBuildPrompt(t *testing.T) {
	hits := []Result{{Chunk: Chunk{File: "a.go", StartLine: 1, EndLine: 5, Text: "func A() {}"}}}
	msgs := BuildPrompt("what is A?", "be brief", hits)
	if len(msgs) != 2 || msgs[0].Role != "system" || msgs[0].Content != "be brief" {
		t.Fatalf("unexpected messages: %+v", msgs)
	}
	for _, want := range []string{"a.go:1-5", "func A() {}", "what is A?"} {
		if !strings.Contains(msgs[1].Content, want) {
			t.Errorf("prompt missing %q", want)
		}
	}
}

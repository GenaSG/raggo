package main

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestSpinnerPlainOutput(t *testing.T) {
	var buf bytes.Buffer
	sp := NewSpinner(&buf)
	finish := sp.Start("Chunking")
	finish()
	finish() // idempotent
	sp.Stop()
	got := buf.String()
	if !strings.HasPrefix(got, "Chunking...\nChunking done (") || strings.Count(got, "done") != 1 {
		t.Fatalf("unexpected output %q", got)
	}
}

func TestSpinnerAnimated(t *testing.T) {
	var buf bytes.Buffer
	sp := &Spinner{out: &buf, animate: true, interval: 5 * time.Millisecond}
	sp.Start("Embedding")
	time.Sleep(30 * time.Millisecond)
	sp.SetTitle("Embedding 3/4")
	sp.Start("Saving") // finishes the previous step
	sp.Stop()
	got := buf.String()
	for _, want := range []string{"Embedding", "✓ Embedding 3/4", "✓ Saving"} {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q: %q", want, got)
		}
	}
}

func TestStopOnWrite(t *testing.T) {
	var spin, out bytes.Buffer
	sp := NewSpinner(&spin)
	sp.Start("Asking")
	w := &stopOnWrite{w: &out, sp: sp}
	w.Write([]byte("hi"))
	if out.String() != "hi" || !strings.Contains(spin.String(), "Asking done") {
		t.Fatalf("spin=%q out=%q", spin.String(), out.String())
	}
}

func TestFormatElapsed(t *testing.T) {
	if got := formatElapsed(1500 * time.Millisecond); got != "1.5s" {
		t.Error(got)
	}
	if got := formatElapsed(185 * time.Second); got != "3m05s" {
		t.Error(got)
	}
}

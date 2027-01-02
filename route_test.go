package main

import (
	"reflect"
	"testing"
)

func TestQuotedTerms(t *testing.T) {
	cases := map[string][]string{
		"Where function 'search' is called from?": {"search"},
		"what's the function's name?":             nil,
		"compare 'foo_bar' and 'Baz qux'.":        {"foo_bar", "Baz qux"},
		"('cJSON_Parse') usage":                   {"cJSON_Parse"},
		"it's 'x'":                                {"x"},
	}
	for q, want := range cases {
		if got := quotedTerms(q); !reflect.DeepEqual(got, want) {
			t.Errorf("quotedTerms(%q) = %q, want %q", q, got, want)
		}
	}
}

func TestRoute(t *testing.T) {
	cases := []struct {
		q      string
		bm     string
		hybrid bool
	}{
		{"Where is 'search' called?", "search", true},
		{"What does XGetKeyboardMapping return?", "XGetKeyboardMapping", true},
		{"how is manage() used", "manage", true},
		{"How does the bar get drawn?", "", false},
		{"what's DWM's layout?", "", false},
	}
	for _, c := range cases {
		bm, h := route(c.q)
		if bm != c.bm || h != c.hybrid {
			t.Errorf("route(%q) = %q,%v want %q,%v", c.q, bm, h, c.bm, c.hybrid)
		}
	}
}

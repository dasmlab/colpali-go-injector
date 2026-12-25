package main

import (
	"strings"
	"testing"
	"unicode/utf8"

	"colpali-injector/internal/pgstore"
)

func TestSplitGraniteTextKeepsShortText(t *testing.T) {
	got := splitGraniteText("  already short  ")
	if len(got) != 1 || got[0] != "already short" {
		t.Fatalf("got %#v", got)
	}
}

func TestSplitGraniteTextBreaksOnWhitespace(t *testing.T) {
	head := strings.Repeat("word ", 2000) // 10000 characters
	parts := splitGraniteText(head)
	if len(parts) < 2 {
		t.Fatalf("expected a split, got %d parts", len(parts))
	}
	var words int
	for _, part := range parts {
		n := utf8.RuneCountInString(part)
		if n == 0 || n > graniteMaxChars {
			t.Fatalf("part length %d", n)
		}
		if strings.Contains(part, "wordword") {
			t.Fatalf("split inside a word: %q", part[len(part)-20:])
		}
		words += len(strings.Fields(part))
	}
	if words != 2000 {
		t.Fatalf("kept %d words, want 2000", words)
	}
}

func TestSplitGraniteTextHardCutsALongToken(t *testing.T) {
	text := strings.Repeat("a", graniteMaxChars+5)
	parts := splitGraniteText(text)
	if len(parts) != 2 {
		t.Fatalf("got %d parts", len(parts))
	}
	if parts[0] != strings.Repeat("a", graniteMaxChars) || parts[1] != "aaaaa" {
		t.Fatalf("hard cut moved characters")
	}
}

func TestFitGraniteChunksKeepsThePage(t *testing.T) {
	text := strings.Repeat("a", graniteMaxChars) + " tail"
	got := fitGraniteChunks("paper.pdf", []pgstore.StoredChunk{{Page: 27, Text: text}})
	if len(got) != 2 || got[0].Page != 27 || got[1].Page != 27 {
		t.Fatalf("got %#v", got)
	}
	if got[1].Text != "tail" {
		t.Fatalf("tail %q", got[1].Text)
	}
}

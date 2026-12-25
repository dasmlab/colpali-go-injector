package main

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"colpali-injector/internal/pgstore"
)

// graniteMaxChars is the /v1/embed field limit in services/granite/app.py.
// The model then keeps the first 512 tokens of each accepted string.
const graniteMaxChars = 8192

// fitGraniteChunks splits any Docling chunk the Granite field would reject.
// Each piece keeps the page. The words are stored, then embedded one piece at a time.
func fitGraniteChunks(document string, chunks []pgstore.StoredChunk) []pgstore.StoredChunk {
	out := make([]pgstore.StoredChunk, 0, len(chunks))
	for _, chunk := range chunks {
		parts := splitGraniteText(chunk.Text)
		if len(parts) > 1 {
			fmt.Printf("chunk split document=%s page=%d characters=%d parts=%d\n",
				document, chunk.Page, utf8.RuneCountInString(strings.TrimSpace(chunk.Text)), len(parts))
		}
		for _, part := range parts {
			out = append(out, pgstore.StoredChunk{Page: chunk.Page, Text: part})
		}
	}
	return out
}

func splitGraniteText(text string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if utf8.RuneCountInString(text) <= graniteMaxChars {
		return []string{text}
	}
	runes := []rune(text)
	var parts []string
	for len(runes) > 0 {
		if len(runes) <= graniteMaxChars {
			piece := strings.TrimSpace(string(runes))
			if piece != "" {
				parts = append(parts, piece)
			}
			break
		}
		cut := graniteMaxChars
		for i := graniteMaxChars - 1; i > 0; i-- {
			if unicode.IsSpace(runes[i]) {
				cut = i
				break
			}
		}
		piece := strings.TrimSpace(string(runes[:cut]))
		if piece != "" {
			parts = append(parts, piece)
		}
		runes = runes[cut:]
		for len(runes) > 0 && unicode.IsSpace(runes[0]) {
			runes = runes[1:]
		}
	}
	return parts
}

package main

import "testing"

func TestInboxNameAcceptsDroppedMedia(t *testing.T) {
	for _, name := range []string{"lab-notes.pdf", "clip.MP4", "still.PNG", "frame.jpeg"} {
		if !inboxName(name) {
			t.Fatalf("%s should be indexed", name)
		}
	}
}

func TestInboxNameSkipsSidecars(t *testing.T) {
	for _, name := range []string{".hidden.pdf", "notes.txt", "gpu-quota.pdf.log", "done"} {
		if inboxName(name) {
			t.Fatalf("%s should stay out of the inbox", name)
		}
	}
}

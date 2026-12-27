package search

import (
	"testing"

	"colpali-injector/internal/qdrant"
)

func TestStampVisualCopiesFrameTime(t *testing.T) {
	ms := 50000
	rows := []Row{{Document: "live-clip.mp4", Page: 6, Mode: "fused"}}
	stampVisual(rows, []qdrant.Hit{{Document: "live-clip.mp4", Page: 6, TimestampMS: &ms}})
	if rows[0].TimestampMS == nil || *rows[0].TimestampMS != 50000 {
		t.Fatalf("timestamp %#v", rows[0].TimestampMS)
	}
}

func TestStampVisualLeavesPDFUntimed(t *testing.T) {
	rows := []Row{{Document: "lab-notes.pdf", Page: 1, Mode: "fused"}}
	stampVisual(rows, []qdrant.Hit{{Document: "lab-notes.pdf", Page: 1}})
	if rows[0].TimestampMS != nil {
		t.Fatalf("pdf hit should have no timestamp, got %#v", rows[0].TimestampMS)
	}
}

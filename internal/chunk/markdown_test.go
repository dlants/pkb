package chunk

import (
	"strings"
	"testing"
)

func TestChunkMarkdownEmpty(t *testing.T) {
	if got := ChunkMarkdown("   \n\n", "doc.md", TargetChunkSize); got != nil {
		t.Fatalf("expected nil chunks, got %v", got)
	}
}

func TestChunkMarkdownHeadingContext(t *testing.T) {
	md := "# Top\n\nintro paragraph\n\n## Sub\n\nnested paragraph"
	chunks := ChunkMarkdown(md, "docs/guide.md", TargetChunkSize)
	if len(chunks) != 2 {
		t.Fatalf("expected 2 chunks, got %d", len(chunks))
	}
	if chunks[0].HeadingContext != "docs/guide.md > # Top" {
		t.Fatalf("chunk 0 heading: %q", chunks[0].HeadingContext)
	}
	if chunks[1].HeadingContext != "docs/guide.md > # Top > ## Sub" {
		t.Fatalf("chunk 1 heading: %q", chunks[1].HeadingContext)
	}
	if !strings.Contains(chunks[1].Text, "nested paragraph") {
		t.Fatalf("chunk 1 text: %q", chunks[1].Text)
	}
}

func TestChunkMarkdownSplitsLargeBlock(t *testing.T) {
	var b strings.Builder
	b.WriteString("# Big\n\n")
	for i := 0; i < 200; i++ {
		b.WriteString("This is a sentence that adds bulk to the document. ")
		if i%5 == 0 {
			b.WriteString("\n\n")
		}
	}
	chunks := ChunkMarkdown(b.String(), "big.md", 500)
	if len(chunks) < 2 {
		t.Fatalf("expected multiple chunks, got %d", len(chunks))
	}
}

// Every markdown chunk's span must slice the document back to its text, even
// when soft splits overlap, so the offsets-only mirror can rehydrate it.
func TestChunkMarkdownSpansSliceToText(t *testing.T) {
	big := strings.Repeat("lorem ipsum dolor sit amet ", 40)
	text := "# Top\n\nintro\n\n## Nested\n\n" + big + "\n\ntail\n"
	chunks := ChunkMarkdown(text, "doc.md", 200)
	if len(chunks) < 3 {
		t.Fatalf("expected several chunks, got %d", len(chunks))
	}
	for i, c := range chunks {
		if text[c.Start:c.End] != c.Text {
			t.Fatalf("chunk %d span [%d,%d) does not slice to its text", i, c.Start, c.End)
		}
	}
}

// Two chunks may carry identical text (a repeated line) but must always carry
// distinct offsets — the property substring resolution cannot guarantee.
func TestChunkMarkdownRepeatedTextDistinctOffsets(t *testing.T) {
	line := strings.Repeat("same ", 40)
	text := "# A\n\n" + line + "\n\n# B\n\n" + line + "\n"
	chunks := ChunkMarkdown(text, "doc.md", 500)
	if len(chunks) != 2 {
		t.Fatalf("expected 2 chunks, got %d", len(chunks))
	}
	if chunks[0].Text != chunks[1].Text {
		t.Fatalf("expected identical chunk texts")
	}
	if chunks[0].Start == chunks[1].Start {
		t.Fatalf("repeated text must resolve to distinct offsets: %d", chunks[0].Start)
	}
	for i, c := range chunks {
		if text[c.Start:c.End] != c.Text {
			t.Fatalf("chunk %d span does not slice to its text", i)
		}
	}
}

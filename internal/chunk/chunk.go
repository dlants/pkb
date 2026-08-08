// Package chunk defines the common chunk shape produced by every chunker
// (markdown and tree-sitter) so the downstream embedding/storage path is
// uniform regardless of source language.
package chunk

// RawOffset is an absolute byte offset into a file's contents. Every offset a
// chunker reports, and every offset that is persisted, is a RawOffset.
type RawOffset int

// RelOffset is a byte offset relative to some base: an index into a substring
// that a chunker is working on, not into the file. It is a defined type so the
// compiler refuses to let a substring index escape as a file offset without an
// explicit conversion through RawOffset.Add.
type RelOffset int

// Add converts an offset relative to the text based at this offset into the
// corresponding absolute offset.
func (base RawOffset) Add(rel RelOffset) RawOffset {
	return base + RawOffset(rel)
}

// Position is a zero-based line/column location within a file. It is derived
// from a byte offset at reconstruction time (see PosFromByte); chunkers
// themselves report offsets, not positions.
type Position struct {
	Line int
	Col  int
}

// ChunkInfo is the uniform output of every chunker. HeadingContext carries
// structural breadcrumbs (markdown heading hierarchy or code symbol path).
// Start/End are the chunk's half-open [Start, End) byte range in the source, so
// Text is always exactly source[Start:End].
type ChunkInfo struct {
	Text           string
	HeadingContext string
	Start          RawOffset
	End            RawOffset
}

// Package chunk defines the common chunk shape produced by every chunker
// (markdown and tree-sitter) so the downstream embedding/storage path is
// uniform regardless of source language.
package chunk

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
	Start          int
	End            int
}

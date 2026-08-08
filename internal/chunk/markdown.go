package chunk

import "strings"

// TargetChunkSize is the default max chunk size (~500 tokens ≈ 2000 chars).
const TargetChunkSize = 2000

const characterSplitOverlap = 200

// hardBlock is a heading-delimited region of the document, recorded as its
// verbatim text plus the byte offset it starts at in the document.
type hardBlock struct {
	text           string
	start          RawOffset
	headingContext string
}

// softChunk is a sub-chunk with its half-open [start, end) byte range in the
// document (absolute, not relative to the enclosing block).
type softChunk struct {
	text  string
	start RawOffset
	end   RawOffset
}

// paragraph is a blank-line-delimited run of lines, recorded as its half-open
// [start, end) byte range within the text it was split from.
type paragraph struct {
	start RelOffset
	end   RelOffset
}

type heading struct {
	depth int
	title string
}

func parseHeading(line string) (heading, bool) {
	hashCount := 0
	for i := 0; i < len(line) && i < 7; i++ {
		if line[i] == '#' {
			hashCount++
		} else {
			break
		}
	}
	if hashCount > 0 && hashCount <= 6 && len(line) > hashCount && line[hashCount] == ' ' {
		return heading{depth: hashCount, title: strings.TrimSpace(line[hashCount+1:])}, true
	}
	return heading{}, false
}

func isCodeFence(line string) bool {
	return strings.HasPrefix(line, "```")
}

func getHeadingContext(hierarchy map[int]string) string {
	var parts []string
	for i := 1; i <= 6; i++ {
		if title, ok := hierarchy[i]; ok && title != "" {
			parts = append(parts, strings.Repeat("#", i)+" "+title)
		} else {
			break
		}
	}
	return strings.Join(parts, " > ")
}

func splitIntoHardBlocks(text string) []hardBlock {
	var blocks []hardBlock
	hierarchy := map[int]string{}

	blockStart, blockEnd := RawOffset(0), RawOffset(-1)
	blockHeadingContext := ""
	inCodeBlock := false

	addLine := func(lo, hi RawOffset) {
		if blockEnd < 0 {
			blockStart = lo
		}
		blockEnd = hi
	}
	flushBlock := func() {
		if blockEnd >= 0 {
			blocks = append(blocks, hardBlock{
				text:           text[blockStart:blockEnd],
				start:          blockStart,
				headingContext: blockHeadingContext,
			})
			blockEnd = -1
		}
	}

	off := RawOffset(0)
	for _, line := range strings.Split(text, "\n") {
		lineStart, lineEnd := off, off+RawOffset(len(line))
		off = lineEnd + 1

		if isCodeFence(line) {
			inCodeBlock = !inCodeBlock
			addLine(lineStart, lineEnd)
			continue
		}
		if inCodeBlock {
			addLine(lineStart, lineEnd)
			continue
		}

		if h, ok := parseHeading(line); ok {
			flushBlock()
			hierarchy[h.depth] = h.title
			for d := h.depth + 1; d <= 6; d++ {
				delete(hierarchy, d)
			}
			blockStart, blockEnd = lineStart, lineEnd
			blockHeadingContext = getHeadingContext(hierarchy)
			continue
		}

		addLine(lineStart, lineEnd)
	}

	flushBlock()
	return blocks
}

// splitIntoParagraphs splits text into blank-line-delimited paragraphs,
// reporting each one's byte range within text.
func splitIntoParagraphs(text string) []paragraph {
	var paragraphs []paragraph
	start, end := RelOffset(0), RelOffset(-1)

	flush := func() {
		if end >= 0 {
			paragraphs = append(paragraphs, paragraph{start: start, end: end})
			end = -1
		}
	}

	off := RelOffset(0)
	for _, line := range strings.Split(text, "\n") {
		lineStart, lineEnd := off, off+RelOffset(len(line))
		off = lineEnd + 1
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		if end < 0 {
			start = lineStart
		}
		end = lineEnd
	}
	flush()
	return paragraphs
}

// splitByCharacters splits an oversized run of text into overlapping
// fixed-size windows. base is the byte offset of text within the document, so
// the returned spans are absolute.
func splitByCharacters(text string, base RawOffset, maxChunkSize, overlap int) []softChunk {
	var chunks []softChunk
	step := maxChunkSize - overlap
	if step <= 0 {
		step = maxChunkSize
	}
	for i := 0; i < len(text); i += step {
		end := i + maxChunkSize
		if end > len(text) {
			end = len(text)
		}
		chunks = append(chunks, softChunk{text: text[i:end], start: base.Add(RelOffset(i)), end: base.Add(RelOffset(end))})
	}
	return chunks
}

// softSplitBlock packs a block's paragraphs into chunks under maxChunkSize,
// character-splitting any single paragraph that is itself oversized. base is
// the block's byte offset in the document; every returned span is absolute and
// slices the document back to the chunk's text verbatim.
func softSplitBlock(text string, base RawOffset, maxChunkSize int) []softChunk {
	if len(text) <= maxChunkSize {
		return []softChunk{{text: text, start: base, end: base.Add(RelOffset(len(text)))}}
	}

	var chunks []softChunk
	paragraphs := splitIntoParagraphs(text)

	curStart, curEnd := RelOffset(0), RelOffset(-1)
	currentSize := 0

	flushChunk := func() {
		if curEnd < 0 {
			return
		}
		chunks = append(chunks, softChunk{
			text:  text[curStart:curEnd],
			start: base.Add(curStart),
			end:   base.Add(curEnd),
		})
		curEnd = -1
		currentSize = 0
	}

	for _, para := range paragraphs {
		paraText := text[para.start:para.end]
		addedSize := len(paraText)
		if curEnd >= 0 {
			addedSize += 2
		}

		if currentSize+addedSize > maxChunkSize && curEnd >= 0 {
			flushChunk()
		}

		if len(paraText) <= maxChunkSize {
			if curEnd < 0 {
				curStart = para.start
			}
			curEnd = para.end
			currentSize += addedSize
		} else {
			flushChunk()
			chunks = append(chunks, splitByCharacters(paraText, base.Add(para.start), maxChunkSize, characterSplitOverlap)...)
		}
	}

	flushChunk()
	return chunks
}

// MarkdownBreadcrumb returns the heading breadcrumb in effect at byte offset
// within text: the path context joined with the enclosing header hierarchy
// (# h1 > ## h2 > ...), matching the HeadingContext ChunkMarkdown attaches to a
// chunk that begins at that offset. It walks the same heading/code-fence state
// machine as splitIntoHardBlocks so the reconstruction path reproduces the
// original breadcrumb from a stored offset without re-chunking. An offset before
// any heading yields just the path context.
func MarkdownBreadcrumb(text, pathContext string, offset RawOffset) string {
	hierarchy := map[int]string{}
	hc := ""
	inCodeBlock := false
	pos := RawOffset(0)
	for _, line := range strings.Split(text, "\n") {
		lineEnd := pos + RawOffset(len(line))
		reached := offset <= lineEnd
		if isCodeFence(line) {
			inCodeBlock = !inCodeBlock
		} else if !inCodeBlock {
			if h, ok := parseHeading(line); ok {
				hierarchy[h.depth] = h.title
				for d := h.depth + 1; d <= 6; d++ {
					delete(hierarchy, d)
				}
				hc = getHeadingContext(hierarchy)
			}
		}
		if reached {
			break
		}
		pos = lineEnd + 1
	}
	return joinBreadcrumb(pathContext, hc)
}

// ChunkMarkdown splits markdown text into chunks along heading and paragraph
// boundaries, carrying heading breadcrumbs as HeadingContext. pathContext seeds
// the breadcrumb (typically the file's relative path) so the file path is part
// of the embedded context, mirroring ChunkCode.
func ChunkMarkdown(text string, pathContext string, maxChunkSize int) []ChunkInfo {
	if maxChunkSize <= 0 {
		maxChunkSize = TargetChunkSize
	}
	if strings.TrimSpace(text) == "" {
		return nil
	}

	hardBlocks := splitIntoHardBlocks(text)
	var chunks []ChunkInfo

	for _, block := range hardBlocks {
		blockText := block.text
		blockStart := block.start
		firstLine := strings.SplitN(blockText, "\n", 2)[0]
		if _, ok := parseHeading(firstLine); ok {
			newlineIdx := strings.Index(blockText, "\n")
			if newlineIdx == -1 {
				continue
			}
			blockText = blockText[newlineIdx+1:]
			blockStart += RawOffset(newlineIdx + 1)
		}

		if strings.TrimSpace(blockText) == "" {
			continue
		}

		for _, sub := range softSplitBlock(blockText, blockStart, maxChunkSize) {
			chunks = append(chunks, ChunkInfo{
				Text:           sub.text,
				HeadingContext: joinBreadcrumb(pathContext, block.headingContext),
				Start:          sub.start,
				End:            sub.end,
			})
		}
	}

	return chunks
}

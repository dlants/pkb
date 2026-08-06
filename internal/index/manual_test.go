package index

import (
	"strings"
	"testing"

	"github.com/dlants/pkb/internal/embed"
	"github.com/dlants/pkb/internal/mirror"
	"github.com/dlants/pkb/internal/paths"
	"github.com/stretchr/testify/require"
)

// manualOpts builds an Options wired for manual chunking with a non-contextual
// model, the combination the manual path exists to support.
func manualOpts(t *testing.T, h *harness) (*Options, *embed.NonContextualMockModel, func()) {
	t.Helper()
	model := embed.NewNonContextualMockModel("mock", 8)
	o, st := h.opts(t, model)
	o.Chunking = ChunkingManual
	return o, model, func() { st.Close() }
}

// requireSpansSliceToInputs asserts the invariant the whole offsets-only mirror
// rests on: every stored span slices its blob back to exactly the chunk text
// that was embedded (modulo the contextualization wrapper the model saw).
func requireSpansSliceToInputs(t *testing.T, o *Options, path paths.GitRootRelativePath, inputs []string) {
	t.Helper()
	a, ok, err := mirror.NewTree(o.Repo.Root).TryRead(path)
	require.NoError(t, err)
	require.True(t, ok)
	content, err := o.Repo.CatBlob(a.BlobSha)
	require.NoError(t, err)
	require.Len(t, inputs, len(a.Chunks))
	for i, c := range a.Chunks {
		require.LessOrEqual(t, int(c.End), len(content))
		text := string(content[c.Start:c.End])
		require.Contains(t, inputs[i], text, "chunk %d span must slice to the embedded text", i)
	}
}

func TestManualChunkingCodeSpansSliceToEmbeddedText(t *testing.T) {
	h := newHarness(t)
	h.write("a.ts", "function foo() {\n  return 1;\n}\n\nfunction bar() {\n  return 2;\n}\n")
	h.commit("init")
	o, model, done := manualOpts(t, h)
	defer done()

	_, err := Reindex(o)
	require.NoError(t, err)

	inputs := model.Inputs()
	require.Len(t, inputs, 2, "one chunk per top-level declaration")
	require.Contains(t, inputs[0], "function foo")
	require.Contains(t, inputs[1], "function bar")
	requireSpansSliceToInputs(t, o, "a.ts", inputs)
	_, contextual := interface{}(model).(embed.ContextualEmbeddingModel)
	require.False(t, contextual, "manual mode must run on a plain embedding model")
}

func TestManualChunkingMarkdownOversizedParagraphSpans(t *testing.T) {
	h := newHarness(t)
	// An oversized paragraph forces the overlapping character split, the case a
	// forward substring scan would resolve wrongly.
	big := strings.Repeat("lorem ipsum dolor sit amet ", 400)
	h.write("doc.md", "# Top\n\nintro\n\n## Nested\n\n"+big+"\n")
	h.commit("init")
	o, model, done := manualOpts(t, h)
	defer done()

	_, err := Reindex(o)
	require.NoError(t, err)

	inputs := model.Inputs()
	require.Greater(t, len(inputs), 2, "the oversized paragraph must split into several chunks")
	requireSpansSliceToInputs(t, o, "doc.md", inputs)
}

func TestManualChunkingReconstructRoundTrip(t *testing.T) {
	h := newHarness(t)
	h.write("a.ts", "function foo() {\n  return 1;\n}\n\nfunction bar() {\n  return 2;\n}\n")
	h.write("doc.md", "# Top\n\nintro paragraph\n\n## Nested\n\nnested paragraph\n")
	h.commit("init")
	o, model, done := manualOpts(t, h)
	defer done()

	_, err := Reindex(o)
	require.NoError(t, err)

	// Reconstruction must reproduce exactly what the model was asked to embed;
	// otherwise cache-synced snippets drift from the stored vectors.
	var reconstructed []string
	for _, path := range []paths.GitRootRelativePath{"a.ts", "doc.md"} {
		a, ok, err := mirror.NewTree(o.Repo.Root).TryRead(path)
		require.NoError(t, err)
		require.True(t, ok)
		rows, err := o.reconstructArtifact(path, a)
		require.NoError(t, err)
		for _, r := range rows {
			reconstructed = append(reconstructed, r.Contextualized)
		}
	}
	require.ElementsMatch(t, model.Inputs(), reconstructed)
}

func TestAutoChunkingRejectsNonContextualModelAtStartup(t *testing.T) {
	h := newHarness(t)
	h.write("a.md", "# A\n\nalpha\n")
	h.commit("init")
	model := embed.NewNonContextualMockModel("mock", 8)
	o, st := h.opts(t, model)
	defer st.Close()

	require.ErrorContains(t, o.ValidateChunking(), "does not support document auto-chunking")
	_, err := Reindex(o)
	require.ErrorContains(t, err, "does not support document auto-chunking")
	require.Zero(t, model.ChunkCalls(), "a rejected configuration must write nothing")

	o.Chunking = "sideways"
	require.ErrorContains(t, o.ValidateChunking(), "unknown chunking mode")
}

func TestSplitBatchesRespectsCharBudget(t *testing.T) {
	batches := splitBatches([]string{"aaaa", "bb", "cccccccc", "d"}, 6)
	require.Equal(t, [][]string{{"aaaa", "bb"}, {"cccccccc"}, {"d"}}, batches)
}

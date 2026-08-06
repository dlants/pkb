package index

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/dlants/pkb/internal/embed"
	"github.com/dlants/pkb/internal/mirror"
	"github.com/dlants/pkb/internal/paths"
	"github.com/stretchr/testify/require"
)

// artifactBytes reads a path's raw .meta/.vec bytes, so a test can assert the
// encoding is byte-stable across a no-op reindex.
func artifactBytes(t *testing.T, o *Options, path string) (meta, vec []byte) {
	t.Helper()
	base := filepath.Join(string(o.Repo.Root), filepath.FromSlash(mirror.IndexDir), filepath.FromSlash(path))
	meta, err := os.ReadFile(base + mirror.MetaExt)
	require.NoError(t, err)
	vec, err = os.ReadFile(base + mirror.VecExt)
	require.NoError(t, err)
	return meta, vec
}

func recordedChunking(t *testing.T, o *Options, path paths.GitRootRelativePath) string {
	t.Helper()
	a, ok, err := mirror.NewTree(o.Repo.Root).TryRead(path)
	require.NoError(t, err)
	require.True(t, ok)
	return a.Chunking
}

func TestChunkingModeFlipReEmbeds(t *testing.T) {
	h := newHarness(t)
	h.write("a.md", "# A\n\nalpha content\n")
	h.write("b.md", "# B\n\nbeta content\n")
	h.commit("init")

	// MockModel implements both paths, so the same model can serve either mode
	// and the call counts isolate the effect of the flip.
	model := embed.NewMockModel("mock", 8)
	o, st := h.opts(t, model)
	defer st.Close()

	_, err := Reindex(o)
	require.NoError(t, err)
	require.Equal(t, 2, model.DocumentCalls())
	require.Equal(t, ChunkingAuto, recordedChunking(t, o, "a.md"))

	o.Chunking = ChunkingManual
	before := model.ChunkCount()
	_, err = Reindex(o)
	require.NoError(t, err)
	require.Greater(t, model.ChunkCount(), before, "flipping the mode must re-embed every file")
	require.Equal(t, 2, model.DocumentCalls(), "manual mode must not touch the auto path")
	require.Equal(t, ChunkingManual, recordedChunking(t, o, "a.md"))
	require.Equal(t, ChunkingManual, recordedChunking(t, o, "b.md"))

	o.Chunking = ChunkingAuto
	_, err = Reindex(o)
	require.NoError(t, err)
	require.Equal(t, 4, model.DocumentCalls(), "flipping back must re-embed every file")
	require.Equal(t, ChunkingAuto, recordedChunking(t, o, "a.md"))
}

func TestReindexSameModeIsANoOp(t *testing.T) {
	h := newHarness(t)
	h.write("a.md", "# A\n\nalpha content\n")
	h.commit("init")

	model := embed.NewMockModel("mock", 8)
	o, st := h.opts(t, model)
	defer st.Close()
	o.Chunking = ChunkingManual

	_, err := Reindex(o)
	require.NoError(t, err)
	meta, vec := artifactBytes(t, o, "a.md")
	calls := model.ChunkCalls()

	_, err = Reindex(o)
	require.NoError(t, err)
	require.Equal(t, calls, model.ChunkCalls(), "an unchanged repo must issue no embedding calls")
	meta2, vec2 := artifactBytes(t, o, "a.md")
	require.Equal(t, meta, meta2)
	require.Equal(t, vec, vec2)
}

func TestHealthcheckFlagsStaleChunkingMode(t *testing.T) {
	h := newHarness(t)
	h.write("a.md", "# A\n\nalpha content\n")
	h.commit("init")

	model := embed.NewMockModel("mock", 8)
	o, st := h.opts(t, model)
	defer st.Close()

	_, err := Reindex(o)
	require.NoError(t, err)
	rep, err := Healthcheck(o)
	require.NoError(t, err)
	require.Empty(t, rep.Issues)

	o.Chunking = ChunkingManual
	rep, err = Healthcheck(o)
	require.NoError(t, err)
	require.Len(t, rep.Issues, 1)
	require.Contains(t, rep.Issues[0].Msg, "stale chunking mode")
}
